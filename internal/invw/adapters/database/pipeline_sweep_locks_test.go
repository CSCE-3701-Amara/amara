package database

import (
	"context"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestPipelineSweepsSkipBusyApplications(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES(md5('sweep-company')::uuid,'sweep@example.test','','','Sweep');
 INSERT INTO candidates(id,name,email,password_hash,salt,created_at)
 SELECT md5('sweep-candidate-'||n)::uuid,'Candidate','sweep-'||n||'@example.test','','',now() FROM generate_series(1,3) n;
 INSERT INTO job_postings(id,company_id,title) VALUES(md5('sweep-posting')::uuid,md5('sweep-company')::uuid,'Role');
 INSERT INTO pipelines(id,posting_id,status) VALUES(md5('sweep-pipeline')::uuid,md5('sweep-posting')::uuid,'published');
 INSERT INTO pipeline_versions(id,pipeline_id,version_number,is_published,published_at) VALUES(md5('sweep-version')::uuid,md5('sweep-pipeline')::uuid,1,true,now());
 UPDATE pipelines SET published_version_id=md5('sweep-version')::uuid WHERE id=md5('sweep-pipeline')::uuid;
 INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order,scheduled_start_at,scheduled_end_at,advancement_rule)
 VALUES(md5('sweep-stage')::uuid,md5('sweep-version')::uuid,'Stage','assessment',1,now()-interval '1 hour',now()+interval '1 day','manual');
 INSERT INTO applications(id,posting_id,cand_id,status,screened_out)
 SELECT md5('sweep-application-'||n)::uuid,md5('sweep-posting')::uuid,md5('sweep-candidate-'||n)::uuid,'admitted',false FROM generate_series(1,3) n;
 INSERT INTO pipeline_executions(id,application_id,pipeline_version_id)
 VALUES(md5('sweep-existing-execution')::uuid,md5('sweep-application-1')::uuid,md5('sweep-version')::uuid);
 INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status,available_at,deadline)
 VALUES(md5('sweep-existing-stage')::uuid,md5('sweep-existing-execution')::uuid,md5('sweep-stage')::uuid,'available',now(),now()+interval '1 day');
 `)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, `SELECT id FROM applications WHERE id IN (md5('sweep-application-1')::uuid,md5('sweep-application-3')::uuid) FOR NO KEY UPDATE`); err != nil {
		t.Fatal(err)
	}
	sweepCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := SpawnAssessmentInstances(sweepCtx, pool); err != nil {
		t.Fatalf("admission blocked behind a busy application: %v", err)
	}
	var free, busy bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pipeline_executions WHERE application_id=md5('sweep-application-2')::uuid),EXISTS(SELECT 1 FROM pipeline_executions WHERE application_id=md5('sweep-application-3')::uuid)`).Scan(&free, &busy); err != nil {
		t.Fatal(err)
	}
	if !free || busy {
		t.Fatalf("free application admitted=%v, busy application admitted=%v", free, busy)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO interviews(id,stage_execution_id,scheduled_start_at,scheduled_end_at,status,outcome,rubric_snapshot)
 SELECT gen_random_uuid(),se.id,now()-interval '2 hours',now()-interval '1 hour','completed','interviewer_absent','[]'
 FROM stage_executions se JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 WHERE pe.application_id IN (md5('sweep-application-1')::uuid,md5('sweep-application-2')::uuid)`); err != nil {
		t.Fatal(err)
	}
	if err := ReconcileAdvancement(sweepCtx, pool); err != nil {
		t.Fatalf("advancement blocked behind a busy application: %v", err)
	}
	var freeState, busyState string
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT se.status FROM stage_executions se JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id WHERE pe.application_id=md5('sweep-application-2')::uuid),
 (SELECT se.status FROM stage_executions se JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id WHERE pe.application_id=md5('sweep-application-1')::uuid)`).Scan(&freeState, &busyState); err != nil {
		t.Fatal(err)
	}
	if freeState != "held" || busyState != "available" {
		t.Fatalf("free stage=%s busy stage=%s", freeState, busyState)
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := SpawnAssessmentInstances(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := ReconcileAdvancement(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_executions WHERE pipeline_version_id=md5('sweep-version')::uuid`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Fatalf("deferred applications not retried: got %d executions", total)
	}
}
