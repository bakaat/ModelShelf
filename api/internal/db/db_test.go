package db_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"modelshelf/api/internal/db"
	"modelshelf/api/internal/db/testdb"
)

func TestMigrateCreatesSchema(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	tables := []string{"library_roots", "folders", "models", "files", "users", "prints",
		"tags", "model_tags", "settings", "scans", "rename_suggestions"}
	for _, tbl := range tables {
		var exists bool
		err := pool.QueryRow(ctx,
			`select exists (select 1 from information_schema.tables
			 where table_schema = current_schema() and table_name = $1)`, tbl).Scan(&exists)
		if err != nil {
			t.Fatalf("query %s: %v", tbl, err)
		}
		if !exists {
			t.Errorf("table %s missing", tbl)
		}
	}

	var name string
	var admin bool
	if err := pool.QueryRow(ctx, `select username, is_admin from users where id = $1`, testdb.LocalUserID).Scan(&name, &admin); err != nil {
		t.Fatal(err)
	}
	if name != "Local" || !admin {
		t.Fatalf("got (%q, %v), want (Local, true)", name, admin)
	}
}

func TestMigrateIdempotent(t *testing.T) {
	pool := testdb.New(t)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
}

func TestTagsUniqueGlobal(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `insert into tags (name, owner_id) values ('Gift', NULL)`); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `insert into tags (name, owner_id) values ('gift', NULL)`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("want unique violation 23505, got %v", err)
	}
}

type countHandler struct{ n *atomic.Int32 }

func (h countHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h countHandler) Handle(context.Context, slog.Record) error {
	h.n.Add(1)
	return nil
}
func (h countHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h countHandler) WithGroup(string) slog.Handler      { return h }

func TestOpenRetriesUntilContextDone(t *testing.T) {
	var n atomic.Int32
	log := slog.New(countHandler{&n})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	pool, err := db.Open(ctx, "postgres://u:p@127.0.0.1:1/x?sslmode=disable",
		db.RetryPolicy{Initial: 20 * time.Millisecond, Max: 50 * time.Millisecond}, log)
	if pool != nil {
		t.Fatal("expected nil pool")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline exceeded, got %v", err)
	}
	if n.Load() < 2 {
		t.Fatalf("want >=2 attempts logged, got %d", n.Load())
	}
}

func TestOpenParseErrorRedactsPassword(t *testing.T) {
	const secret = "CanaryDBPass42"
	var n atomic.Int32
	log := slog.New(countHandler{&n})
	_, err := db.Open(context.Background(), "postgres://u:"+secret+"@host:notaport/db",
		db.RetryPolicy{Initial: 10 * time.Millisecond, Max: 10 * time.Millisecond}, log)
	if err == nil {
		t.Fatal("expected parse error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("db.Open error leaked password: %v", err)
	}
}
