package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func TestMigrationVersionsAreUniqueAndOrdered(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	migrationRoot := filepath.Join(filepath.Dir(file), "../../supabase/migrations")
	entries, err := os.ReadDir(migrationRoot)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			paths = append(paths, entry.Name())
		}
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		t.Fatal("no migrations found")
	}

	previous := ""
	for _, path := range paths {
		version := strings.SplitN(path, "_", 2)[0]
		if len(version) != 14 {
			t.Errorf("%s: migration version must be a 14-digit timestamp", path)
			continue
		}
		for _, digit := range version {
			if digit < '0' || digit > '9' {
				t.Errorf("%s: migration version %q is not numeric", path, version)
				break
			}
		}
		if previous != "" && version <= previous {
			t.Errorf("%s: migration version %s must be greater than previous version %s", path, version, previous)
		}
		previous = version
	}
}

func TestAIRepairMigrationIsIdempotentInActiveSchema(t *testing.T) {
	pool := Postgres(t)
	_, file, _, _ := runtime.Caller(0)
	sql, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../supabase/migrations/20261201000032_repair_assessment_ai_assistance.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := pool.Exec(t.Context(), string(sql)); err != nil {
			t.Fatalf("reapplying AI repair in the isolated schema: %v", err)
		}
	}
	var constraints int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_constraint
		WHERE conrelid='assessment_attempts'::regclass AND conname='assessment_attempts_ai_consent_pair_check'`).Scan(&constraints); err != nil {
		t.Fatal(err)
	}
	if constraints != 1 {
		t.Fatalf("consent constraints=%d, want one", constraints)
	}
}

func TestMergedMigrationHistoryCanRecoverSkippedPlatformObjects(t *testing.T) {
	pool := Postgres(t)
	// Model a development database where AI versions 21-23 were applied first,
	// so the platform migrations with the same versions were skipped.
	if _, err := pool.Exec(t.Context(), `DROP TABLE auth_entity_reports;
		ALTER TABLE assessment_attempts DROP COLUMN code_partial_evidence;
		ALTER TABLE auth_company_registration_requests DROP COLUMN verification_source,
			DROP COLUMN verification_reference,DROP COLUMN requester_identity_verified,DROP COLUMN requester_identity_method;
		ALTER TABLE auth_company_registration_review_events DROP COLUMN verification_source,
			DROP COLUMN verification_reference,DROP COLUMN requester_identity_verified,DROP COLUMN requester_identity_method;`); err != nil {
		t.Fatal(err)
	}
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "../../supabase/migrations")
	for range 2 {
		for _, name := range []string{
			"20261201000031_assessment_ai_assistance.sql",
			"20261201000032_repair_assessment_ai_assistance.sql",
			"20261201000033_assessment_email_notifications.sql",
			"20261202000000_reconcile_merged_migrations.sql",
		} {
			sql, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(t.Context(), string(sql)); err != nil {
				t.Fatalf("reapply %s: %v", name, err)
			}
		}
	}
	if _, err := pool.Exec(t.Context(), `SELECT code_partial_evidence,ai_assistance_consent_at FROM assessment_attempts;
		SELECT verification_source,verification_reference,requester_identity_verified,requester_identity_method FROM auth_company_registration_requests;
		SELECT verification_source,verification_reference,requester_identity_verified,requester_identity_method FROM auth_company_registration_review_events;
		SELECT * FROM auth_entity_reports;`); err != nil {
		t.Fatalf("reconciled schema is incomplete: %v", err)
	}
}
