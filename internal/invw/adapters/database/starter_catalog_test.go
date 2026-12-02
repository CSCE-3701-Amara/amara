package database

import (
	"errors"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestStarterCatalogIsAvailableToANewCompanyAndSupportsPipelines(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	const company = "00000000-0000-0000-0000-000000000010"
	const posting = "00000000-0000-0000-0000-000000000020"
	if _, err := pool.Exec(ctx, `INSERT INTO companies(id,email,password_hash,salt,legal_name)
		VALUES($1::uuid,'starter@example.test','','','Starter');`, company); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO job_postings(id,company_id,title) VALUES($1::uuid,$2::uuid,'Engineer')`, posting, company); err != nil {
		t.Fatal(err)
	}
	repo := NewModuleRepository(pool)
	items, err := repo.List(ctx, company, false)
	if err != nil || len(items) != 42 {
		t.Fatalf("starter modules: count=%d err=%v", len(items), err)
	}
	var coding string
	for _, item := range items {
		module, err := repo.Get(ctx, company, item.ID)
		if err != nil || !module.Shared || !module.Published || module.CompanyID != "" {
			t.Fatalf("starter module: %+v err=%v", module, err)
		}
		if err := module.Definition.ValidatePublication(nil); err != nil {
			t.Fatalf("invalid starter %s: %v", item.Name, err)
		}
		if item.Type == domain.Coding {
			coding = item.ID
		}
	}
	problems, err := repo.Problems(ctx, company)
	if err != nil || len(problems) != 24 {
		t.Fatalf("starter problems: count=%d err=%v", len(problems), err)
	}
	module, err := repo.Get(ctx, company, coding)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, company, coding, module.Definition); !errors.Is(err, domain.ErrModuleLocked) {
		t.Fatalf("shared starter was editable: %v", err)
	}
	if err := repo.Delete(ctx, company, coding); !errors.Is(err, domain.ErrModuleLocked) {
		t.Fatalf("shared starter was deletable: %v", err)
	}
	copy, err := repo.Copy(ctx, company, coding)
	if err != nil || copy.Shared || copy.CompanyID != company || copy.CopiedFrom == nil || *copy.CopiedFrom != coding {
		t.Fatalf("starter copy: %+v err=%v", copy, err)
	}

	pipelines := NewPipelineRepository(pool)
	draft, err := pipelines.Create(ctx, company, posting)
	if err != nil {
		t.Fatal(err)
	}
	graph := domain.Graph{Stages: []domain.Stage{{ID: "screen", Name: "Screen", Type: domain.AssessmentStage,
		ModuleIDs: []string{coding}, Rule: "manual", Below: "hold", OpensAt: time.Now(), Deadline: time.Now().Add(time.Hour)}}, Links: []domain.Link{}}
	if _, err := pipelines.SaveGraph(ctx, company, draft.VersionID, graph); err != nil {
		t.Fatalf("shared starter cannot be used in pipeline: %v", err)
	}
}
