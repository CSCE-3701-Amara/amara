package database

import (
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestCompanyCandidateProfileFailsClosedUntilIdentityPolicyAllowsRevealPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies(id,email,password_hash,salt,legal_name)
		VALUES(md5('profile-identity-company')::uuid,'profile-identity@example.test','','','Company');
		INSERT INTO candidates(id,name,email,password_hash,salt,created_at,github_profile)
		VALUES(md5('profile-identity-candidate')::uuid,'Profile Candidate','profile-candidate@example.test','','',now(),'https://github.com/candidate');
		INSERT INTO job_postings(id,company_id,title)
		VALUES(md5('profile-identity-job')::uuid,md5('profile-identity-company')::uuid,'Role');
		INSERT INTO applications(id,posting_id,cand_id,status)
		VALUES(md5('profile-identity-app')::uuid,md5('profile-identity-job')::uuid,md5('profile-identity-candidate')::uuid,'admitted');
	`)
	if err != nil {
		t.Fatal(err)
	}
	var companyID, applicationID, candidateID string
	if err := pool.QueryRow(ctx, `SELECT md5('profile-identity-company')::uuid::text,
		md5('profile-identity-app')::uuid::text, md5('profile-identity-candidate')::uuid::text`).
		Scan(&companyID, &applicationID, &candidateID); err != nil {
		t.Fatal(err)
	}
	repo, err := NewProfileRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := repo.GetCandidateForCompanyApplication(ctx, companyID, applicationID)
	if err != nil || !profile.IdentityHidden || profile.CandidateID != nil || profile.Name != nil || profile.GithubProfile != nil {
		t.Fatalf("profile without pipeline policy = %+v, %v", profile, err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO pipelines(id,posting_id,anonymity_enabled,identity_reveal_point)
		VALUES(md5('profile-identity-pipeline')::uuid,md5('profile-identity-job')::uuid,true,'finalist');
		INSERT INTO pipeline_versions(id,pipeline_id,version_number)
		VALUES(md5('profile-identity-version')::uuid,md5('profile-identity-pipeline')::uuid,1);
		INSERT INTO pipeline_executions(id,application_id,pipeline_version_id)
		VALUES(md5('profile-identity-execution')::uuid,md5('profile-identity-app')::uuid,md5('profile-identity-version')::uuid);
	`); err != nil {
		t.Fatal(err)
	}
	profile, err = repo.GetCandidateForCompanyApplication(ctx, companyID, applicationID)
	if err != nil || !profile.IdentityHidden || profile.CandidateID != nil || profile.GithubProfile != nil {
		t.Fatalf("anonymous profile before release = %+v, %v", profile, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity_reveal_records(id,candidate_id,revealed_by,application_id)
		VALUES(gen_random_uuid(),$1::uuid,$2::uuid,$3::uuid)`, candidateID, companyID, applicationID); err != nil {
		t.Fatal(err)
	}
	profile, err = repo.GetCandidateForCompanyApplication(ctx, companyID, applicationID)
	if err != nil || profile.IdentityHidden || profile.CandidateID == nil || *profile.CandidateID != candidateID ||
		profile.Name == nil || *profile.Name != "Profile Candidate" ||
		profile.GithubProfile == nil || *profile.GithubProfile != "https://github.com/candidate" {
		t.Fatalf("profile after release = %+v, %v", profile, err)
	}
}
