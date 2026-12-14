package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"modelshelf/api/internal/db/testdb"
)

func markMissing(t *testing.T, s *Store, id int64, since time.Time) {
	t.Helper()
	exec(t, s, `update models set status = 'missing', missing_since = $2 where id = $1`, id, since)
}

// migratePair seeds a missing model with tags a,b, a 2025-11-20 print and
// display name "Old", and a present target with tag b and a 2025-12-01 print.
func migratePair(t *testing.T, s *Store) (missing, target int64) {
	t.Helper()
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	missing = addModel(t, s, lib, "old_name")
	target = addModel(t, s, lib, "new_name")
	setTags(t, s, missing, "a", "b")
	setTags(t, s, target, "b")
	if err := s.MarkPrinted(ctx, missing, testdb.LocalUserID, time.Date(2025, 11, 20, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkPrinted(ctx, target, testdb.LocalUserID, time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDisplayName(ctx, missing, ptr("Old")); err != nil {
		t.Fatal(err)
	}
	markMissing(t, s, missing, time.Now())
	return missing, target
}

func TestMigrateCopiesData(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	missing, target := migratePair(t, s)
	exec(t, s, `insert into rename_suggestions (missing_model_id, candidate_model_id, score) values ($1,$2,1)`, missing, target)

	if err := s.Migrate(ctx, missing, target); err != nil {
		t.Fatal(err)
	}
	d, err := s.GetModel(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Tags, []string{"a", "b"}) {
		t.Errorf("tags = %v", d.Tags)
	}
	if len(d.PrintedBy) != 1 || !d.PrintedBy[0].PrintedAt.Equal(time.Date(2025, 11, 20, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("printed_by = %+v", d.PrintedBy)
	}
	if d.Name != "Old" || d.DisplayName == nil || *d.DisplayName != "Old" {
		t.Errorf("name = %q", d.Name)
	}
	if _, err := s.GetModel(ctx, missing); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing row still there: %v", err)
	}
	if n := count(t, s, `select count(*) from rename_suggestions`); n != 0 {
		t.Errorf("suggestions left: %d", n)
	}
}

func TestMigrateCopiesPrintWhenTargetHasNone(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	missing, target := migratePair(t, s)
	if err := s.UnmarkPrinted(ctx, target, testdb.LocalUserID); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, missing, target); err != nil {
		t.Fatal(err)
	}
	d, _ := s.GetModel(ctx, target)
	if len(d.PrintedBy) != 1 || d.PrintedBy[0].PrintedAt.Year() != 2025 || d.PrintedBy[0].PrintedAt.Month() != 11 {
		t.Errorf("printed_by = %+v", d.PrintedBy)
	}
}

func TestMigrateKeepsEarlierTargetPrint(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	missing, target := migratePair(t, s)
	early := time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC)
	if err := s.MarkPrinted(ctx, target, testdb.LocalUserID, early); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, missing, target); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.GetModel(ctx, target); len(d.PrintedBy) != 1 || !d.PrintedBy[0].PrintedAt.Equal(early) {
		t.Errorf("printed_by = %+v, want %v", d.PrintedBy, early)
	}
}

func TestMigrateKeepsTargetName(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	missing, target := migratePair(t, s)
	if err := s.SetDisplayName(ctx, target, ptr("Mine")); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, missing, target); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.GetModel(ctx, target); d.Name != "Mine" {
		t.Errorf("name = %q, want Mine", d.Name)
	}
}

