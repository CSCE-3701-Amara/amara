package database

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestGraphDraftPreservesIncompleteWorkAndDetectsConflicts(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Postgres(t)
	_, err := pool.Exec(ctx, `
 INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES ('00000000-0000-0000-0000-000000000002','draft@example.test','','','Company');
 INSERT INTO job_postings(id,company_id,title) VALUES ('00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000002','Role');
 INSERT INTO interviewers(id,company_id,name,email,password_hash,salt,created_at,account_status) VALUES
 ('00000000-0000-0000-0000-000000000050','00000000-0000-0000-0000-000000000002','Grader','draft-grader@example.test','','',now(),'active');
 `)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewPipelineRepository(pool)
	const company = "00000000-0000-0000-0000-000000000002"
	draft, err := repo.Create(ctx, company, "00000000-0000-0000-0000-000000000003")
	if err != nil {
		t.Fatal(err)
	}
	input := json.RawMessage(`{"stages":[{"id":"local-1","name":"","type":"assessment","scheduledStartAt":"","scheduledEndAt":"","moduleIds":[],"x":40,"y":40}],"links":[],"revision":0}`)
	issues, err := repo.ValidateGraphDraft(ctx, company, draft.VersionID, input)
	if err != nil || len(issues) == 0 {
		t.Fatalf("incomplete draft validation: %v %v", issues, err)
	}
	multiple := json.RawMessage(`{"stages":[{"id":"a","name":"Duplicate","type":"assessment","scheduledStartAt":"","scheduledEndAt":"","moduleIds":[]},{"id":"b","name":"Duplicate","type":"assessment","scheduledStartAt":"","scheduledEndAt":"","moduleIds":[]}],"links":[]}`)
	issues, err = repo.ValidateGraphDraft(ctx, company, draft.VersionID, multiple)
	if err != nil {
		t.Fatal(err)
	}
	var names, schedules, modules, connections, rules int
	for _, issue := range issues {
		switch issue.Code {
		case "stage_name":
			names++
		case "schedule":
			schedules++
		case "modules":
			modules++
		case "missing_connections":
			connections++
		case "rule":
			rules++
		}
	}
	if names != 2 || schedules != 2 || modules != 2 || connections != 1 || rules != 2 {
		t.Fatalf("incomplete issues: %+v", issues)
	}
	structural := json.RawMessage(`{"stages":[{"id":"a","name":"A","type":"assessment","scheduledStartAt":"","scheduledEndAt":"","moduleIds":[],"x":-1},{"id":"b","name":"B","type":"assessment","scheduledStartAt":"","scheduledEndAt":"","moduleIds":[],"y":100001}],"links":[{"fromStageId":"a","toStageId":"b"},{"fromStageId":"b","toStageId":"a"},{"fromStageId":"missing","toStageId":"b"}]}`)
	issues, err = repo.ValidateGraphDraft(ctx, company, draft.VersionID, structural)
	if err != nil {
		t.Fatal(err)
	}
	structuralCodes := map[string]int{}
	for _, issue := range issues {
		structuralCodes[issue.Code]++
	}
	if structuralCodes["stage_coordinates"] != 2 || structuralCodes["invalid_connection"] != 1 || structuralCodes["cycle"] != 2 {
		t.Fatalf("expected all structural issues: %+v", issues)
	}
	if _, err = repo.ValidateGraphDraft(ctx, "00000000-0000-0000-0000-000000000099", draft.VersionID, multiple); !errors.Is(err, domain.ErrPipelineNotFound) {
		t.Fatalf("foreign company: %v", err)
	}
	if unchanged, err := repo.GraphDraft(ctx, company, draft.VersionID); err != nil || unchanged != nil {
		t.Fatalf("validation wrote a draft: %s %v", unchanged, err)
	}
	saved, err := repo.SaveGraphDraft(ctx, company, draft.VersionID, input, 0)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Revision int64 `json:"revision"`
	}
	if err = json.Unmarshal(saved, &envelope); err != nil || envelope.Revision != 1 {
		t.Fatalf("unexpected revision: %s %v", saved, err)
	}
	if _, err = repo.SaveGraphDraft(ctx, company, draft.VersionID, input, 0); !errors.Is(err, ErrGraphConflict) {
		t.Fatalf("stale save: %v", err)
	}
	read, err := repo.GraphDraft(ctx, company, draft.VersionID)
	if err != nil || len(read) == 0 {
		t.Fatalf("draft disappeared: %s %v", read, err)
	}
	if err = repo.Publish(ctx, company, draft.VersionID); err == nil {
		t.Fatal("published incomplete graph")
	} else {
		var validation *GraphValidationError
		if !errors.As(err, &validation) || len(validation.Issues) == 0 {
			t.Fatalf("publication validation: %v", err)
		}
	}
	read, err = repo.GraphDraft(ctx, company, draft.VersionID)
	if err != nil || len(read) == 0 {
		t.Fatal("failed publication removed draft")
	}
	_, err = pool.Exec(ctx, `INSERT INTO modules(id,company_id,name,type,published,authoring_definition) VALUES ('00000000-0000-0000-0000-000000000020','00000000-0000-0000-0000-000000000002','Questions','behavioral',true,'{"name":"Questions","type":"behavioral","activeMinutes":10,"questions":[]}')`)
	if err != nil {
		t.Fatal(err)
	}
	complete := json.RawMessage(`{"stages":[{"id":"local-1","name":"Assessment","type":"assessment","advancementRule":"manual","scheduledStartAt":"2026-12-01T10:00:00Z","scheduledEndAt":"2026-12-02T10:00:00Z","moduleIds":["00000000-0000-0000-0000-000000000020"],"graderIds":["00000000-0000-0000-0000-000000000050"],"x":40,"y":40}],"links":[],"revision":1}`)
	if _, err = repo.SaveGraphDraft(ctx, company, draft.VersionID, complete, 1); err != nil {
		t.Fatal(err)
	}
	stale := int64(1)
	if err = repo.PublishRevision(ctx, company, draft.VersionID, &stale); !errors.Is(err, ErrGraphConflict) {
		t.Fatalf("stale publication: %v", err)
	}
	revision := int64(2)
	if err = repo.PublishRevision(ctx, company, draft.VersionID, &revision); err != nil {
		t.Fatal(err)
	}
	graph, err := repo.Graph(ctx, company, draft.VersionID)
	if err != nil || len(graph.Stages) != 1 || graph.Stages[0].Name != "Assessment" {
		t.Fatalf("published graph: %+v %v", graph, err)
	}

	_, err = pool.Exec(ctx, `
INSERT INTO candidates(id,name,email,password_hash,salt,created_at) VALUES
 ('00000000-0000-0000-0000-000000000031','First','first-draft@example.test','','',now()),
 ('00000000-0000-0000-0000-000000000032','Second','second-draft@example.test','','',now());
INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES
 ('00000000-0000-0000-0000-000000000041','00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000031','admitted',false);
`)
	if err != nil {
		t.Fatal(err)
	}
	if err = SpawnAssessmentInstances(ctx, pool); err != nil {
		t.Fatal(err)
	}
	next, err := repo.NewDraft(ctx, company, draft.PostingID)
	if err != nil {
		t.Fatal(err)
	}
	copyGraph, err := repo.Graph(ctx, company, next.VersionID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(copyGraph)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.SaveGraphDraft(ctx, company, next.VersionID, raw, 0); err != nil {
		t.Fatal(err)
	}
	nextRevision := int64(1)
	if err = repo.PublishRevision(ctx, company, next.VersionID, &nextRevision); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES
 ('00000000-0000-0000-0000-000000000042','00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000032','admitted',false)`)
	if err != nil {
		t.Fatal(err)
	}
	if err = SpawnAssessmentInstances(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT application_id::text,pipeline_version_id::text FROM pipeline_executions ORDER BY application_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	wantVersions := []string{draft.VersionID, next.VersionID}
	var versions []string
	for rows.Next() {
		var application, version string
		if err = rows.Scan(&application, &version); err != nil {
			t.Fatal(err)
		}
		versions = append(versions, version)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0] != wantVersions[0] || versions[1] != wantVersions[1] {
		t.Fatalf("application versions: got %v, want %v", versions, wantVersions)
	}

}
