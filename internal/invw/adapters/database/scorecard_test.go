package database

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestApplicationScorecardHonorsIdentityReleasePostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO candidates(id,name,email,password_hash,salt,created_at)
		VALUES(md5('scorecard-candidate')::uuid,'Scorecard Candidate','scorecard@example.test','','',now());
		INSERT INTO companies(id,email,password_hash,salt,legal_name)
		VALUES(md5('scorecard-company')::uuid,'scorecard-co@example.test','','','Scorecard Co'),
		      (md5('scorecard-other-company')::uuid,'scorecard-other@example.test','','','Other Co');
		INSERT INTO job_postings(id,company_id,title)
		VALUES(md5('scorecard-job')::uuid,md5('scorecard-company')::uuid,'Engineer');
		INSERT INTO applications(id,posting_id,cand_id,status)
		VALUES(md5('scorecard-application')::uuid,md5('scorecard-job')::uuid,md5('scorecard-candidate')::uuid,'admitted');
		INSERT INTO pipelines(id,posting_id,anonymity_enabled,identity_reveal_point)
		VALUES(md5('scorecard-pipeline')::uuid,md5('scorecard-job')::uuid,true,'finalist');
		INSERT INTO pipeline_versions(id,pipeline_id,version_number)
		VALUES(md5('scorecard-version')::uuid,md5('scorecard-pipeline')::uuid,1);
		INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order,advancement_rule)
		VALUES(md5('scorecard-stage')::uuid,md5('scorecard-version')::uuid,'Technical review','assessment',1,'completion');
		INSERT INTO pipeline_executions(id,application_id,pipeline_version_id)
		VALUES(md5('scorecard-execution')::uuid,md5('scorecard-application')::uuid,md5('scorecard-version')::uuid);
		INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status,score)
		VALUES(md5('scorecard-stage-execution')::uuid,md5('scorecard-execution')::uuid,md5('scorecard-stage')::uuid,'passed',88);
	`)
	if err != nil {
		t.Fatal(err)
	}
	var companyID, otherCompanyID, applicationID, candidateID string
	if err := pool.QueryRow(ctx, `SELECT md5('scorecard-company')::uuid::text,
		md5('scorecard-other-company')::uuid::text, md5('scorecard-application')::uuid::text,
		md5('scorecard-candidate')::uuid::text`).Scan(&companyID, &otherCompanyID, &applicationID, &candidateID); err != nil {
		t.Fatal(err)
	}
	repo := NewOfferRepository(pool)
	scorecard, err := repo.GetApplicationScorecard(ctx, companyID, applicationID)
	if err != nil {
		t.Fatal(err)
	}
	var beforeRelease struct {
		Identity json.RawMessage `json:"identity"`
		Stages   []struct {
			StageName string `json:"stageName"`
			Status    string `json:"status"`
			Score     int    `json:"score"`
		} `json:"stages"`
		MeanScore float64 `json:"meanScore"`
	}
	if err := json.Unmarshal(scorecard, &beforeRelease); err != nil ||
		len(beforeRelease.Identity) != 0 || len(beforeRelease.Stages) != 1 ||
		beforeRelease.Stages[0].StageName != "Technical review" ||
		beforeRelease.Stages[0].Status != "passed" || beforeRelease.Stages[0].Score != 88 ||
		beforeRelease.MeanScore != 88 {
		t.Fatalf("scorecard before release = %s, %v", scorecard, err)
	}
	if _, err := repo.GetApplicationScorecard(ctx, otherCompanyID, applicationID); !errors.Is(err, domain.ErrOfferNotFound) {
		t.Fatalf("cross-company scorecard error = %v, want not found", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity_reveal_records(id,candidate_id,revealed_by,application_id)
		VALUES(gen_random_uuid(),$1::uuid,$2::uuid,$3::uuid)`, candidateID, companyID, applicationID); err != nil {
		t.Fatal(err)
	}
	scorecard, err = repo.GetApplicationScorecard(ctx, companyID, applicationID)
	if err != nil {
		t.Fatal(err)
	}
	var afterRelease struct {
		Identity struct {
			CandidateID string `json:"candidateId"`
			Name        string `json:"name"`
		} `json:"identity"`
	}
	if err := json.Unmarshal(scorecard, &afterRelease); err != nil ||
		afterRelease.Identity.CandidateID != candidateID || afterRelease.Identity.Name != "Scorecard Candidate" {
		t.Fatalf("scorecard after release = %s, %v", scorecard, err)
	}
}