func TestMigrateRejectsNonMissing(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	missing, target := migratePair(t, s)
	exec(t, s, `update models set status = 'present', missing_since = null where id = $1`, missing)
	if err := s.Migrate(ctx, missing, target); !errors.Is(err, ErrNotMissing) {
		t.Errorf("present source: err = %v, want ErrNotMissing", err)
	}
	markMissing(t, s, missing, time.Now())
	markMissing(t, s, target, time.Now())
	if err := s.Migrate(ctx, missing, target); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing target: err = %v, want ErrNotFound", err)
	}
	if err := s.Migrate(ctx, 9999, target); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown source: err = %v, want ErrNotFound", err)
	}
	// Nothing was copied by the failed attempts.
	if d, _ := s.GetModel(ctx, target); !reflect.DeepEqual(d.Tags, []string{"b"}) {
		t.Errorf("target tags changed: %v", d.Tags)
	}
}

func TestDeleteMissingOnlyMissing(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	present := addModel(t, s, lib, "here")
	gone := addModel(t, s, lib, "gone")
	markMissing(t, s, gone, time.Now())

	if err := s.DeleteMissing(ctx, present); !errors.Is(err, ErrNotMissing) {
		t.Errorf("present: err = %v, want ErrNotMissing", err)
	}
	if _, err := s.GetModel(ctx, present); err != nil {
		t.Errorf("present model deleted: %v", err)
	}
	if err := s.DeleteMissing(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetModel(ctx, gone); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing model still there: %v", err)
	}
	if err := s.DeleteMissing(ctx, gone); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

func TestListMissingWithSuggestion(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	older := addModel(t, s, lib, "older")
	newer := addModel(t, s, lib, "newer")
	cand := addModel(t, s, lib, "renamed")
	addFile(t, s, newer, "a.stl", "model", 10)
	addFile(t, s, newer, "b.stl", "model", 20)
	addFile(t, s, newer, "c.stl", "model", 30)
	addFile(t, s, newer, "pic.jpg", "image", 1)
	addFile(t, s, cand, "x/a.stl", "model", 10)
	addFile(t, s, cand, "b.stl", "model", 20)
	addFile(t, s, cand, "c.stl", "model", 31)
	t0 := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	markMissing(t, s, older, t0)
	markMissing(t, s, newer, t0.Add(time.Hour))
	exec(t, s, `insert into rename_suggestions (missing_model_id, candidate_model_id, score) values ($1,$2,0.5)`, newer, cand)
	removedLib := addLib(t, s, "/libraries/b")
	markMissing(t, s, addModel(t, s, removedLib, "hidden"), t0)
	if err := s.RemoveLibrary(ctx, removedLib); err != nil {
		t.Fatal(err)
	}

	items, err := s.ListMissing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Model.ID != newer || items[1].Model.ID != older {
		t.Fatalf("items = %+v", items)
	}
	if !items[0].MissingSince.Equal(t0.Add(time.Hour)) || items[0].Model.Status != "missing" {
		t.Errorf("item0 = %+v", items[0])
	}
	sg := items[0].Suggestion
	if sg == nil || sg.Model.ID != cand || sg.Score != 0.5 || sg.Matched != 2 || sg.Total != 4 {
		t.Errorf("suggestion = %+v", sg)
	}
	if items[1].Suggestion != nil {
		t.Errorf("older has suggestion %+v", items[1].Suggestion)
	}

	if err := s.DismissSuggestion(ctx, newer, cand); err != nil {
		t.Fatal(err)
	}
	items, _ = s.ListMissing(ctx)
	if items[0].Suggestion != nil {
		t.Errorf("dismissed suggestion shown: %+v", items[0].Suggestion)
	}
	if err := s.DismissSuggestion(ctx, older, cand); !errors.Is(err, ErrNotFound) {
		t.Errorf("dismiss unknown pair = %v, want ErrNotFound", err)
	}
}

func TestListMissingToleratesNullMissingSince(t *testing.T) {
	s := newStore(t)
	lib := addLib(t, s, "/libraries/a")
	id := addModel(t, s, lib, "odd")
	exec(t, s, `update models set status = 'missing', missing_since = null where id = $1`, id)
	items, err := s.ListMissing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Model.ID != id || items[0].MissingSince.IsZero() {
		t.Fatalf("items %+v", items)
	}
}
