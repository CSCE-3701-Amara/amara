package database

import (
	"slices"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

const (
	featureCandidate   = "00000000-0000-0000-0000-000000000101"
	featureOther       = "00000000-0000-0000-0000-000000000102"
	featureCompany     = "00000000-0000-0000-0000-000000000110"
	featurePosting     = "00000000-0000-0000-0000-000000000120"
	featureDraft       = "00000000-0000-0000-0000-000000000121"
	featureApplication = "00000000-0000-0000-0000-000000000130"
)

func TestCandidateCredentialsReadPersistedOwnerAwardsPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, candidateFeatureFixture+
		`
		INSERT INTO candidate_amarat (cand_id, amara_title, company_id, definition_snapshot, level, definition_version, awarded_at)
		VALUES ('00000000-0000-0000-0000-000000000101', 'Legacy award', NULL, NULL, NULL, NULL, now() - interval '1 day'),
		       ('00000000-0000-0000-0000-000000000101', 'Modern award', '00000000-0000-0000-0000-000000000110',
		        '{"crest":"shield","domain":"Backend"}', 'Advanced', 3, now()),
		       ('00000000-0000-0000-0000-000000000102', 'Private award', NULL, NULL, NULL, NULL, now());
	`); err != nil {
		t.Fatal(err)
	}
	credentials, err := NewCredentialRepository(pool).List(ctx, featureCandidate)
	if err != nil || len(credentials) != 2 {
		t.Fatalf("credentials = %+v, %v", credentials, err)
	}
	modern, legacy := credentials[0], credentials[1]
	if modern.Name != "Modern award" || modern.Crest != "shield" || modern.Skill != "Backend" ||
		modern.Level != "Advanced" || modern.Issuer != "Example Labs" || modern.DefinitionVersion == nil || *modern.DefinitionVersion != 3 {
		t.Errorf("modern credential = %+v", modern)
	}
	if legacy.Name != "Legacy award" || legacy.Skill != "Legacy award" || legacy.DefinitionVersion != nil {
		t.Errorf("legacy credential = %+v", legacy)
	}
}

const candidateFeatureFixture = `
	INSERT INTO candidates (id, name, email, password_hash, salt, created_at)
	VALUES ('00000000-0000-0000-0000-000000000101', 'Owner', 'owner@example.test', '', '', now()),
	       ('00000000-0000-0000-0000-000000000102', 'Other', 'other@example.test', '', '', now());
	INSERT INTO companies (id, email, password_hash, salt, legal_name, display_name)
	VALUES ('00000000-0000-0000-0000-000000000110', 'company@example.test', '', '', 'Example Holdings', 'Example Labs');
	INSERT INTO job_postings (id, company_id, title, status, published_at)
	VALUES ('00000000-0000-0000-0000-000000000120', '00000000-0000-0000-0000-000000000110', 'Public role', 'published', now()),
	       ('00000000-0000-0000-0000-000000000121', '00000000-0000-0000-0000-000000000110', 'Draft role', 'draft', NULL);
	INSERT INTO applications (id, posting_id, cand_id, status)
	VALUES ('00000000-0000-0000-0000-000000000130', '00000000-0000-0000-0000-000000000120', '00000000-0000-0000-0000-000000000101', 'admitted');
`

func TestCandidateAssessmentResultsDisclosurePostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, candidateFeatureFixture+`
		INSERT INTO pipeline_versions (id, version_number) VALUES (md5('version')::uuid, 1);
		INSERT INTO pipeline_stages (id, version_id, name, module_type)
		VALUES (md5('stage')::uuid, md5('version')::uuid, 'Assessment', 'assessment');
		INSERT INTO assessment_instances (id, application_id, stage_id, status)
		VALUES (md5('instance')::uuid, '00000000-0000-0000-0000-000000000130', md5('stage')::uuid, 'completed');
		INSERT INTO assessment_results (id, instance_id, passed, feedback, is_disclosed, feedback_is_ai_generated)
		VALUES (md5('result')::uuid, md5('instance')::uuid, false, 'Private assessment feedback', false, true);
	`); err != nil {
		t.Fatal(err)
	}
	repo := NewAssessmentResultRepository(pool)
	if results, found, err := repo.ListByCandidateApplication(ctx, featureOther, featureApplication); err != nil || found || len(results) != 0 {
		t.Fatalf("cross-candidate results = %+v, %v, %v", results, found, err)
	}
	for _, check := range []struct {
		name, update      string
		outcome, feedback bool
	}{
		{name: "private"},
		{name: "approved without disclosure", update: "UPDATE assessment_results SET feedback_approved_at = now()"},
		{name: "disclosed without approval", update: "UPDATE assessment_results SET disclosed_at = now(), feedback_approved_at = NULL", outcome: true},
		{name: "approved and disclosed", update: "UPDATE assessment_results SET feedback_approved_at = now()", outcome: true, feedback: true},
	} {
		t.Run(check.name, func(t *testing.T) {
			if check.update != "" {
				if _, err := pool.Exec(ctx, check.update); err != nil {
					t.Fatal(err)
				}
			}
			results, found, err := repo.ListByCandidateApplication(ctx, featureCandidate, featureApplication)
			if err != nil || !found || len(results) != 1 {
				t.Fatalf("owner results = %+v, %v, %v", results, found, err)
			}
			result := results[0]
			if result.Status != "evaluated" || (result.Outcome != nil) != check.outcome || (result.Feedback != nil) != check.feedback {
				t.Fatalf("unexpected disclosure: %+v", result)
			}
			if check.outcome && result.Outcome.Passed {
				t.Error("released failure was mapped to a pass")
			}
			if check.feedback && (result.Feedback.Text == nil || *result.Feedback.Text != "Private assessment feedback" || !result.Feedback.AIGenerated) {
				t.Errorf("released feedback = %+v", result.Feedback)
			}
		})
	}
}

func TestLegacyAssessmentImprovementDisclosurePostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, candidateFeatureFixture+`
		INSERT INTO application_assessments (application_id, assessment_id, status, evaluation_status,
			passed, evaluated_at, result_disclosed_at, feedback_disclosed_at, feedback_strengths, areas_for_improvement)
		VALUES ('00000000-0000-0000-0000-000000000130', md5('legacy-result')::uuid, 'completed', 'evaluated',
			true, now() AT TIME ZONE 'UTC', (now() AT TIME ZONE 'UTC') + interval '1 hour',
			now() AT TIME ZONE 'UTC', '["Clear naming"]', '["Cover empty inputs"]');
	`); err != nil {
		t.Fatal(err)
	}
	repo := NewAssessmentResultRepository(pool)
	results, found, err := repo.ListByCandidateApplication(ctx, featureCandidate, featureApplication)
	if err != nil || !found || len(results) != 1 || results[0].Outcome != nil || results[0].Feedback == nil ||
		!slices.Equal(results[0].Feedback.AreasForImprovement, []string{"Cover empty inputs"}) {
		t.Fatalf("partially disclosed legacy result: %+v, %v", results, err)
	}
}
