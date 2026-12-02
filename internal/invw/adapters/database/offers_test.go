package database

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	canddatabase "github.com/CSCE-3701-Amara/amara/internal/cand/adapters/database"
	canddomain "github.com/CSCE-3701-Amara/amara/internal/cand/domain"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestOfferOwnershipCapacityAndTransitionsPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	const (
		owner   = "00000000-0000-0000-0000-000000000101"
		other   = "00000000-0000-0000-0000-000000000102"
		issuer  = "00000000-0000-0000-0000-000000000110"
		posting = "00000000-0000-0000-0000-000000000120"
		first   = "00000000-0000-0000-0000-000000000130"
		second  = "00000000-0000-0000-0000-000000000131"
	)
	if _, err := pool.Exec(ctx, `
		INSERT INTO candidates (id, name, email, password_hash, salt, created_at)
		VALUES ('00000000-0000-0000-0000-000000000101', 'Owner', 'owner@example.test', '', '', now()),
		       ('00000000-0000-0000-0000-000000000102', 'Other', 'other@example.test', '', '', now());
		INSERT INTO companies (id, email, password_hash, salt, legal_name)
		VALUES ('00000000-0000-0000-0000-000000000110', 'company@example.test', '', '', 'Example Labs');
		INSERT INTO job_postings (id, company_id, title, open_positions)
		VALUES ('00000000-0000-0000-0000-000000000120', '00000000-0000-0000-0000-000000000110', 'Engineer', 1);
		INSERT INTO applications (id, posting_id, cand_id, status)
		VALUES ('00000000-0000-0000-0000-000000000130', '00000000-0000-0000-0000-000000000120', '00000000-0000-0000-0000-000000000101', 'finalist'),
		       ('00000000-0000-0000-0000-000000000131', '00000000-0000-0000-0000-000000000120', '00000000-0000-0000-0000-000000000102', 'finalist');
	`); err != nil {
		t.Fatal(err)
	}

	repo := NewOfferRepository(pool)
	viewer := domain.OfferViewer{CandidateID: owner}
	assertApplicationStatus := func(id, want string) {
		t.Helper()
		var status string
		if err := pool.QueryRow(ctx, "SELECT status FROM applications WHERE id = $1", id).Scan(&status); err != nil || status != want {
			t.Fatalf("application %s: status = %q, err = %v, want %q", id, status, err, want)
		}
	}
	request := domain.OfferCreate{
		CompensationSummary: "100 per hour",
		ProposedStartDate:   time.Now().AddDate(0, 1, 0).Format(time.DateOnly),
		ResponseDeadline:    time.Now().Add(time.Hour),
	}
	page, err := repo.ListFinalists(ctx, issuer, posting, 10, 0, false)
	if err != nil {
		t.Fatalf("list finalists: %v", err)
	}
	var finalists struct {
		Data []struct {
			ApplicationID string          `json:"applicationId"`
			Identity      json.RawMessage `json:"identity"`
		} `json:"data"`
	}
	if err := json.Unmarshal(page, &finalists); err != nil || len(finalists.Data) != 2 {
		t.Fatalf("finalists = %s, %v", page, err)
	}
	for _, finalist := range finalists.Data {
		if (finalist.ApplicationID != first && finalist.ApplicationID != second) || finalist.Identity != nil {
			t.Fatalf("unexpected finalist card: %+v", finalist)
		}
	}
	if _, err := repo.ListFinalists(ctx, other, posting, 10, 0, false); !errors.Is(err, domain.ErrOfferNotFound) {
		t.Fatalf("cross-company finalists: %v", err)
	}

	if _, err := pool.Exec(ctx, `UPDATE job_postings SET open_positions=NULL WHERE id=$1`, posting); err != nil {
		t.Fatal(err)
	}
	_, capacityErr := repo.Create(ctx, issuer, first, request)
	var unavailable *domain.OfferCapacityUnavailableError
	if !errors.As(capacityErr, &unavailable) || unavailable.PostingID != posting {
		t.Fatalf("missing capacity error: %v", capacityErr)
	}
	assertApplicationStatus(first, "finalist")
	if _, err := pool.Exec(ctx, `UPDATE job_postings SET open_positions=1 WHERE id=$1`, posting); err != nil {
		t.Fatal(err)
	}
	offer, err := repo.Create(ctx, issuer, first, request)
	if err != nil || offer.Status != "pending" || offer.JobTitle != "Engineer" {
		t.Fatalf("create offer = %+v, %v", offer, err)
	}
	assertApplicationStatus(first, "offer_pending")
	if _, err := repo.Get(ctx, domain.OfferViewer{CandidateID: other}, offer.ID); !errors.Is(err, domain.ErrOfferNotFound) {
		t.Fatalf("cross-candidate offer read: %v", err)
	}
	if _, err := repo.Respond(ctx, other, offer.ID, "accepted"); !errors.Is(err, domain.ErrOfferNotFound) {
		t.Fatalf("cross-candidate offer response: %v", err)
	}
	accepted, err := repo.Respond(ctx, owner, offer.ID, "accepted")
	if err != nil || accepted.Status != "accepted" || accepted.Response == nil || *accepted.Response != "accepted" || accepted.RespondedAt == nil {
		t.Fatalf("accept offer = %+v, %v", accepted, err)
	}
	assertApplicationStatus(first, "offer_accepted")
	retry, err := repo.Respond(ctx, owner, offer.ID, "accepted")
	if err != nil || retry.RespondedAt == nil || !retry.RespondedAt.Equal(*accepted.RespondedAt) {
		t.Fatalf("retry acceptance = %+v, %v", retry, err)
	}
	if _, err := repo.Respond(ctx, owner, offer.ID, "declined"); !errors.Is(err, domain.ErrOfferConflict) {
		t.Fatalf("contradictory response: %v", err)
	}
	items, total, err := repo.List(ctx, viewer, domain.OfferQuery{ApplicationID: first, Status: "accepted", Limit: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != offer.ID {
		t.Fatalf("accepted offers = %+v, %d, %v", items, total, err)
	}

	if _, err := repo.Create(ctx, issuer, second, request); !errors.Is(err, domain.ErrOfferCapacityExceeded) {
		t.Fatalf("offer without capacity confirmation: %v", err)
	}
	assertApplicationStatus(second, "finalist")
	request.ConfirmCapacityExceeded = true
	expiring, err := repo.Create(ctx, issuer, second, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE offers SET created_at = now() - interval '1 day',
		response_deadline = now() - interval '1 hour' WHERE id = $1`, expiring.ID); err != nil {
		t.Fatal(err)
	}
	if expired, err := repo.Get(ctx, domain.OfferViewer{CandidateID: other}, expiring.ID); err != nil || expired.Status != "expired" {
		t.Fatalf("past-deadline offer = %+v, %v", expired, err)
	}
	tracking := canddatabase.NewApplicationTrackingRepository(pool)
	detail, err := tracking.Get(ctx, other, second)
	if err != nil || detail.Status != "offer_expired" || !detail.Closed {
		t.Fatalf("application detail before expiry sweep: %+v, %v", detail, err)
	}
	history, err := tracking.List(ctx, other, canddomain.ApplicationFilter{Limit: 10, Status: "offer_expired"})
	if err != nil || len(history.Data) != 1 || history.Data[0].ID != second {
		t.Fatalf("filtered applications before expiry sweep: %+v, %v", history, err)
	}
	assertApplicationStatus(second, "offer_pending")
	if err := repo.ExpireDue(ctx); err != nil {
		t.Fatal(err)
	}
	assertApplicationStatus(second, "offer_expired")
	if _, err := repo.Respond(ctx, other, expiring.ID, "accepted"); !errors.Is(err, domain.ErrOfferExpired) {
		t.Fatalf("late acceptance: %v", err)
	}

	const third = "00000000-0000-0000-0000-000000000133"
	const thirdCandidate = "00000000-0000-0000-0000-000000000103"
	if _, err := pool.Exec(ctx, `INSERT INTO candidates (id, name, email, password_hash, salt, created_at)
		VALUES ($1::uuid, 'Third candidate', 'third@example.test', '', '', now())`, thirdCandidate); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO applications (id, posting_id, cand_id, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'finalist')`, third, posting, thirdCandidate); err != nil {
		t.Fatal(err)
	}
	toDecline, err := repo.Create(ctx, issuer, third, request)
	if err != nil {
		t.Fatal(err)
	}
	declined, err := repo.Respond(ctx, thirdCandidate, toDecline.ID, "declined")
	if err != nil || declined.Status != "declined" || declined.Response == nil || *declined.Response != "declined" {
		t.Fatalf("decline offer = %+v, %v", declined, err)
	}
	assertApplicationStatus(third, "offer_declined")
}
