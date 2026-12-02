package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"github.com/gin-gonic/gin"
)

func TestInterviewAvailabilityUsesOwnWindowsAndOffersConcreteCommonSlots(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Postgres(t)
	start := time.Now().UTC().Truncate(time.Minute).Add(30 * time.Hour)
	firstEnd := start.Add(4 * time.Hour)
	secondStart := start.Add(time.Hour)
	secondEnd := firstEnd.Add(-time.Hour)
	stageStart := start.Add(-time.Hour)
	stageEnd := firstEnd.Add(time.Hour)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
		INSERT INTO candidates (id,name,email,password_hash,salt,created_at)
		VALUES ('00000000-0000-0000-0000-000000000001','Ada Candidate','ada@example.test','','',now());
		INSERT INTO companies (id,email,password_hash,salt,legal_name)
		VALUES ('00000000-0000-0000-0000-000000000002','company@example.test','','','Amara');
		INSERT INTO interviewers (id,company_id,name,email,password_hash,salt,created_at) VALUES
		('00000000-0000-0000-0000-000000000040','00000000-0000-0000-0000-000000000002','Interviewer One','one@example.test','','',now()),
		('00000000-0000-0000-0000-000000000041','00000000-0000-0000-0000-000000000002','Interviewer Two','two@example.test','','',now());
		INSERT INTO job_postings (id,company_id,title) VALUES
		('00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000002','Software Engineer');
		INSERT INTO applications (id,posting_id,cand_id,status,submitted_at,screened_out) VALUES
		('00000000-0000-0000-0000-000000000004','00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000001','admitted',now(),false);
		INSERT INTO pipelines (id,posting_id) VALUES
		('00000000-0000-0000-0000-000000000005','00000000-0000-0000-0000-000000000003');
		INSERT INTO pipeline_versions (id,pipeline_id,version_number,is_published) VALUES
		('00000000-0000-0000-0000-000000000006','00000000-0000-0000-0000-000000000005',1,true);
		UPDATE pipelines SET published_version_id='00000000-0000-0000-0000-000000000006';
	`)
	exec(`INSERT INTO pipeline_stages (id,version_id,name,module_type,stage_order,scheduled_start_at,scheduled_end_at,interview_configuration)
		VALUES ('00000000-0000-0000-0000-000000000007','00000000-0000-0000-0000-000000000006','Hiring Interview','live_interview',1,$1,$2,'{"durationMinutes":60}')`, stageStart, stageEnd)
	exec(`INSERT INTO pipeline_executions (id,application_id,pipeline_version_id,status)
		VALUES ('00000000-0000-0000-0000-000000000008','00000000-0000-0000-0000-000000000004','00000000-0000-0000-0000-000000000006','active')`)
	exec(`INSERT INTO stage_executions (id,pipeline_execution_id,stage_id,status,available_at,deadline)
		VALUES ('00000000-0000-0000-0000-000000000009','00000000-0000-0000-0000-000000000008','00000000-0000-0000-0000-000000000007','available',now(),$1)`, stageEnd)
	exec(`INSERT INTO interviews (id,stage_execution_id,scheduled_start_at,scheduled_end_at,status,rubric_snapshot)
		VALUES ('00000000-0000-0000-0000-000000000010','00000000-0000-0000-0000-000000000009',$1::timestamptz,$1::timestamptz+interval '1 hour','pending_confirmation','[]')`, start)
	exec(`INSERT INTO interviewer_assignments (interview_id,interviewer_id,interviewer_email,available_slots) VALUES
		('00000000-0000-0000-0000-000000000010','00000000-0000-0000-0000-000000000040','one@example.test',$1::jsonb),
		('00000000-0000-0000-0000-000000000010','00000000-0000-0000-0000-000000000041','two@example.test',$2::jsonb)`, jsonSlots(t, start, firstEnd), jsonSlots(t, secondStart, secondEnd))

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	NewInterviewHandler(database.NewInterviewRepository(pool), outcomeSessions{}, nil, nil).RegisterRoutes(router.Group("/v1"))
	request := func(method, path, token, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "amara_session", Value: token})
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, res.Code, want, res.Body)
		}
		return res
	}
	calendarStatus := request(http.MethodGet, "/v1/google-calendar/status", "candidate", "", http.StatusOK)
	if !strings.Contains(calendarStatus.Body.String(), `"configured":false`) {
		t.Fatalf("candidate should see that Google Calendar is not configured: %s", calendarStatus.Body)
	}
	detail := request(http.MethodGet, "/v1/interviews/00000000-0000-0000-0000-000000000010", "candidate", "", http.StatusOK)
	var candidateDetail struct {
		CalendarReady *bool `json:"calendarReady"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &candidateDetail); err != nil {
		t.Fatalf("candidate interview projection should be valid JSON: %v", err)
	}
	if candidateDetail.CalendarReady == nil || *candidateDetail.CalendarReady || strings.Contains(detail.Body.String(), "ada@example.test") {
		t.Fatalf("candidate interview projection should report readiness without exposing contact details: %s", detail.Body)
	}
	applicationInterviews := request(http.MethodGet, "/v1/applications/00000000-0000-0000-0000-000000000004/interviews", "candidate", "", http.StatusOK)
	var linkedInterviews []struct {
		ID      string `json:"id"`
		StageID string `json:"stageId"`
	}
	if err := json.Unmarshal(applicationInterviews.Body.Bytes(), &linkedInterviews); err != nil || len(linkedInterviews) != 1 || linkedInterviews[0].StageID != "00000000-0000-0000-0000-000000000007" {
		t.Fatalf("application interview must identify its pipeline stage: %s (%v)", applicationInterviews.Body, err)
	}
	otherApplicationInterviews := request(http.MethodGet, "/v1/applications/00000000-0000-0000-0000-000000000004/interviews", "other-candidate", "", http.StatusOK)
	if otherApplicationInterviews.Body.String() != "[]" {
		t.Fatalf("application interviews exposed another candidate's interview: %s", otherApplicationInterviews.Body)
	}
	interviewer := request(http.MethodGet, "/v1/interviews/00000000-0000-0000-0000-000000000010/availability", "interviewer", "", http.StatusOK)
	var own []database.InterviewSlot
	if err := json.Unmarshal(interviewer.Body.Bytes(), &own); err != nil || len(own) != 1 || !own[0].StartAt.Equal(start) {
		t.Fatalf("interviewer should see their own window: %s (%v)", interviewer.Body, err)
	}
	availabilityBody, err := json.Marshal(map[string]any{"slots": []database.InterviewSlot{
		{StartAt: secondStart, EndAt: firstEnd},
		{StartAt: start, EndAt: secondStart},
	}})
	if err != nil {
		t.Fatal(err)
	}
	savedAvailability := request(http.MethodPut, "/v1/interviews/00000000-0000-0000-0000-000000000010/availability", "interviewer", string(availabilityBody), http.StatusOK)
	var sortedOwn []database.InterviewSlot
	if err := json.Unmarshal(savedAvailability.Body.Bytes(), &sortedOwn); err != nil || len(sortedOwn) != 2 || !sortedOwn[0].StartAt.Equal(start) || !sortedOwn[1].StartAt.Equal(secondStart) {
		t.Fatalf("saved availability should be sorted and returned: %s (%v)", savedAvailability.Body, err)
	}
	t.Run("multi-day availability respects stage boundaries and timezone offsets", func(t *testing.T) {
		longEnd := stageStart.Add(72 * time.Hour)
		exec(`UPDATE pipeline_stages SET scheduled_end_at=$1 WHERE id='00000000-0000-0000-0000-000000000007'`, longEnd)
		defer exec(`UPDATE pipeline_stages SET scheduled_end_at=$1 WHERE id='00000000-0000-0000-0000-000000000007'`, stageEnd)
		offset := time.FixedZone("UTC+02", 2*60*60)
		body, err := json.Marshal(map[string]any{"slots": []database.InterviewSlot{
			{StartAt: stageStart.In(offset), EndAt: longEnd.In(offset)},
		}})
		if err != nil {
			t.Fatal(err)
		}
		path := "/v1/interviews/00000000-0000-0000-0000-000000000010/availability"
		res := request(http.MethodPut, path, "interviewer", string(body), http.StatusOK)
		var saved []database.InterviewSlot
		if err := json.Unmarshal(res.Body.Bytes(), &saved); err != nil || len(saved) != 1 || !saved[0].StartAt.Equal(stageStart) || !saved[0].EndAt.Equal(longEnd) {
			t.Fatalf("multi-day window was not saved: %s (%v)", res.Body, err)
		}
		for _, invalid := range [][]database.InterviewSlot{
			{{StartAt: stageStart.Add(-time.Minute), EndAt: longEnd}},
			{{StartAt: stageStart, EndAt: longEnd.Add(time.Minute)}},
			{{StartAt: longEnd, EndAt: stageStart}},
			{{StartAt: stageStart, EndAt: longEnd}, {StartAt: start, EndAt: firstEnd}},
		} {
			body, err := json.Marshal(map[string]any{"slots": invalid})
			if err != nil {
				t.Fatal(err)
			}
			request(http.MethodPut, path, "interviewer", string(body), http.StatusUnprocessableEntity)
		}
		res = request(http.MethodGet, path, "interviewer", "", http.StatusOK)
		if err := json.Unmarshal(res.Body.Bytes(), &saved); err != nil || len(saved) != 1 || !saved[0].EndAt.Equal(longEnd) {
			t.Fatalf("invalid replacement changed saved availability: %s (%v)", res.Body, err)
		}
		request(http.MethodPut, path, "interviewer", string(availabilityBody), http.StatusOK)
	})
	candidate := request(http.MethodGet, "/v1/interviews/00000000-0000-0000-0000-000000000010/availability", "candidate", "", http.StatusOK)
	var common []database.InterviewSlot
	if err := json.Unmarshal(candidate.Body.Bytes(), &common); err != nil || len(common) != 3 {
		t.Fatalf("candidate should see three one-hour common slots: %s (%v)", candidate.Body, err)
	}
	if !common[0].StartAt.Equal(secondStart) || !common[0].EndAt.Equal(secondStart.Add(time.Hour)) ||
		!common[2].StartAt.Equal(secondEnd.Add(-time.Hour)) {
		t.Fatalf("unexpected common slot projection: %+v", common)
	}
	otherInterviewer := request(http.MethodGet, "/v1/interviews/00000000-0000-0000-0000-000000000010/availability", "other-interviewer", "", http.StatusOK)
	var secondOwn []database.InterviewSlot
	if err := json.Unmarshal(otherInterviewer.Body.Bytes(), &secondOwn); err != nil || len(secondOwn) != 1 || !secondOwn[0].StartAt.Equal(secondStart) {
		t.Fatalf("second interviewer should see only their own window: %s (%v)", otherInterviewer.Body, err)
	}
	list := request(http.MethodGet, "/v1/interviews?limit=20&offset=0", "company", "", http.StatusOK)
	for _, expected := range []string{`"anonymousIdentifier"`, `"jobTitle":"Software Engineer"`, `"stageName":"Hiring Interview"`} {
		if !strings.Contains(list.Body.String(), expected) {
			t.Fatalf("interview list missing %s: %s", expected, list.Body)
		}
	}

	repo := database.NewInterviewRepository(pool)
	exec(`INSERT INTO interview_google_connections(account_id,account_type,google_email,encrypted_refresh_token)
		VALUES ('00000000-0000-0000-0000-000000000002','company','calendar@example.test','encrypted-refresh-token')`)
	createCalls := 0
	booked, err := repo.ConfirmWithGoogle(ctx, "00000000-0000-0000-0000-000000000010", "00000000-0000-0000-0000-000000000001", common[0],
		func(connection database.GoogleConnection, attendees []string, title string, gotStart, gotEnd time.Time) (string, string, error) {
			createCalls++
			if connection.AccountType != "company" || connection.Email != "calendar@example.test" || title != "Hiring Interview" || len(attendees) != 3 || !gotStart.Equal(common[0].StartAt) || !gotEnd.Equal(common[0].EndAt) {
				t.Fatalf("unexpected calendar booking data: connection=%+v attendees=%v title=%q slot=%v–%v", connection, attendees, title, gotStart, gotEnd)
			}
			return "google-event-1", "https://meet.google.com/abc-defg-hij", nil
		})
	if err != nil || createCalls != 1 || !strings.Contains(string(booked), `"status": "confirmed"`) {
		t.Fatalf("confirm booking: %s calls=%d err=%v", booked, createCalls, err)
	}
	recipients, err := repo.NotificationRecipients(ctx, "00000000-0000-0000-0000-000000000010")
	if err != nil || len(recipients) != 3 {
		t.Fatalf("notification recipients = %v, %v", recipients, err)
	}
	_, err = repo.ConfirmWithGoogle(ctx, "00000000-0000-0000-0000-000000000010", "00000000-0000-0000-0000-000000000001", common[0],
		func(database.GoogleConnection, []string, string, time.Time, time.Time) (string, string, error) {
			t.Fatal("same-slot confirmation should not create another Google event")
			return "", "", nil
		})
	if err != nil || createCalls != 1 {
		t.Fatalf("idempotent confirmation: calls=%d err=%v", createCalls, err)
	}
	confirmedChoices := request(http.MethodGet, "/v1/interviews/00000000-0000-0000-0000-000000000010/availability", "candidate", "", http.StatusOK)
	var rescheduleChoices []database.InterviewSlot
	if err := json.Unmarshal(confirmedChoices.Body.Bytes(), &rescheduleChoices); err != nil || len(rescheduleChoices) != 1 || !rescheduleChoices[0].StartAt.Equal(common[2].StartAt) {
		t.Fatalf("confirmed interview should omit overlapping options: %s (%v)", confirmedChoices.Body, err)
	}
	updateCalls := 0
	rescheduled, err := repo.RescheduleWithGoogle(ctx, "00000000-0000-0000-0000-000000000010", "00000000-0000-0000-0000-000000000001", rescheduleChoices[0],
		func(connection database.GoogleConnection, eventID string, gotStart, gotEnd time.Time) error {
			updateCalls++
			if connection.AccountType != "company" || eventID != "google-event-1" || !gotStart.Equal(rescheduleChoices[0].StartAt) || !gotEnd.Equal(rescheduleChoices[0].EndAt) {
				t.Fatalf("unexpected calendar reschedule data: connection=%+v event=%q slot=%v–%v", connection, eventID, gotStart, gotEnd)
			}
			return nil
		})
	if err != nil || updateCalls != 1 || !strings.Contains(string(rescheduled), `"rescheduleCount": 1`) {
		t.Fatalf("reschedule booking: %s calls=%d err=%v", rescheduled, updateCalls, err)
	}

	// A stale interview must not create or update a Google event after its
	// execution has stopped or its stage is no longer active.
	staleStates := []struct {
		name           string
		pipelineStatus string
		stageStatus    string
	}{
		{name: "rejected pipeline", pipelineStatus: "rejected", stageStatus: "available"},
		{name: "cancelled pipeline", pipelineStatus: "cancelled", stageStatus: "available"},
		{name: "suspended pipeline", pipelineStatus: "suspended", stageStatus: "available"},
		{name: "completed pipeline", pipelineStatus: "completed", stageStatus: "available"},
		{name: "locked stage", pipelineStatus: "active", stageStatus: "locked"},
		{name: "held stage", pipelineStatus: "active", stageStatus: "held"},
		{name: "pending grading stage", pipelineStatus: "active", stageStatus: "pending_grading"},
		{name: "passed stage", pipelineStatus: "active", stageStatus: "passed"},
		{name: "rejected stage", pipelineStatus: "active", stageStatus: "rejected"},
		{name: "cancelled stage", pipelineStatus: "active", stageStatus: "cancelled"},
	}
	for _, state := range staleStates {
		t.Run("stale confirmation: "+state.name, func(t *testing.T) {
			exec(`UPDATE pipeline_executions SET status=$1 WHERE id='00000000-0000-0000-0000-000000000008'`, state.pipelineStatus)
			exec(`UPDATE stage_executions SET status=$1 WHERE id='00000000-0000-0000-0000-000000000009'`, state.stageStatus)
			exec(`UPDATE interviews SET status='pending_confirmation' WHERE id='00000000-0000-0000-0000-000000000010'`)
			calls := 0
			_, err := repo.ConfirmWithGoogle(ctx, "00000000-0000-0000-0000-000000000010", "00000000-0000-0000-0000-000000000001", common[0],
				func(database.GoogleConnection, []string, string, time.Time, time.Time) (string, string, error) {
					calls++
					return "unexpected-event", "https://meet.google.com/unexpected", nil
				})
			if !errors.Is(err, database.ErrInterviewConflict) || calls != 0 {
				t.Fatalf("stale confirmation should conflict before Google API call: calls=%d err=%v", calls, err)
			}
		})

		t.Run("stale reschedule: "+state.name, func(t *testing.T) {
			exec(`UPDATE pipeline_executions SET status=$1 WHERE id='00000000-0000-0000-0000-000000000008'`, state.pipelineStatus)
			exec(`UPDATE stage_executions SET status=$1 WHERE id='00000000-0000-0000-0000-000000000009'`, state.stageStatus)
			exec(`UPDATE interviews SET status='confirmed' WHERE id='00000000-0000-0000-0000-000000000010'`)
			calls := 0
			_, err := repo.RescheduleWithGoogle(ctx, "00000000-0000-0000-0000-000000000010", "00000000-0000-0000-0000-000000000001", common[0],
				func(database.GoogleConnection, string, time.Time, time.Time) error {
					calls++
					return nil
				})
			if !errors.Is(err, database.ErrInterviewConflict) || calls != 0 {
				t.Fatalf("stale reschedule should conflict before Google API call: calls=%d err=%v", calls, err)
			}
		})
	}
}

func jsonSlots(t *testing.T, start, end time.Time) []byte {
	t.Helper()
	encoded, err := json.Marshal([]database.InterviewSlot{{StartAt: start, EndAt: end}})
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
