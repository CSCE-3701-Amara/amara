package database

import (
	"slices"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/cand/ports"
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

func TestCandidateJobInterestsPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, candidateFeatureFixture); err != nil {
		t.Fatal(err)
	}
	interests := NewJobInterestRepository(pool)
	for range 2 {
		if ok, err := interests.SavePosting(ctx, featureCandidate, featurePosting); err != nil || !ok {
			t.Fatalf("save published posting = %v, %v", ok, err)
		}
		if ok, err := interests.FollowCompany(ctx, featureCandidate, featureCompany); err != nil || !ok {
			t.Fatalf("follow active company = %v, %v", ok, err)
		}
	}
	if ok, err := interests.SavePosting(ctx, featureCandidate, featureDraft); err != nil || ok {
		t.Fatalf("save draft posting = %v, %v", ok, err)
	}
	ids, err := NewJobInterestRepository(pool).ListIDs(ctx, featureCandidate)
	if err != nil || !slices.Equal(ids.SavedPostingIDs, []string{featurePosting}) || !slices.Equal(ids.FollowedCompanyIDs, []string{featureCompany}) ||
		!slices.Equal(ids.FollowedCompanies, []ports.FollowedCompany{{ID: featureCompany, Name: "Example Labs"}}) {
		t.Fatalf("persisted interests = %+v, %v", ids, err)
	}
	for _, filter := range []ports.FeedInterest{ports.FeedSaved, ports.FeedFollowing} {
		for _, candidate := range []string{featureCandidate, featureOther} {
			result, err := NewJobFeedRepository(pool).ListPublished(ctx, ports.JobFeedQuery{CandidateID: candidate, Interest: filter, Limit: 10})
			want := 0
			if candidate == featureCandidate {
				want = 1
			}
			if err != nil || len(result.Postings) != want || (want == 1 && result.Postings[0].ID != featurePosting) {
				t.Fatalf("feed %v for %s = %+v, %v", filter, candidate, result, err)
			}
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE job_postings SET max_applications = 1 WHERE id = $1::uuid", featurePosting); err != nil {
		t.Fatal(err)
	}
	saved, err := NewJobFeedRepository(pool).ListPublished(ctx, ports.JobFeedQuery{CandidateID: featureCandidate, Interest: ports.FeedSaved, Limit: 10})
	if err != nil || len(saved.Postings) != 1 || !saved.Postings[0].ApplicationsFull {
		t.Fatalf("saved feed did not mark the full posting: %+v, %v", saved, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE companies SET banned = true"); err != nil {
		t.Fatal(err)
	}
	if ok, err := interests.FollowCompany(ctx, featureOther, featureCompany); err != nil || ok {
		t.Fatalf("follow banned company = %v, %v", ok, err)
	}
	for _, filter := range []ports.FeedInterest{ports.FeedSaved, ports.FeedFollowing} {
		result, err := NewJobFeedRepository(pool).ListPublished(ctx, ports.JobFeedQuery{CandidateID: featureCandidate, Interest: filter, Limit: 10})
		if err != nil || len(result.Postings) != 0 {
			t.Fatalf("feed %v exposed banned company posting: %+v, %v", filter, result, err)
		}
	}
	for range 2 {
		if err := interests.UnsavePosting(ctx, featureCandidate, featurePosting); err != nil {
			t.Fatal(err)
		}
		if err := interests.UnfollowCompany(ctx, featureCandidate, featureCompany); err != nil {
			t.Fatal(err)
		}
	}
	ids, err = interests.ListIDs(ctx, featureCandidate)
	if err != nil || len(ids.SavedPostingIDs) != 0 || len(ids.FollowedCompanyIDs) != 0 {
		t.Fatalf("removed interests = %+v, %v", ids, err)
	}
}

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
		INSERT INTO assessment_results (id, instance_id, passed, score, feedback, is_disclosed, feedback_is_ai_generated)
		VALUES (md5('result')::uuid, md5('instance')::uuid, false, 62, 'Private assessment feedback', false, true);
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
		{name: "approved and disclosed", update: "UPDATE assessment_results SET disclosed_at = now(), feedback_approved_at = now()", outcome: true, feedback: true},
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
			if check.outcome && (result.Score == nil || *result.Score != 62) {
				t.Errorf("released score = %v, want 62", result.Score)
			}
			if !check.outcome && result.Score != nil {
				t.Errorf("undisclosed score leaked: %v", *result.Score)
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

func TestCandidateAssessmentResultsReportCompletedEvaluationBeforeDisclosure(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, candidateFeatureFixture+`
		INSERT INTO pipeline_versions (id, version_number) VALUES (md5('completed-version')::uuid, 1);
		INSERT INTO pipeline_stages (id, version_id, name, module_type)
		VALUES (md5('completed-stage')::uuid, md5('completed-version')::uuid, 'Assessment', 'assessment');
		INSERT INTO pipeline_executions (id, application_id, pipeline_version_id)
		VALUES (md5('completed-execution')::uuid, '00000000-0000-0000-0000-000000000130', md5('completed-version')::uuid);
		INSERT INTO stage_executions (id, pipeline_execution_id, stage_id, status)
		VALUES (md5('completed-stage-execution')::uuid, md5('completed-execution')::uuid,
			md5('completed-stage')::uuid, 'held');
		INSERT INTO assessment_instances (id, application_id, stage_id, status)
		VALUES (md5('completed-instance')::uuid, '00000000-0000-0000-0000-000000000130',
			md5('completed-stage')::uuid, 'scored');
		INSERT INTO assessment_attempts (id, stage_execution_id, candidate_id, instance_id, status,
			deadline, submitted_at, final_evidence, evaluated_at, final_score)
		VALUES (md5('completed-attempt')::uuid, md5('completed-stage-execution')::uuid,
			'00000000-0000-0000-0000-000000000101', md5('completed-instance')::uuid, 'scored',
			now() + interval '1 hour', now(), '[]', now(), 62);
		INSERT INTO assessment_results(id,instance_id,passed,score,is_disclosed,attempt_id,scored_at)
		VALUES(md5('completed-result')::uuid,md5('completed-instance')::uuid,NULL,62,false,
			md5('completed-attempt')::uuid,now());
	`); err != nil {
		t.Fatal(err)
	}

	results, found, err := NewAssessmentResultRepository(pool).ListByCandidateApplication(
		ctx, featureCandidate, featureApplication,
	)
	if err != nil || !found || len(results) != 1 {
		t.Fatalf("candidate results = %+v, %v, %v", results, found, err)
	}
	result := results[0]
	if result.Status != "evaluated" || result.Released || result.Score != nil || result.Outcome != nil {
		t.Fatalf("undisclosed completed result = %+v; expected evaluated status without score or outcome", result)
	}
	if _, err := pool.Exec(ctx, `UPDATE assessment_results SET disclosed_at=now(),is_disclosed=true
		WHERE instance_id=md5('completed-instance')::uuid`); err != nil {
		t.Fatal(err)
	}
	results, found, err = NewAssessmentResultRepository(pool).ListByCandidateApplication(
		ctx, featureCandidate, featureApplication,
	)
	if err != nil || !found || len(results) != 1 || !results[0].Released ||
		results[0].Score == nil || *results[0].Score != 62 || results[0].Outcome != nil {
		t.Fatalf("released held result = %+v, %v, %v", results, found, err)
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
