package database

import (
	"errors"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestCompanyDocumentPrivacy(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	const owner = "10000000-0000-0000-0000-000000000001"
	const other = "10000000-0000-0000-0000-000000000002"
	const staff = "10000000-0000-0000-0000-000000000003"
	const outsider = "10000000-0000-0000-0000-000000000004"
	_, err := pool.Exec(ctx, `INSERT INTO companies(id,email,password_hash,salt,legal_name,approved) VALUES
 ($1,'one@example.test','','','One',true),($2,'two@example.test','','','Two',true)`, owner, other)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO interviewers(id,company_id,name,email,password_hash,salt,created_at,account_status) VALUES
 ($1,$2,'Staff','staff@example.test','','',now(),'active'),($3,$4,'Outsider','outsider@example.test','','',now(),'active')`, staff, owner, outsider, other)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewSupportingDocumentRepository(pool)
	document, err := repo.CreateSupportingDocument(ctx, owner, domain.AccountTypeCompany, "company.pdf", "application/pdf", []byte("%PDF-test"), domain.DocumentPrivate)
	if err != nil {
		t.Fatal(err)
	}
	viewers := []struct {
		id                    string
		kind                  domain.AccountType
		private, team, public bool
	}{
		{owner, domain.AccountTypeCompany, true, true, true},
		{staff, domain.AccountTypeInterviewer, false, true, true},
		{outsider, domain.AccountTypeInterviewer, false, false, true},
		{other, domain.AccountTypeCompany, false, false, true},
		{"", "", false, false, true},
		{staff, domain.AccountTypeCandidate, false, false, true},
	}
	for _, visibility := range []string{domain.DocumentPrivate, domain.DocumentTeam, domain.DocumentPublic, domain.DocumentPrivate} {
		if _, err := repo.UpdateSupportingDocumentVisibility(ctx, owner, document.ID, visibility); err != nil {
			t.Fatal(err)
		}
		for _, viewer := range viewers {
			want := viewer.private
			if visibility == domain.DocumentTeam {
				want = viewer.team
			}
			if visibility == domain.DocumentPublic {
				want = viewer.public
			}
			list, err := repo.ListCompanyDocuments(ctx, owner, viewer.id, viewer.kind)
			if err != nil {
				t.Fatal(err)
			}
			if (len(list) == 1) != want {
				t.Fatalf("visibility %s viewer %s/%s: list=%+v want accessible=%v", visibility, viewer.kind, viewer.id, list, want)
			}
			content, err := repo.GetCompanyDocument(ctx, owner, document.ID, viewer.id, viewer.kind)
			if want && (err != nil || string(content.Content) != "%PDF-test") {
				t.Fatalf("read: %v %+v", err, content)
			}
			if !want && !errors.Is(err, domain.ErrSupportingDocumentNotFound) {
				t.Fatalf("unauthorized download: %v", err)
			}
		}
	}
	if _, err := repo.UpdateSupportingDocumentVisibility(ctx, other, document.ID, domain.DocumentPublic); !errors.Is(err, domain.ErrSupportingDocumentNotFound) {
		t.Fatalf("nonowner update: %v", err)
	}
	if err := repo.DeleteSupportingDocument(ctx, other, domain.AccountTypeCompany, document.ID); !errors.Is(err, domain.ErrSupportingDocumentNotFound) {
		t.Fatalf("nonowner delete: %v", err)
	}
}
