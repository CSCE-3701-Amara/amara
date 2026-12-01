package database

import (
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestCompanyRegistrationRequiresAdminApprovalPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	repo, err := NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	record := ports.CompanyRegistrationRecord{
		CompanyName: "Example Company", RegistrationNumber: "REG-APPROVAL",
		RequesterName: "Sample Requester", Email: "company@example.test", PasswordHash: []byte("hash"), Salt: []byte("salt"),
		CreatedAt: time.Now().UTC(),
	}
	account, err := repo.CreateCompanyRegistration(t.Context(), record)
	if err != nil {
		t.Fatal(err)
	}
	if account.Status != domain.PendingReview || account.Email != record.Email {
		t.Fatalf("registration returned %+v; want pending review and email %s", account, record.Email)
	}
	var status, requesterName string
	var reviewed, activeCompany bool
	err = pool.QueryRow(t.Context(), `SELECT status, requester_name, reviewed_at IS NOT NULL,
 EXISTS(SELECT 1 FROM companies WHERE id = $1::uuid AND approved)
 FROM auth_company_registration_requests WHERE id = $1::uuid`, account.ID).Scan(&status, &requesterName, &reviewed, &activeCompany)
	if err != nil {
		t.Fatal(err)
	}
	if requesterName != record.RequesterName {
		t.Fatalf("persisted requester name=%q; want %q", requesterName, record.RequesterName)
	}
	if status != domain.PendingReview || reviewed || activeCompany {
		t.Fatalf("persisted status=%s reviewed=%t activeCompany=%t; want pending_review, false, false",
			status, reviewed, activeCompany)
	}
}
