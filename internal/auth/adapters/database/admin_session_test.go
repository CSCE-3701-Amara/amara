package database

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSystemAdminSessionPostgres(t *testing.T) {
	dsn := os.Getenv("AMARA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set AMARA_TEST_DATABASE_URL for PostgreSQL session tests")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var id string
	if err := pool.QueryRow(ctx, "INSERT INTO auth_system_administrators DEFAULT VALUES RETURNING id::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM auth_sessions WHERE account_id = $1::uuid", id)
		_, _ = pool.Exec(context.Background(), "DELETE FROM auth_system_administrators WHERE id = $1::uuid", id)
	}()

	repo, err := NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	session := ports.Session{
		AccountID: id, AccountType: domain.AccountTypeSystemAdmin, Token: "admin-test-" + id, ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := repo.CreateSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	identity, err := repo.ValidateSession(ctx, session.Token)
	if err != nil || identity.AccountType != domain.AccountTypeSystemAdmin || identity.AccountID != id || identity.CompanyID != "" {
		t.Fatalf("validate admin session = %+v, %v", identity, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE auth_system_administrators SET disabled_at = now() WHERE id = $1::uuid", id); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ValidateSession(ctx, session.Token); !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("validate disabled admin session = %v, want invalid session", err)
	}
	session.Token += "-new"
	if err := repo.CreateSession(ctx, session); !errors.Is(err, domain.ErrAccountInactive) {
		t.Fatalf("create disabled admin session = %v, want inactive", err)
	}
}

func TestAdminManagedAccountsPostgres(t *testing.T) {
	dsn := os.Getenv("AMARA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set AMARA_TEST_DATABASE_URL for PostgreSQL managed account tests")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var adminID, targetID, companyID string
	if err := pool.QueryRow(ctx, "INSERT INTO auth_system_administrators DEFAULT VALUES RETURNING id::text").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO candidates (id, name, email, password_hash, salt, created_at, account_status)
		VALUES (gen_random_uuid(), 'Managed Candidate Search Fixture', $1, '', '', now(), 'active') RETURNING id::text`, adminID+"@example.test").Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO companies (id, legal_name, email, password_hash, salt, created_at, approved)
		VALUES (gen_random_uuid(), 'Managed Company Fixture', $1, '', '', now(), true) RETURNING id::text`, "company-"+adminID+"@example.test").Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, "DELETE FROM auth_account_administration_events WHERE administrator_id = $1::uuid", adminID)
		_, _ = pool.Exec(bg, "DELETE FROM auth_sessions WHERE account_id IN ($1::uuid, $2::uuid)", adminID, targetID)
		_, _ = pool.Exec(bg, "DELETE FROM candidates WHERE id = $1::uuid", targetID)
		_, _ = pool.Exec(bg, "DELETE FROM companies WHERE id = $1::uuid", companyID)
		_, _ = pool.Exec(bg, "DELETE FROM auth_system_administrators WHERE id = $1::uuid", adminID)
	}()
	repo, err := NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	adminToken := "admin-act-" + adminID
	targetToken := "managed-target-" + targetID
	for _, session := range []ports.Session{
		{AccountID: adminID, AccountType: domain.AccountTypeSystemAdmin, Token: adminToken, ExpiresAt: time.Now().Add(time.Hour)},
		{AccountID: targetID, AccountType: domain.AccountTypeCandidate, Token: targetToken, ExpiresAt: time.Now().Add(time.Hour)},
	} {
		if err := repo.CreateSession(ctx, session); err != nil {
			t.Fatal(err)
		}
	}
	list, total, err := repo.ListManagedAccounts(ctx, domain.AccountTypeCandidate, "CANDIDATE SEARCH FIXTURE", 10, 0)
	if err != nil || total != 1 || len(list) != 1 || list[0].ID != targetID {
		t.Fatalf("managed account search = %+v, %d, %v", list, total, err)
	}
	list, total, err = repo.ListManagedAccounts(ctx, domain.AccountTypeCandidate, "CANDIDATE SEARCH FIXTURE", 10, 1)
	if err != nil || total != 1 || len(list) != 0 {
		t.Fatalf("managed account search after last page = %+v, %d, %v", list, total, err)
	}
	if _, err := repo.AdministerAccount(ctx, adminID, targetToken, domain.AccountTypeCandidate, targetID, domain.ManagedAccountBan, "fixture"); !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("non-admin token applied admin action: %v", err)
	}
	if _, err := repo.AdministerAccount(ctx, adminID, adminToken, domain.AccountTypeCompany, companyID, domain.ManagedAccountBan, "fixture"); !errors.Is(err, domain.ErrCompanyBanUnavailable) {
		t.Fatalf("ban company without JOB callback = %v", err)
	}
	company, err := repo.GetManagedAccount(ctx, domain.AccountTypeCompany, companyID)
	if err != nil || company.Banned == nil || *company.Banned {
		t.Fatalf("unavailable company ban changed account: %+v %v", company, err)
	}
	account, err := repo.AdministerAccount(ctx, adminID, adminToken, domain.AccountTypeCandidate, targetID, domain.ManagedAccountBan, "fixture")
	if err != nil || account.Banned == nil || !*account.Banned {
		t.Fatalf("ban managed candidate = %+v, %v", account, err)
	}
	if _, err := repo.ValidateSession(ctx, targetToken); !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("validate banned candidate session = %v", err)
	}
	if _, err := repo.AdministerAccount(ctx, adminID, adminToken, domain.AccountTypeCandidate, targetID, domain.ManagedAccountBan, "fixture"); !errors.Is(err, domain.ErrManagedAccountTransition) {
		t.Fatalf("repeat ban = %v", err)
	}
	var events int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM auth_account_administration_events WHERE administrator_id = $1::uuid", adminID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("managed action audit count = %d, %v", events, err)
	}
}
