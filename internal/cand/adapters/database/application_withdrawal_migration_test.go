package database

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestWithdrawalRecoversFromRecordedButRevertedMigration(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO candidates(id,name,email,password_hash,salt,created_at) VALUES(md5('withdrawal-repair-candidate')::uuid,'Candidate','withdrawal-repair@example.test','','',now());
 INSERT INTO companies(id,legal_name,email,password_hash,salt) VALUES(md5('withdrawal-repair-company')::uuid,'Company','withdrawal-repair-company@example.test','','');
 INSERT INTO job_postings(id,company_id,title) VALUES(md5('withdrawal-repair-posting')::uuid,md5('withdrawal-repair-company')::uuid,'Role');
 INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES(md5('withdrawal-repair-application')::uuid,md5('withdrawal-repair-posting')::uuid,md5('withdrawal-repair-candidate')::uuid,'admitted',false);
 ALTER TABLE applications DROP COLUMN withdrawal_reason;
 `)
	if err != nil {
		t.Fatal(err)
	}
	var candidate, application string
	if err := pool.QueryRow(ctx, `SELECT md5('withdrawal-repair-candidate')::uuid::text,md5('withdrawal-repair-application')::uuid::text`).Scan(&candidate, &application); err != nil {
		t.Fatal(err)
	}
	repo := NewApplicationTrackingRepository(pool)
	if _, err := repo.Withdraw(ctx, candidate, application, "Accepted another role"); err == nil {
		t.Fatal("expected the reverted schema to reproduce withdrawal failure")
	}
	_, file, _, _ := runtime.Caller(0)
	sql, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../../supabase/migrations/20261202000008_repair_application_withdrawal_reason.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("reapplying repair: %v", err)
		}
	}
	withdrawn, err := repo.Withdraw(ctx, candidate, application, "Accepted another role")
	if err != nil || withdrawn.Status != "withdrawn" || !withdrawn.Closed || withdrawn.WithdrawnAt == nil {
		t.Fatalf("withdrawal after repair: %+v err=%v", withdrawn, err)
	}
	var reason string
	if err := pool.QueryRow(ctx, `SELECT withdrawal_reason FROM applications WHERE id=$1`, application).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason != "Accepted another role" {
		t.Fatalf("withdrawal reason=%q", reason)
	}
	if _, err := pool.Exec(ctx, `UPDATE applications SET withdrawal_reason=' ' WHERE id=$1`, application); err == nil {
		t.Fatal("repair did not restore nonempty-reason constraint")
	}
}
