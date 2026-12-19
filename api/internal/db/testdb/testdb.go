// Package testdb gives each test its own freshly migrated Postgres schema.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"modelshelf/api/internal/db"
)

// LocalUserID is the pre-owner row: the "Local" user seeded by the first
// migration, which the setup wizard later claims as the owner.
const LocalUserID int64 = 1

// EnsureCitext creates the citext extension in public before any test schema
// is migrated. Every test that migrates its own schema must call it first:
// otherwise migration 0001 creates citext inside that schema, racing other
// test packages, and the schema's drop cascade removes it for everyone.
// The advisory lock serialises packages running in parallel; it is
// session-level, so it runs on one dedicated connection.
func EnsureCitext(t *testing.T, url string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `select pg_advisory_lock(7301)`); err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(ctx, `create extension if not exists citext schema public`)
	_, _ = conn.Exec(ctx, `select pg_advisory_unlock(7301)`)
	if err != nil {
		t.Fatalf("create citext: %v", err)
	}
}

// New returns a pool bound to a fresh, migrated schema that is dropped on cleanup.
// It skips the test when TEST_DATABASE_URL is unset.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()

	EnsureCitext(t, url)

	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	defer admin.Close(ctx)

	var b [6]byte
	_, _ = rand.Read(b[:])
	schema := "t_" + hex.EncodeToString(b[:])
	if _, err := admin.Exec(ctx, `create schema `+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, `set search_path to `+schema+`, public`)
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := openPool(cctx, cfg)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		c, err := pgx.Connect(context.Background(), url)
		if err != nil {
			return
		}
		defer c.Close(context.Background())
		_, _ = c.Exec(context.Background(), `drop schema `+schema+` cascade`)
	})
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

func openPool(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
