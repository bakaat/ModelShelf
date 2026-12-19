package store

import (
	"context"
	"fmt"
	"path"
	"reflect"
	"testing"
	"time"

	"modelshelf/api/internal/db/testdb"
)

// addLib registers a library and fails the test on error.
func addLib(t *testing.T, s *Store, p string) int64 {
	t.Helper()
	lib, err := s.AddLibrary(context.Background(), p, "")
	if err != nil {
		t.Fatal(err)
	}
	return lib.ID
}

// addModel inserts a present model at rel (and its ancestor folders) the way
// the scanner stores it, and returns its ID.
func addModel(t *testing.T, s *Store, rootID int64, rel string) int64 {
	t.Helper()
	ctx := context.Background()
	var folderID *int64
	var parent *int64
	dir := path.Dir(rel)
	if dir != "." {
		acc := ""
		for _, seg := range splitPath(dir) {
			acc = path.Join(acc, seg)
			var id int64
			if err := s.Pool.QueryRow(ctx, `insert into folders (root_id, path, parent_id) values ($1,$2,$3)
				on conflict (root_id, path) do update set path = excluded.path returning id`,
				rootID, acc, parent).Scan(&id); err != nil {
				t.Fatal(err)
			}
			parent = &id
		}
		folderID = parent
	}
	var id int64
	if err := s.Pool.QueryRow(ctx, `insert into models (root_id, rel_path, dir_name, folder_id)
		values ($1,$2,$3,$4) returning id`, rootID, rel, path.Base(rel), folderID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func splitPath(p string) []string {
	var out []string
	for p != "." && p != "" {
		out = append([]string{path.Base(p)}, out...)
		p = path.Dir(p)
	}
	return out
}

func addFile(t *testing.T, s *Store, modelID int64, rel, kind string, size int64) int64 {
	t.Helper()
	var id int64
	if err := s.Pool.QueryRow(context.Background(), `insert into files (model_id, rel_path, kind, size, mtime)
		values ($1,$2,$3,$4,now()) returning id`, modelID, rel, kind, size).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func exec(t *testing.T, s *Store, q string, args ...any) {
	t.Helper()
	if _, err := s.Pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

func setTags(t *testing.T, s *Store, id int64, names ...string) {
	t.Helper()
	if _, err := s.SetTags(context.Background(), id, names); err != nil {
		t.Fatal(err)
	}
}

func listIDs(t *testing.T, s *Store, q ListQuery) []int64 {
	t.Helper()
	p, err := s.ListModels(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for _, m := range p.Items {
		ids = append(ids, m.ID)
	}
	return ids
}

func TestListFiltersAndPaging(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	var ids []int64
	for i := range 60 {
		ids = append(ids, addModel(t, s, lib, fmt.Sprintf("bulk/m%02d", i)))
	}

	p, err := s.ListModels(ctx, ListQuery{Page: 2})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 60 || p.Page != 2 || p.PerPage != 48 || len(p.Items) != 12 {
		t.Fatalf("page 2: total=%d page=%d per=%d items=%d", p.Total, p.Page, p.PerPage, len(p.Items))
	}
	// Default sort -added: same created_at in one tx-less seed, so id desc decides;
	// page 2 holds the 12 oldest.
	if p.Items[11].ID != ids[0] {
		t.Errorf("last of page 2 = %d, want oldest %d", p.Items[11].ID, ids[0])
	}
	if p, _ := s.ListModels(ctx, ListQuery{PerPage: 1000}); p.PerPage != 200 || len(p.Items) != 60 {
		t.Errorf("per_page clamp: per=%d items=%d", p.PerPage, len(p.Items))
	}

	// Tags: AND semantics, case-insensitive.
	setTags(t, s, ids[0], "a", "b")
	setTags(t, s, ids[1], "A")
	setTags(t, s, ids[2], "b")
	if got := listIDs(t, s, ListQuery{Tags: []string{"a", "B"}}); !reflect.DeepEqual(got, []int64{ids[0]}) {
		t.Errorf("tags a,b = %v, want [%d]", got, ids[0])
	}

	// Printed by anyone.
	if err := s.MarkPrinted(ctx, ids[3], testdb.LocalUserID, time.Now()); err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	if got := listIDs(t, s, ListQuery{Printed: &yes}); !reflect.DeepEqual(got, []int64{ids[3]}) {
		t.Errorf("printed = %v", got)
	}
	if p, _ := s.ListModels(ctx, ListQuery{Printed: &no}); p.Total != 59 {
		t.Errorf("not printed total = %d", p.Total)
	}

	// Folder prefix, segment-aware.
	p1 := addModel(t, s, lib, "parent1/Direct")
	sub := addModel(t, s, lib, "parent1/sub/Deep")
	addModel(t, s, lib, "parent10/Other")
	if got := listIDs(t, s, ListQuery{Folder: "parent1", Sort: "added"}); !reflect.DeepEqual(got, []int64{p1, sub}) {
		t.Errorf("folder parent1 = %v, want [%d %d]", got, p1, sub)
	}

	// Q on display name, dir name and tag name.
	wy := addModel(t, s, lib, "x/dragon_v2")
	if err := s.SetDisplayName(ctx, wy, ptr("Big Wyvern")); err != nil {
		t.Fatal(err)
	}
	gob := addModel(t, s, lib, "x/Goblin")
	setTags(t, s, gob, "Fantasy")
	for q, want := range map[string]int64{"wyVERN": wy, "DRAGON_v": wy, "fantas": gob} {
		if got := listIDs(t, s, ListQuery{Q: q}); !reflect.DeepEqual(got, []int64{want}) {
			t.Errorf("q %q = %v, want [%d]", q, got, want)
		}
	}

	// Missing only with status=missing.
	exec(t, s, `update models set status = 'missing', missing_since = now() where id = $1`, gob)
	if got := listIDs(t, s, ListQuery{Q: "goblin"}); len(got) != 0 {
		t.Errorf("missing shown in default list: %v", got)
	}
	if got := listIDs(t, s, ListQuery{Status: "missing"}); !reflect.DeepEqual(got, []int64{gob}) {
		t.Errorf("status missing = %v", got)
	}

	// Removed library never appears.
	other := addLib(t, s, "/libraries/b")
	hidden := addModel(t, s, other, "Hidden")
	if got := listIDs(t, s, ListQuery{LibraryID: other}); !reflect.DeepEqual(got, []int64{hidden}) {
		t.Errorf("library filter = %v", got)
	}
	if err := s.RemoveLibrary(ctx, other); err != nil {
		t.Fatal(err)
	}
	if got := listIDs(t, s, ListQuery{Q: "hidden"}); len(got) != 0 {
		t.Errorf("removed library model listed: %v", got)
	}
	if _, err := s.GetModel(ctx, hidden); err != ErrNotFound {
		t.Errorf("GetModel removed = %v, want ErrNotFound", err)
	}
}

func TestListSortAndSummary(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	b := addModel(t, s, lib, "f/bravo")
	a := addModel(t, s, lib, "f/Alpha")
	c := addModel(t, s, lib, "charlie")
	addFile(t, s, b, "b.stl", "model", 500)
	addFile(t, s, b, "b.zip", "archive", 1000)
	cover := addFile(t, s, b, "cover.jpg", "image", 5)
	exec(t, s, `update models set total_size = 1505, cover_file_id = $2 where id = $1`, b, cover)
	exec(t, s, `update models set total_size = 10 where id = $1`, a)

	for sort, want := range map[string][]int64{
		"name": {a, b, c}, "-name": {c, b, a},
		"size": {c, a, b}, "-size": {b, a, c},
		"added": {b, a, c}, "": {c, a, b},
	} {
		if got := listIDs(t, s, ListQuery{Sort: sort}); !reflect.DeepEqual(got, want) {
			t.Errorf("sort %q = %v, want %v", sort, got, want)
		}
	}

	setTags(t, s, b, "zeta", "Alpha")
	p, err := s.ListModels(ctx, ListQuery{Q: "bravo"})
	if err != nil || len(p.Items) != 1 {
		t.Fatalf("list: %v %v", p, err)
	}
	m := p.Items[0]
	if m.Name != "bravo" || m.DirName != "bravo" || m.Folder != "f" || m.LibraryID != lib ||
		m.LibraryLabel != "" || m.Status != "present" || m.FileCount != 3 || m.TotalSize != 1505 ||
		!m.HasZip || m.CoverFileID == nil || *m.CoverFileID != cover || m.CreatedAt.IsZero() {
		t.Errorf("summary = %+v", m)
	}
	if !reflect.DeepEqual(m.Tags, []string{"Alpha", "zeta"}) {
		t.Errorf("tags = %v", m.Tags)
	}
	if len(m.PrintedBy) != 0 || m.PrintedBy == nil {
		t.Errorf("printed_by = %#v, want empty non-nil", m.PrintedBy)
	}
}

func TestGetModelAndFile(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	id := addModel(t, s, lib, "f/Dragon")
	fb := addFile(t, s, id, "parts/b.stl", "model", 2)
	fa := addFile(t, s, id, "a.txt", "other", 1)

	d, err := s.GetModel(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if d.AbsPath != "/libraries/a/f/Dragon" || d.LibraryPath != "/libraries/a" || d.RelPath != "f/Dragon" || d.DisplayName != nil || len(d.Files) != 2 ||
		d.Files[0].ID != fa || d.Files[1].RelPath != "parts/b.stl" || d.Files[1].Kind != "model" || d.Files[1].Size != 2 {
		t.Errorf("detail = %+v", d)
	}
	if _, err := s.GetModel(ctx, 9999); err != ErrNotFound {
		t.Errorf("GetModel unknown = %v", err)
	}

	fi, root, rel, err := s.GetFile(ctx, fb)
	if err != nil || fi.RelPath != "parts/b.stl" || root != "/libraries/a" || rel != "f/Dragon" {
		t.Errorf("GetFile = %+v %q %q %v", fi, root, rel, err)
	}
	if _, _, _, err := s.GetFile(ctx, 9999); err != ErrNotFound {
		t.Errorf("GetFile unknown = %v", err)
	}
	if key, err := s.FileThumbKey(ctx, fb); err != nil || key != "" {
		t.Errorf("FileThumbKey none = %q %v", key, err)
	}
	if err := s.SetThumbKey(ctx, fb, "abc123"); err != nil {
		t.Fatal(err)
	}
	if key, err := s.FileThumbKey(ctx, fb); err != nil || key != "abc123" {
		t.Errorf("FileThumbKey = %q %v", key, err)
	}
	if err := s.RemoveLibrary(ctx, lib); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.GetFile(ctx, fb); err != ErrNotFound {
		t.Errorf("GetFile removed library = %v", err)
	}
	if _, err := s.FileThumbKey(ctx, fb); err != ErrNotFound {
		t.Errorf("FileThumbKey removed library = %v", err)
	}
}

func ptr(s string) *string { return &s }

func TestDisplayNameUsedAndReset(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id := addModel(t, s, addLib(t, s, "/libraries/a"), "dragon_v2")
	if err := s.SetDisplayName(ctx, id, ptr("Wyvern")); err != nil {
		t.Fatal(err)
	}
	d, err := s.GetModel(ctx, id)
	if err != nil || d.Name != "Wyvern" || d.DisplayName == nil || *d.DisplayName != "Wyvern" {
		t.Fatalf("after set: %+v %v", d.ModelSummary, err)
	}
	for _, reset := range []*string{nil, ptr(""), ptr("  ")} {
		if err := s.SetDisplayName(ctx, id, ptr("Wyvern")); err != nil {
			t.Fatal(err)
		}
		if err := s.SetDisplayName(ctx, id, reset); err != nil {
			t.Fatal(err)
		}
		d, _ := s.GetModel(ctx, id)
		if d.Name != "dragon_v2" || d.DisplayName != nil {
			t.Errorf("reset %v: name %q display %v", reset, d.Name, d.DisplayName)
		}
	}
	if err := s.SetDisplayName(ctx, 9999, ptr("x")); err != ErrNotFound {
		t.Errorf("unknown model = %v", err)
	}
}

func TestSetTagsDedupe(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	id := addModel(t, s, lib, "m")
	got, err := s.SetTags(ctx, id, []string{" Gift", "gift", "PETG", ""})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"Gift", "PETG"}) {
		t.Fatalf("SetTags = %v", got)
	}
	// Existing global tag keeps its stored case; replacing drops old links
	// but keeps the tag row.
	other := addModel(t, s, lib, "n")
	got, err = s.SetTags(ctx, other, []string{"petg", "new"})
	if err != nil || !reflect.DeepEqual(got, []string{"PETG", "new"}) {
		t.Fatalf("SetTags other = %v %v", got, err)
	}
	if _, err := s.SetTags(ctx, id, []string{"new"}); err != nil {
		t.Fatal(err)
	}
	tags, err := s.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []TagCount{{"Gift", 0}, {"new", 2}, {"PETG", 1}}
	if !reflect.DeepEqual(tags, want) {
		t.Errorf("ListTags = %v, want %v", tags, want)
	}
	if _, err := s.SetTags(ctx, 9999, []string{"x"}); err != ErrNotFound {
		t.Errorf("unknown model = %v", err)
	}
	if got, err := s.SetTags(ctx, id, nil); err != nil || len(got) != 0 {
		t.Errorf("clear = %v %v", got, err)
	}
}

func TestPrintedBy(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id := addModel(t, s, addLib(t, s, "/libraries/a"), "m")
	at := time.Date(2025, 11, 20, 0, 0, 0, 0, time.UTC)
	if err := s.MarkPrinted(ctx, id, testdb.LocalUserID, at); err != nil {
		t.Fatal(err)
	}
	d, err := s.GetModel(ctx, id)
	if err != nil || len(d.PrintedBy) != 1 {
		t.Fatalf("printed_by = %+v %v", d.PrintedBy, err)
	}
	pb := d.PrintedBy[0]
	if pb.Username != "Local" || pb.UserID != testdb.LocalUserID || !pb.PrintedAt.Equal(at) {
		t.Errorf("printed_by[0] = %+v", pb)
	}
	later := at.AddDate(0, 1, 0)
	if err := s.MarkPrinted(ctx, id, testdb.LocalUserID, later); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.GetModel(ctx, id); !d.PrintedBy[0].PrintedAt.Equal(later) {
		t.Errorf("re-mark kept %v, want %v", d.PrintedBy[0].PrintedAt, later)
	}
	for range 2 { // second unmark is a no-op
		if err := s.UnmarkPrinted(ctx, id, testdb.LocalUserID); err != nil {
			t.Fatal(err)
		}
	}
	if d, _ := s.GetModel(ctx, id); len(d.PrintedBy) != 0 {
		t.Errorf("after unmark = %+v", d.PrintedBy)
	}
	if err := s.MarkPrinted(ctx, 9999, testdb.LocalUserID, at); err != ErrNotFound {
		t.Errorf("unknown model = %v", err)
	}
}

func TestFolderTree(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	a := addLib(t, s, "/libraries/a")
	addModel(t, s, a, "RootModel")
	addModel(t, s, a, "p/One")
	addModel(t, s, a, "p/q/Two")
	gone := addModel(t, s, a, "empty/Gone")
	exec(t, s, `update models set status = 'missing' where id = $1`, gone)
	b := addLib(t, s, "/libraries/b")
	addModel(t, s, b, "r/Three")
	c := addLib(t, s, "/libraries/c")
	addModel(t, s, c, "Removed")
	if err := s.RemoveLibrary(ctx, c); err != nil {
		t.Fatal(err)
	}

	got, err := s.FolderTree(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []FolderNode{
		{LibraryID: a, Path: "", Count: 3, Children: []FolderNode{
			{LibraryID: a, Path: "p", Count: 2, Children: []FolderNode{
				{LibraryID: a, Path: "p/q", Count: 1, Children: []FolderNode{}},
			}},
		}},
		{LibraryID: b, Path: "", Count: 1, Children: []FolderNode{
			{LibraryID: b, Path: "r", Count: 1, Children: []FolderNode{}},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %+v\nwant %+v", got, want)
	}
}

func TestListPrintedByUser(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	m1, m2, m3 := addModel(t, s, lib, "m1"), addModel(t, s, lib, "m2"), addModel(t, s, lib, "m3")
	a, err := s.CreateUser(ctx, "alice", "", "h", false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateUser(ctx, "bob", "", "h", false)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2025, 11, 20, 0, 0, 0, 0, time.UTC)
	if err := s.MarkPrinted(ctx, m1, a.ID, at); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkPrinted(ctx, m2, b.ID, at); err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	got := func(printed *bool) []int64 {
		ids := listIDs(t, s, ListQuery{Printed: printed, PrintedBy: a.ID, Sort: "name"})
		return ids
	}
	if ids := got(&yes); !reflect.DeepEqual(ids, []int64{m1}) {
		t.Errorf("alice printed = %v, want [%d]", ids, m1)
	}
	if ids := got(&no); !reflect.DeepEqual(ids, []int64{m2, m3}) {
		t.Errorf("alice not printed = %v, want [%d %d]", ids, m2, m3)
	}
}
