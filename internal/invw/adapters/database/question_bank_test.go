package database

import (
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestQuestionBankPinsImmutablePublishedRevisionsAndSeedsCatalog(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES(md5('bank-company')::uuid,'bank@example.test','','','Bank Company')`)
	if err != nil {
		t.Fatal(err)
	}
	var company string
	if err := pool.QueryRow(ctx, `SELECT md5('bank-company')::uuid::text`).Scan(&company); err != nil {
		t.Fatal(err)
	}
	var codingCount, behavioralCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE kind='coding'),count(*) FILTER (WHERE kind='behavioral') FROM question_bank_items WHERE visibility='platform'`).Scan(&codingCount, &behavioralCount); err != nil {
		t.Fatal(err)
	}
	if codingCount != 24 || behavioralCount != 18 {
		t.Fatalf("starter catalog counts: coding=%d behavioral=%d", codingCount, behavioralCount)
	}

	repo := NewModuleRepository(pool)
	created, err := repo.CreateQuestion(ctx, company, QuestionVersion{
		Title: "Ownership prompt",
		Type:  "behavioral",
		Tags:  []string{"Ownership"},
		Definition: domain.Question{
			Prompt: "Describe a time you took ownership.", Format: "long_text", Competency: "Ownership",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.PublishQuestion(ctx, company, created.ID, 1); err != nil {
		t.Fatal(err)
	}
	updated, err := repo.UpdateQuestion(ctx, company, created.ID, 1, QuestionVersion{
		Title: "English comprehension", Type: "english", Tags: []string{"Reading"},
		Definition: domain.Question{Prompt: "Choose the best answer.", Format: "multiple_choice", Options: []string{"A", "B"}, CorrectOptions: []int{1}, Points: 4},
	})
	if err != nil || updated.Revision != 2 {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	if err := repo.PublishQuestion(ctx, company, created.ID, 2); err != nil {
		t.Fatal(err)
	}
	versions, err := repo.ListQuestions(ctx, company, "", "")
	if err != nil {
		t.Fatal(err)
	}
	byRevision := map[int]QuestionVersion{}
	for _, version := range versions {
		if version.ID == created.ID {
			byRevision[version.Revision] = version
		}
	}
	if len(byRevision) != 2 || byRevision[1].Title != "Ownership prompt" || byRevision[1].Type != "behavioral" || !byRevision[1].Published || byRevision[1].Current || byRevision[2].Title != "English comprehension" || byRevision[2].Type != "english" || !byRevision[2].Current {
		t.Fatalf("revision metadata changed: %+v", byRevision)
	}

	transaction, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer transaction.Rollback(ctx)
	pinned := domain.Definition{Name: "Pinned behavioral module", Type: domain.Behavioral, QuestionVersions: []domain.QuestionReference{{ID: created.ID, Revision: 1}}}
	if err := prepareModuleDefinition(ctx, transaction, company, &pinned); err != nil {
		t.Fatalf("older published revision should remain pinnable: %v", err)
	}
	if len(pinned.Questions) != 1 || pinned.Questions[0].Competency != "Ownership" {
		t.Fatalf("pinned question changed: %+v", pinned.Questions)
	}
}
