package database

import (
	"context"
	"errors"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestCompanyRegistrationReviewQueueAndDecisionsPostgres(t *testing.T) {
	ctx := t.Context()
	pool := testutil.Postgres(t)
	repo, err := NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	const (
		first    = "e6ad11ca-c95d-420c-976f-2367f9903bbd"
		second   = "0fddc539-7cb8-48bd-aa10-d050d26136d9"
		third    = "efa8d4bb-b20b-4684-88f4-8fe1527a42cf"
		reviewer = "421ffa4d-c9ec-4af2-a7e5-9b74f1b75121"
	)
	_, err = pool.Exec(ctx, `
INSERT INTO auth_company_registration_requests
    (id, company_name, registration_number, requester_name, email, password_hash, salt, status, created_at)
VALUES ($1, 'First', 'first-reg', 'Sample Requester', 'first@example.test', '', '', 'pending_review', '2026-01-01'),
       ($2, 'Second', 'second-reg', NULL, 'second@example.test', '\x4833', '\x5374', 'pending_review', '2026-01-02'),
       ($3, 'Third', 'third-reg', NULL, 'third@example.test', '', '', 'approved', '2026-01-03')`, first, second, third)
	if err != nil {
		t.Fatal(err)
	}
	page, err := repo.ListCompanyRegistrationReviews(ctx, domain.PendingReview, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Pagination.Total != 2 || len(page.Data) != 1 || page.Data[0].ID != second || page.Data[0].RequesterName != nil {
		t.Fatalf("unexpected pending page: %+v", page)
	}
	detail, err := repo.GetCompanyRegistrationReview(ctx, first)
	if err != nil || detail.RequesterName == nil || *detail.RequesterName != "Sample Requester" {
		t.Fatalf("unexpected request detail %+v, error %v", detail, err)
	}
	moreInfo := domain.CompanyRegistrationDecision{Decision: domain.RequestCompanyInformation, Reason: "Please provide a registry extract."}
	for i := 0; i < 2; i++ {
		review, err := repo.ReviewCompanyRegistration(ctx, first, reviewer, moreInfo)
		if err != nil || review.Status != domain.PendingReview || review.ReviewedAt == nil || review.ReviewReason == nil || *review.ReviewReason != moreInfo.Reason {
			t.Fatalf("requesting more information returned %+v, error %v", review, err)
		}
	}
	reject := domain.CompanyRegistrationDecision{Decision: domain.RejectCompanyRegistration, Reason: "Company details could not be verified."}
	for i := 0; i < 2; i++ {
		review, err := repo.ReviewCompanyRegistration(ctx, first, reviewer, reject)
		if err != nil || review.Status != domain.CompanyRegistrationRejected {
			t.Fatalf("rejecting returned %+v, error %v", review, err)
		}
	}
	if _, err := repo.ReviewCompanyRegistration(ctx, first, reviewer, moreInfo); !errors.Is(err, domain.ErrCompanyRegistrationReviewed) {
		t.Fatalf("expected conflict after final decision, got %v", err)
	}
	var events int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM auth_company_registration_review_events WHERE request_id = $1", first).Scan(&events); err != nil || events != 2 {
		t.Fatalf("expected two review events after retries, got %d, error %v", events, err)
	}
	approve := (domain.CompanyRegistrationDecision{Decision: domain.ApproveCompanyRegistration, RequesterIdentityVerified: true}).Normalized()
	for i := 0; i < 2; i++ {
		review, err := repo.ReviewCompanyRegistration(ctx, second, reviewer, approve)
		if err != nil || review.Status != domain.CompanyRegistrationApproved || !review.RequesterIdentityVerified || review.ReviewReason == nil || *review.ReviewReason != approve.Reason {
			t.Fatalf("approving returned %+v, error %v", review, err)
		}
	}
	credentials, err := repo.FindCredentials(ctx, "second@example.test")
	if err != nil || credentials.ID != second || credentials.AccountType != domain.AccountTypeCompany ||
		credentials.Status != "active" || string(credentials.PasswordHash) != "H3" || string(credentials.Salt) != "St" {
		t.Fatalf("approved company credentials did not match the registration, error %v", err)
	}
	page, err = repo.ListCompanyRegistrationReviews(ctx, domain.CompanyRegistrationRejected, 20, 0)
	if err != nil || page.Pagination.Total != 1 || len(page.Data) != 1 || page.Data[0].ID != first {
		t.Fatalf("unexpected rejected page %+v, error %v", page, err)
	}

	sender := &companyRegistrationReviewSenderStub{err: errors.New("temporary mail failure")}
	if sent, err := repo.SendNextCompanyRegistrationReview(ctx, sender); !sent || !errors.Is(err, sender.err) {
		t.Fatalf("expected claimed email and retryable error, got %t, %v", sent, err)
	}
	sender.err = nil
	if sent, err := repo.SendNextCompanyRegistrationReview(ctx, sender); !sent || err != nil {
		t.Fatalf("expected unrelated approval email, got %t, %v", sent, err)
	}
	if sent, err := repo.SendNextCompanyRegistrationReview(ctx, sender); sent || err != nil {
		t.Fatalf("expected delayed retry to keep later rejection queued, got %t, %v", sent, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE auth_company_registration_review_events
 SET notification_retry_at = now() WHERE request_id = $1 AND decision = 'request_more_info'`, first); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if sent, err := repo.SendNextCompanyRegistrationReview(ctx, sender); !sent || err != nil {
			t.Fatalf("expected queued email to send, got %t, %v", sent, err)
		}
	}
	if sent, err := repo.SendNextCompanyRegistrationReview(ctx, sender); sent || err != nil {
		t.Fatalf("expected no queued emails, got %t, %v", sent, err)
	}
	wantEmails := []companyRegistrationReviewEmail{
		{"first@example.test", domain.RequestCompanyInformation, moreInfo.Reason},
		{"second@example.test", domain.ApproveCompanyRegistration, approve.Reason},
		{"first@example.test", domain.RequestCompanyInformation, moreInfo.Reason},
		{"first@example.test", domain.RejectCompanyRegistration, reject.Reason},
	}
	if len(sender.calls) != len(wantEmails) {
		t.Fatalf("sent %d emails, want %d", len(sender.calls), len(wantEmails))
	}
	for i, want := range wantEmails {
		if sender.calls[i] != want {
			t.Errorf("email %d = %+v, want %+v", i, sender.calls[i], want)
		}
	}
}

type companyRegistrationReviewEmail struct {
	recipient string
	decision  string
	reason    string
}

type companyRegistrationReviewSenderStub struct {
	calls []companyRegistrationReviewEmail
	err   error
}

func (s *companyRegistrationReviewSenderStub) SendCompanyRegistrationReview(_ context.Context, recipient, decision, reason string) error {
	s.calls = append(s.calls, companyRegistrationReviewEmail{recipient: recipient, decision: decision, reason: reason})
	return s.err
}
