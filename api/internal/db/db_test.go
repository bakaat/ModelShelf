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
	"github.com/jackc/pgx/v5/pgxpool"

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

func fileKinds(t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `select rel_path, kind from files`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var rel, kind string
		if err := rows.Scan(&rel, &kind); err != nil {
			t.Fatal(err)
		}
		out[rel] = kind
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMigration0002VideoKind(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	if err := db.MigrateDownTo(ctx, pool, 1); err != nil {
		t.Fatal(err)
	}
	var modelID int64
	err := pool.QueryRow(ctx, `with r as (insert into library_roots (path) values ('/lib') returning id)
		insert into models (root_id, rel_path, dir_name) select id, 'M', 'M' from r returning id`).Scan(&modelID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into files (model_id, rel_path, kind, size, mtime) values
		($1, 'clip.MP4', 'other', 1, now()), ($1, 'a.stl', 'model', 1, now()), ($1, 'notes.txt', 'other', 1, now())`, modelID); err != nil {
		t.Fatal(err)
	}

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	got := fileKinds(t, pool)
	if got["clip.MP4"] != "video" || got["a.stl"] != "model" || got["notes.txt"] != "other" {
		t.Fatalf("after up: %v", got)
	}
	if _, err := pool.Exec(ctx, `insert into files (model_id, rel_path, kind, size, mtime) values ($1, 'b.webm', 'video', 1, now())`, modelID); err != nil {
		t.Fatalf("insert video after up: %v", err)
	}

	if err := db.MigrateDownTo(ctx, pool, 1); err != nil {
		t.Fatal(err)
	}
	got = fileKinds(t, pool)
	if got["clip.MP4"] != "other" || got["b.webm"] != "other" || got["a.stl"] != "model" {
		t.Fatalf("after down: %v", got)
	}
}

func TestMigration0003CoverPinned(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	hasColumn := func() bool {
		var ok bool
		if err := pool.QueryRow(ctx, `select exists (select 1 from information_schema.columns
			where table_schema = current_schema() and table_name = 'models' and column_name = 'cover_pinned')`).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !hasColumn() {
		t.Fatal("cover_pinned missing after up")
	}
	if err := db.MigrateDownTo(ctx, pool, 2); err != nil {
		t.Fatal(err)
	}
	if hasColumn() {
		t.Fatal("cover_pinned still there after down")
	}
}

func TestMigration0004Avif(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	if err := db.MigrateDownTo(ctx, pool, 3); err != nil {
		t.Fatal(err)
	}
	var onlyAvif, mixed int64
	if err := pool.QueryRow(ctx, `with r as (insert into library_roots (path) values ('/lib') returning id)
		insert into models (root_id, rel_path, dir_name) select id, 'A', 'A' from r returning id`).Scan(&onlyAvif); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into models (root_id, rel_path, dir_name)
		select root_id, 'B', 'B' from models where id = $1 returning id`, onlyAvif).Scan(&mixed); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into files (model_id, rel_path, kind, size, mtime) values
		($1, 'z.avif', 'other', 1, now()), ($1, 'Main.AVIF', 'other', 1, now()), ($1, 'a.stl', 'model', 1, now()),
		($2, 'p.png', 'image', 1, now()), ($2, 'q.avif', 'other', 1, now())`, onlyAvif, mixed); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update models set cover_file_id = (select id from files where rel_path = 'p.png') where id = $1`, mixed); err != nil {
		t.Fatal(err)
	}

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	got := fileKinds(t, pool)
	if got["z.avif"] != "image" || got["Main.AVIF"] != "image" || got["q.avif"] != "image" || got["a.stl"] != "model" {
		t.Fatalf("after up: %v", got)
	}
	cover := func(model int64) string {
		var rel *string
		if err := pool.QueryRow(ctx, `select f.rel_path from models m left join files f on f.id = m.cover_file_id where m.id = $1`, model).Scan(&rel); err != nil {
			t.Fatal(err)
		}
		if rel == nil {
			return ""
		}
		return *rel
	}
	// A model whose only images were AVIF gets the automatic cover ("main" wins); an existing cover stays.
	if c := cover(onlyAvif); c != "Main.AVIF" {
		t.Fatalf("only-avif cover = %q", c)
	}
	if c := cover(mixed); c != "p.png" {
		t.Fatalf("mixed cover = %q", c)
	}

	if err := db.MigrateDownTo(ctx, pool, 3); err != nil {
		t.Fatal(err)
	}
	got = fileKinds(t, pool)
	if got["z.avif"] != "other" || got["q.avif"] != "other" || got["p.png"] != "image" {
		t.Fatalf("after down: %v", got)
	}
	if c := cover(onlyAvif); c != "" {
		t.Fatalf("after down only-avif cover = %q", c)
	}
}
