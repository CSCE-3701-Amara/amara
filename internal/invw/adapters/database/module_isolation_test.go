package database

import (
	"errors"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestModuleLibraryCompanyIsolationPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES
 (md5('owner')::uuid,'owner@example.test','','','Owner'),
 (md5('other')::uuid,'other@example.test','','','Other');
 INSERT INTO modules(id,company_id,name,type,published,authoring_definition) VALUES
 (md5('private')::uuid,md5('owner')::uuid,'Private','coding',true,
 '{"name":"Private","type":"coding","questions":[{"prompt":"Secret prompt","format":"code","difficulty":"easy"}]}');`)
	if err != nil {
		t.Fatal(err)
	}
	var owner, other, id string
	if err := pool.QueryRow(ctx, `SELECT md5('owner')::uuid::text, md5('other')::uuid::text, md5('private')::uuid::text`).Scan(&owner, &other, &id); err != nil {
		t.Fatal(err)
	}
	repo := NewModuleRepository(pool)
	for _, c := range []struct {
		company string
		want    int
	}{{owner, 1}, {other, 0}} {
		modules, err := repo.List(ctx, c.company, true)
		if err != nil {
			t.Fatal(err)
		}
		privateCount := 0
		for _, module := range modules {
			if !module.Shared {
				privateCount++
			}
		}
		if privateCount != c.want {
			t.Fatalf("list: %v %v", modules, err)
		}
		problems, err := repo.Problems(ctx, c.company)
		if err != nil || len(problems) != 24+c.want {
			t.Fatalf("problems: %v %v", problems, err)
		}
	}
	if _, err := repo.Copy(ctx, other, id); !errors.Is(err, domain.ErrModuleNotFound) {
		t.Fatalf("cross-company copy: %v", err)
	}
}
