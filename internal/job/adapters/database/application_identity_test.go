package database

import (
	"encoding/json"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestPostingApplicationsReleaseIdentityOnlyAfterRevealPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies(id,email,password_hash,salt,legal_name)
		VALUES(md5('posting-identity-company')::uuid,'posting-identity@example.test','','','Company');
		INSERT INTO candidates(id,name,email,password_hash,salt,created_at)
		VALUES(md5('posting-identity-candidate')::uuid,'Private Candidate','private@example.test','','',now());
		INSERT INTO job_postings(id,company_id,title)
		VALUES(md5('posting-identity-job')::uuid,md5('posting-identity-company')::uuid,'Role');
		INSERT INTO applications(id,posting_id,cand_id,status)
		VALUES(md5('posting-identity-app')::uuid,md5('posting-identity-job')::uuid,md5('posting-identity-candidate')::uuid,'admitted');
		INSERT INTO pipelines(id,posting_id,anonymity_enabled,identity_reveal_point)
		VALUES(md5('posting-identity-pipeline')::uuid,md5('posting-identity-job')::uuid,true,'finalist');
		INSERT INTO pipeline_versions(id,pipeline_id,version_number)
		VALUES(md5('posting-identity-version')::uuid,md5('posting-identity-pipeline')::uuid,1);
		INSERT INTO pipeline_executions(id,application_id,pipeline_version_id)
		VALUES(md5('posting-identity-execution')::uuid,md5('posting-identity-app')::uuid,md5('posting-identity-version')::uuid);
	`)
	if err != nil {
		t.Fatal(err)
	}
	var companyID, postingID, candidateID, applicationID string
	if err := pool.QueryRow(ctx, `SELECT md5('posting-identity-company')::uuid::text,
		md5('posting-identity-job')::uuid::text, md5('posting-identity-candidate')::uuid::text,
		md5('posting-identity-app')::uuid::text`).Scan(&companyID, &postingID, &candidateID, &applicationID); err != nil {
		t.Fatal(err)
	}
	repo := NewApplicationRepository(pool)
	assertIdentity := func(wantVisible bool) {
		t.Helper()
		page, err := repo.ListForPosting(ctx, companyID, postingID, "", nil, 20, 0)
		var result struct {
			Data []map[string]any `json:"data"`
		}
		if err != nil || json.Unmarshal(page, &result) != nil || len(result.Data) != 1 {
			t.Fatalf("posting applications = %s, %v", page, err)
		}
		row := result.Data[0]
		identity, visible := row["identity"].(map[string]any)
		application, ok := row["application"].(map[string]any)
		if !ok || visible != wantVisible || application["identityHidden"] != !wantVisible ||
			(visible && (identity["candidateId"] != candidateID || identity["name"] != "Private Candidate")) {
			t.Fatalf("identity visibility = %v, row = %#v", visible, row)
		}
		if application["id"] != applicationID {
			t.Fatalf("wrong application row: %#v", row)
		}
	}
	assertIdentity(false)
	if _, err := pool.Exec(ctx, `INSERT INTO identity_reveal_records(id,candidate_id,revealed_by,application_id)
		VALUES(gen_random_uuid(),$1::uuid,$2::uuid,$3::uuid)`, candidateID, companyID, applicationID); err != nil {
		t.Fatal(err)
	}
	assertIdentity(true)
}
