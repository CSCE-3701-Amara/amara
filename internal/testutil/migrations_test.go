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
