package store

import (
	"context"
	"errors"
	"testing"

	"modelshelf/api/internal/db/testdb"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	return &Store{Pool: testdb.New(t)}
}

// seedModel inserts a present model with one tag link and one print.
func seedModel(t *testing.T, s *Store, rootID int64, rel string) int64 {
	t.Helper()
	ctx := context.Background()
	var modelID, tagID int64
	if err := s.Pool.QueryRow(ctx,
		`insert into models (root_id, rel_path, dir_name) values ($1,$2,$2) returning id`,
		rootID, rel).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(ctx,
		`insert into tags (name) values ('dragon') on conflict (name, coalesce(owner_id, 0)) do update set name = excluded.name returning id`).Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `insert into model_tags (model_id, tag_id) values ($1,$2)`, modelID, tagID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `insert into prints (model_id, user_id) values ($1,$2)`, modelID, testdb.LocalUserID); err != nil {
		t.Fatal(err)
	}
	return modelID
}

func count(t *testing.T, s *Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.Pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAddLibraryOverlap(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if _, err := s.AddLibrary(ctx, "/libraries/prints", "Prints"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/libraries/prints/minis", "/libraries", "/libraries/prints/"} {
		if _, err := s.AddLibrary(ctx, p, ""); !errors.Is(err, ErrOverlap) {
			t.Errorf("%s: err = %v, want ErrOverlap", p, err)
		}
	}
	if _, err := s.AddLibrary(ctx, "/libraries/prints2", ""); err != nil {
		t.Errorf("prints2: %v", err)
	}
}

func TestOverlapIncludesRemoved(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib, err := s.AddLibrary(ctx, "/libraries/prints", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddLibrary(ctx, "/libraries/prints/minis", ""); !errors.Is(err, ErrOverlap) {
		t.Errorf("child of removed: err = %v, want ErrOverlap", err)
	}
	again, err := s.AddLibrary(ctx, "/libraries/prints", "")
	if err != nil {
		t.Fatalf("same path re-add: %v", err)
	}
	if again.ID != lib.ID {
		t.Errorf("id %d, want %d", again.ID, lib.ID)
	}
}

func TestRemoveKeepsData(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib, _ := s.AddLibrary(ctx, "/libraries/prints", "")
	seedModel(t, s, lib.ID, "dragon")
	if err := s.RemoveLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `select count(*) from models where root_id=$1`, lib.ID); n != 1 {
		t.Errorf("models = %d", n)
	}
	if n := count(t, s, `select count(*) from model_tags`); n != 1 {
		t.Errorf("model_tags = %d", n)
	}
	if n := count(t, s, `select count(*) from prints`); n != 1 {
		t.Errorf("prints = %d", n)
	}
	all, err := s.ListLibraries(ctx)
	if err != nil || len(all) != 1 || all[0].State != "removed" || all[0].RemovedAt == nil {
		t.Errorf("list = %+v, %v", all, err)
	}
	act, err := s.ActiveLibraries(ctx)
	if err != nil || len(act) != 0 {
		t.Errorf("active = %+v, %v", act, err)
	}
}

func TestReAddRestores(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib, _ := s.AddLibrary(ctx, "/libraries/prints", "Old")
	seedModel(t, s, lib.ID, "dragon")
	_ = s.RemoveLibrary(ctx, lib.ID)
	again, err := s.AddLibrary(ctx, "/libraries/prints", "New")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != lib.ID || again.State != "active" || again.RemovedAt != nil {
		t.Errorf("got %+v", again)
	}
	if again.Label != "New" || again.ModelCount != 1 {
		t.Errorf("label/count: %+v", again)
	}
	// Re-adding an active library is an overlap with itself.
	if _, err := s.AddLibrary(ctx, "/libraries/prints", ""); !errors.Is(err, ErrOverlap) {
		t.Errorf("active duplicate: %v", err)
	}
}

func TestRenameLibrary(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib, _ := s.AddLibrary(ctx, "/libraries/a", "A")
	if err := s.RenameLibrary(ctx, lib.ID, "B"); err != nil {
		t.Fatal(err)
	}
	l, _ := s.ListLibraries(ctx)
	if l[0].Label != "B" {
		t.Errorf("label %q", l[0].Label)
	}
	if err := s.RenameLibrary(ctx, 999, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("rename unknown: %v", err)
	}
	if err := s.RemoveLibrary(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove unknown: %v", err)
	}
	if _, err := s.DeleteLibraryCounts(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("counts unknown: %v", err)
	}
	if _, err := s.DeleteLibraryData(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete unknown: %v", err)
	}
}

func TestDeleteData(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib, _ := s.AddLibrary(ctx, "/libraries/prints", "")
	seedModel(t, s, lib.ID, "dragon")
	want := DeleteCounts{Models: 1, TagLinks: 1, Prints: 1}
	got, err := s.DeleteLibraryCounts(ctx, lib.ID)
	if err != nil || got != want {
		t.Fatalf("counts = %+v, %v", got, err)
	}
	got, err = s.DeleteLibraryData(ctx, lib.ID)
	if err != nil || got != want {
		t.Fatalf("delete = %+v, %v", got, err)
	}
	for _, tbl := range []string{"models", "model_tags", "prints", "library_roots"} {
		if n := count(t, s, `select count(*) from `+tbl); n != 0 {
			t.Errorf("%s = %d", tbl, n)
		}
	}
	if n := count(t, s, `select count(*) from tags`); n != 1 {
		t.Errorf("tags = %d, want 1", n)
	}
}

func TestLibraryLastScanAndCount(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib, _ := s.AddLibrary(ctx, "/libraries/prints", "")
	if lib.LastScanAt != nil || lib.LastStatus != "never" {
		t.Errorf("fresh: %+v", lib)
	}
	seedModel(t, s, lib.ID, "a")
	m := seedModel(t, s, lib.ID, "b")
	if _, err := s.Pool.Exec(ctx, `update models set status='missing' where id=$1`, m); err != nil {
		t.Fatal(err)
	}
	var scanID int64
	if err := s.Pool.QueryRow(ctx, `insert into scans (finished_at, status) values (now(),'ok') returning id`).Scan(&scanID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `update library_roots set last_scan_id=$1, last_status='ok' where id=$2`, scanID, lib.ID); err != nil {
		t.Fatal(err)
	}
	l, _ := s.ListLibraries(ctx)
	if l[0].ModelCount != 1 || l[0].LastScanAt == nil || l[0].LastStatus != "ok" {
		t.Errorf("got %+v", l[0])
	}
}

func TestLibraryTotalSize(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	full := addLib(t, s, "/libraries/a")
	addLib(t, s, "/libraries/b") // empty
	x, y := addModel(t, s, full, "x"), addModel(t, s, full, "y")
	gone := addModel(t, s, full, "gone")
	// Above int32, so a narrowed type shows.
	exec(t, s, `update models set total_size = 3000000000 where id = any($1)`, []int64{x, y})
	exec(t, s, `update models set total_size = 7, status = 'missing' where id = $1`, gone)

	l, err := s.ListLibraries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if l[0].TotalSize != 6000000000 || l[1].TotalSize != 0 {
		t.Errorf("sizes = %d, %d", l[0].TotalSize, l[1].TotalSize)
	}
}
