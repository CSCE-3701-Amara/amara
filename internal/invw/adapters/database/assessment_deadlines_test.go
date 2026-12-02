package database

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestAssessmentDeadlineExtensionPersistsAndNotifies(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES(md5('deadline-company')::uuid,'deadline-company@example.test','','','Company');
 INSERT INTO candidates(id,name,email,password_hash,salt,created_at) VALUES(md5('deadline-candidate')::uuid,'Candidate','deadline-candidate@example.test','','',now());
 INSERT INTO job_postings(id,company_id,title) VALUES(md5('deadline-posting')::uuid,md5('deadline-company')::uuid,'Role');
 INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES(md5('deadline-application')::uuid,md5('deadline-posting')::uuid,md5('deadline-candidate')::uuid,'admitted',false);
 INSERT INTO pipelines(id,posting_id) VALUES(md5('deadline-pipeline')::uuid,md5('deadline-posting')::uuid);
 INSERT INTO pipeline_versions(id,pipeline_id,version_number) VALUES(md5('deadline-version')::uuid,md5('deadline-pipeline')::uuid,1);
 INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order) VALUES(md5('deadline-stage')::uuid,md5('deadline-version')::uuid,'Assessment','assessment',1);
 INSERT INTO pipeline_executions(id,application_id,pipeline_version_id) VALUES(md5('deadline-execution')::uuid,md5('deadline-application')::uuid,md5('deadline-version')::uuid);
 INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status) VALUES(md5('deadline-stage-execution')::uuid,md5('deadline-execution')::uuid,md5('deadline-stage')::uuid,'in_progress');
 INSERT INTO assessment_instances(id,application_id,stage_id,status,deadline,started_at) VALUES(md5('deadline-instance')::uuid,md5('deadline-application')::uuid,md5('deadline-stage')::uuid,'in_progress',now()+interval '1 hour',now());
 INSERT INTO assessment_attempts(id,stage_execution_id,candidate_id,instance_id,status,started_at,deadline,selected_content,configuration_snapshot)
 VALUES(md5('deadline-attempt')::uuid,md5('deadline-stage-execution')::uuid,md5('deadline-candidate')::uuid,md5('deadline-instance')::uuid,'in_progress',now(),now()+interval '1 hour','[]','{"modules":[]}');`)
	if err != nil {
		t.Fatal(err)
	}
	var attempt, company, application, stage string
	var original time.Time
	if err := pool.QueryRow(ctx, `SELECT a.id::text,j.company_id::text,app.id::text,i.stage_id::text,a.deadline
 FROM assessment_attempts a JOIN assessment_instances i ON i.id=a.instance_id JOIN applications app ON app.id=i.application_id JOIN job_postings j ON j.id=app.posting_id`).Scan(&attempt, &company, &application, &stage, &original); err != nil {
		t.Fatal(err)
	}
	repo := NewAssessmentRepository(pool)
	later := original.Add(30 * time.Minute)
	request := AssessmentDeadlineExtension{AttemptID: attempt, CompanyID: company, ActorID: company, NewDeadline: &later, Reason: "Additional time approved"}
	foreign := request
	foreign.CompanyID = "00000000-0000-0000-0000-000000000001"
	if _, err := repo.ExtendDeadline(ctx, foreign); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("cross-company extension: %v", err)
	}
	response, err := repo.ExtendDeadline(ctx, request)
	if err != nil {
		t.Fatalf("valid deadline extension failed: %v", err)
	}
	var result struct {
		AttemptID, ApplicationID, StageID, Status string
		Deadline                                  time.Time
		ExtensionHistory                          []json.RawMessage
	}
	if err := json.Unmarshal(response, &result); err != nil {
		t.Fatal(err)
	}
	if result.AttemptID != attempt || result.ApplicationID != application || result.StageID != stage || result.Status != "in_progress" || !result.Deadline.Equal(later) || len(result.ExtensionHistory) != 1 {
		t.Fatalf("incorrect extension response: %s", response)
	}
	request.NewDeadline = nil
	request.AdditionalActiveSeconds = 120
	if _, err := repo.ExtendDeadline(ctx, request); err != nil {
		t.Fatalf("active-time extension failed: %v", err)
	}
	expected := later.Add(2 * time.Minute)
	var attemptDeadline, instanceDeadline time.Time
	var history, notifications int
	if err := pool.QueryRow(ctx, `SELECT a.deadline,i.deadline AT TIME ZONE 'UTC',jsonb_array_length(a.extension_history),
 (SELECT count(*) FROM notifications WHERE event_type='assessment.deadline_extended' AND resource_id=a.id)
 FROM assessment_attempts a JOIN assessment_instances i ON i.id=a.instance_id WHERE a.id=$1`, attempt).Scan(&attemptDeadline, &instanceDeadline, &history, &notifications); err != nil {
		t.Fatal(err)
	}
	if !attemptDeadline.Equal(expected) || !instanceDeadline.Equal(expected) || history != 2 || notifications != 2 {
		t.Fatalf("deadline synchronization or notices incorrect: attempt=%s instance=%s history=%d notifications=%d", attemptDeadline, instanceDeadline, history, notifications)
	}
	request.NewDeadline = &original
	request.AdditionalActiveSeconds = 0
	if _, err := repo.ExtendDeadline(ctx, request); !errors.Is(err, ErrAssessmentDeadlineConflict) {
		t.Fatalf("deadline shortening allowed: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE assessment_attempts SET deadline=now()-interval '1 minute' WHERE id=$1`, attempt); err != nil {
		t.Fatal(err)
	}
	request.NewDeadline = &later
	if _, err := repo.ExtendDeadline(ctx, request); !errors.Is(err, ErrAssessmentDeadlineConflict) {
		t.Fatalf("expired assessment extended: %v", err)
	}
}
