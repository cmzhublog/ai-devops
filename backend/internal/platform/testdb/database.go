// Package testdb creates isolated schemas for integration tests. It never
// truncates application tables or shares its schema with another test.
package testdb

import (
	"context"
	"database/sql"
	"os"
	"testing"

	migrations "github.com/cmzhublog/ai-devops/backend/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	schema := "test_" + uuid.New().String()[0:8]
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal("cannot create isolated test schema")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test connection")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	registered := stdlib.RegisterConnConfig(cfg.ConnConfig)
	db, err := sql.Open("pgx", registered)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	stdlib.UnregisterConnConfig(registered)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("cannot clean isolated test schema")
		}
		admin.Close()
	})
	return pool
}
