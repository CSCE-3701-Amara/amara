package database

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/integration/email"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

type notificationMailerFunc func(context.Context, string, string, email.NotificationEmail, string) error

func (f notificationMailerFunc) SendBrandedNotification(ctx context.Context, recipient, subject string, content email.NotificationEmail, appURL string) error {
	return f(ctx, recipient, subject, content, appURL)
}

func TestDeliverNextRetriesBoundedlyAndRedactsProviderError(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Postgres(t)
	repo := New(pool)
	const recipient = "private-recipient@example.test"
	var id string
	err := pool.QueryRow(ctx, `INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,
		email_to,email_subject,email_status,email_next_attempt_at)
		VALUES('candidate',gen_random_uuid(),'test:retry','test.event','Test notification','Test body',
			$1,'Test subject','pending',statement_timestamp()) RETURNING id::text`, recipient).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	attempts := 0
	sender := notificationMailerFunc(func(_ context.Context, to, subject string, content email.NotificationEmail, appURL string) error {
		attempts++
		if to != recipient || subject != "Test subject" || content.Heading != "Test notification" || appURL != "https://app.example.test" {
			t.Errorf("sender received recipient=%q subject=%q content=%+v appURL=%q", to, subject, content, appURL)
		}
		return errors.New("relay rejected " + recipient)
	})

	for attempt, backoff := range []int{60, 300} {
		worked, err := repo.DeliverNext(ctx, sender, "https://app.example.test")
		if !worked || err == nil {
			t.Fatalf("attempt %d worked=%v err=%v", attempt+1, worked, err)
		}
		if strings.Contains(err.Error(), recipient) {
			t.Fatalf("provider error leaked recipient: %v", err)
		}
		var status, lastError string
		var count int
		var claimed any
		var retrySeconds int
		if err := pool.QueryRow(ctx, `SELECT email_status,email_attempts,email_claimed_at,
			(extract(epoch FROM email_next_attempt_at-statement_timestamp()))::int,email_last_error
			FROM notifications WHERE id=$1::uuid`, id).Scan(&status, &count, &claimed, &retrySeconds, &lastError); err != nil {
			t.Fatal(err)
		}
		if status != "pending" || count != attempt+1 || claimed != nil || retrySeconds < backoff-2 || retrySeconds > backoff+2 || lastError != "notification email delivery failed" {
			t.Fatalf("retry state after attempt %d: status=%s attempts=%d claimed=%v retrySeconds=%d lastError=%q", attempt+1, status, count, claimed, retrySeconds, lastError)
		}
		if strings.Contains(lastError, recipient) {
			t.Fatalf("persisted provider error leaked recipient: %q", lastError)
		}
		if _, err := pool.Exec(ctx, `UPDATE notifications SET email_next_attempt_at=statement_timestamp() WHERE id=$1::uuid`, id); err != nil {
			t.Fatal(err)
		}
	}

	worked, err := repo.DeliverNext(ctx, sender, "https://app.example.test")
	if !worked || err == nil || strings.Contains(err.Error(), recipient) {
		t.Fatalf("third attempt worked=%v err=%v", worked, err)
	}
	var status, lastError string
	var count int
	if err := pool.QueryRow(ctx, `SELECT email_status,email_attempts,email_last_error FROM notifications WHERE id=$1::uuid`, id).
		Scan(&status, &count, &lastError); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || count != 3 || strings.Contains(lastError, recipient) {
		t.Fatalf("final retry state: status=%s attempts=%d lastError=%q", status, count, lastError)
	}
	worked, err = repo.DeliverNext(ctx, sender, "https://app.example.test")
	if worked || err != nil || attempts != 3 {
		t.Fatalf("failed notification was retried again: worked=%v err=%v sender calls=%d", worked, err, attempts)
	}
}

func TestDeliverNextMarksSuccessfulEmailSent(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Postgres(t)
	repo := New(pool)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,
		email_to,email_subject,email_status,email_next_attempt_at)
		VALUES('candidate',gen_random_uuid(),'test:success','assessment.ready','Assessment ready','Review the result',
			'candidate@example.test','Assessment update','pending',statement_timestamp()) RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	called := false
	sender := notificationMailerFunc(func(_ context.Context, recipient, subject string, content email.NotificationEmail, appURL string) error {
		called = true
		if recipient != "candidate@example.test" || subject != "Assessment update" || content.Heading != "Assessment ready" || content.Intro != "Review the result" {
			t.Errorf("unexpected rendered notification: recipient=%q subject=%q content=%+v", recipient, subject, content)
		}
		return nil
	})
	worked, err := repo.DeliverNext(ctx, sender, "https://app.example.test")
	if err != nil || !worked || !called {
		t.Fatalf("DeliverNext() = worked %v, called %v, err %v", worked, called, err)
	}
	var status string
	var attempts int
	var sentAt any
	if err := pool.QueryRow(ctx, `SELECT email_status,email_attempts,email_sent_at FROM notifications WHERE id=$1::uuid`, id).
		Scan(&status, &attempts, &sentAt); err != nil {
		t.Fatal(err)
	}
	if status != "sent" || attempts != 1 || sentAt == nil {
		t.Fatalf("sent state: status=%s attempts=%d sentAt=%v", status, attempts, sentAt)
	}
}
