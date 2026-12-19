package runner

import (
	"context"
	"encoding/json"
	"errors"
	"hash/fnv"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"modelshelf/api/internal/db/testdb"
	"modelshelf/api/internal/settings"
	"modelshelf/api/internal/store"
)

type thumbCall struct {
	path  string
	size  int64
	mtime time.Time
}

type fakeThumbs struct {
	mu    sync.Mutex
	fail  bool // Enqueue returns an error
	calls []thumbCall
}

func (f *fakeThumbs) Enqueue(_ context.Context, root, rel string, size int64, mtime time.Time) (string, error) {
	absPath := filepath.Join(root, filepath.FromSlash(rel))
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, thumbCall{absPath, size, mtime})
	if f.fail {
		return "", errors.New("boom")
	}
	return "key-" + filepath.Base(absPath), nil
}

func (f *fakeThumbs) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type fixture struct {
	r      *Runner
	st     *store.Store
	thumbs *fakeThumbs
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := testdb.New(t)
	st := &store.Store{Pool: pool}
	th := &fakeThumbs{}
	return &fixture{
		r: &Runner{
			Store:    st,
			Settings: settings.NewStore(pool, func(string) string { return "" }),
			Thumbs:   th,
			Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
			LockKey:  testLockKey(t),
		},
		st:     st,
		thumbs: th,
	}
}

// testLockKey gives each test its own advisory lock key so tests in other
// packages holding the real key cannot make these scans busy.
func testLockKey(t *testing.T) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte("runner_test/" + t.Name()))
	return int64(h.Sum64() >> 1)
}

func write(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) addLib(t *testing.T, root string) int64 {
	t.Helper()
	lib, err := f.st.AddLibrary(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	return lib.ID
}

func (f *fixture) run(t *testing.T) *store.ScanStatus {
	t.Helper()
	ctx := context.Background()
	id, err := f.r.Run(ctx, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	st, err := f.st.LatestScan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st == nil || st.ID != id {
		t.Fatalf("latest scan %+v, want id %d", st, id)
	}
	return st
}

func (f *fixture) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := f.st.Pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type modelRow struct {
	ID           int64
	Status       string
	MissingSince *time.Time
	UpdatedAt    time.Time
	Folder       string
}

func (f *fixture) models(t *testing.T, rootID int64) map[string]modelRow {
	t.Helper()
	rows, err := f.st.Pool.Query(context.Background(), `
		select m.rel_path, m.id, m.status, m.missing_since, m.updated_at, coalesce(fo.path, '')
		from models m left join folders fo on fo.id = m.folder_id
		where m.root_id = $1`, rootID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]modelRow{}
	for rows.Next() {
		var rel string
		var m modelRow
		if err := rows.Scan(&rel, &m.ID, &m.Status, &m.MissingSince, &m.UpdatedAt, &m.Folder); err != nil {
			t.Fatal(err)
		}
		out[rel] = m
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// basicTree is the tree of detect's TestDetectBasic.
var basicTree = []string{"parent1/Model 1/a.stl", "parent1/Model 2/b.obj", "parent2/Model 3/c.zip"}

func TestScanFindsModels(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, basicTree...)
	write(t, root, "parent1/Model 1/images/z.png", "parent1/Model 1/images/Main.jpg", "parent1/Model 1/readme.txt")
	lib := f.addLib(t, root)

	st := f.run(t)
	if st.Status != "ok" || st.ModelsNew != 3 || st.ModelsFound != 3 || st.FinishedAt == nil || st.Error != "" {
		t.Fatalf("scan %+v", st)
	}
	ms := f.models(t, lib)
	if len(ms) != 3 {
		t.Fatalf("models %+v", ms)
	}
	for rel, folder := range map[string]string{"parent1/Model 1": "parent1", "parent1/Model 2": "parent1", "parent2/Model 3": "parent2"} {
		if m := ms[rel]; m.Status != "present" || m.Folder != folder {
			t.Errorf("%s: %+v", rel, m)
		}
	}
	if n := f.count(t, `select count(*) from folders where root_id=$1 and parent_id is null`, lib); n != 2 {
		t.Errorf("folders = %d, want 2", n)
	}
	m1 := ms["parent1/Model 1"].ID
	var cover string
	var total int64
	if err := f.st.Pool.QueryRow(context.Background(), `select f.rel_path, m.total_size
		from models m join files f on f.id = m.cover_file_id where m.id=$1`, m1).Scan(&cover, &total); err != nil {
		t.Fatal(err)
	}
	if cover != "images/Main.jpg" || total != 4 {
		t.Errorf("cover %q total %d", cover, total)
	}
	if n := f.count(t, `select count(*) from files where model_id=$1 and kind='image' and thumb_key like 'key-%'`, m1); n != 2 {
		t.Errorf("thumb keys = %d, want 2", n)
	}
	if f.thumbs.count() != 2 {
		t.Errorf("thumb calls = %d", f.thumbs.count())
	}
	want := filepath.Join(root, "parent1", "Model 1", "images", "Main.jpg")
	found := false
	for _, c := range f.thumbs.calls {
		found = found || (c.path == want && c.size == 1 && !c.mtime.IsZero())
	}
	if !found {
		t.Errorf("no thumb call for %s: %+v", want, f.thumbs.calls)
	}
	var status string
	var lastScan int64
	if err := f.st.Pool.QueryRow(context.Background(), `select last_status, last_scan_id from library_roots where id=$1`, lib).Scan(&status, &lastScan); err != nil {
		t.Fatal(err)
	}
	if status != "ok" || lastScan != st.ID {
		t.Errorf("library %s %d", status, lastScan)
	}
}

func TestScanNestedFolders(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, "a/b/c/M/x.stl", "Top/y.stl")
	lib := f.addLib(t, root)
	f.run(t)
	ms := f.models(t, lib)
	if ms["a/b/c/M"].Folder != "a/b/c" {
		t.Errorf("nested %+v", ms["a/b/c/M"])
	}
	if n := f.count(t, `select count(*) from models where rel_path='Top' and folder_id is null`); n != 1 {
		t.Errorf("root-level model folder_id not null")
	}
	if n := f.count(t, `select count(*) from folders c join folders p on p.id = c.parent_id
		where c.path='a/b/c' and p.path='a/b'`); n != 1 {
		t.Errorf("a/b/c not linked to a/b")
	}
	if n := f.count(t, `select count(*) from folders where path='a' and parent_id is null`); n != 1 {
		t.Errorf("a not a top folder")
	}
	if n := f.count(t, `select count(*) from folders`); n != 3 {
		t.Errorf("folders = %d, want 3", n)
	}
}

func TestRescanIsIdempotent(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, basicTree...)
	write(t, root, "parent1/Model 1/p.png")
	lib := f.addLib(t, root)
	first := f.run(t)
	before := f.models(t, lib)
	fileSnap := func() string {
		var s string
		if err := f.st.Pool.QueryRow(context.Background(),
			`select string_agg(id::text || ':' || xmin::text, ',' order by id) from files`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	files := fileSnap()
	calls := f.thumbs.count()

	second := f.run(t)
	if second.Status != "ok" || second.ModelsNew != 0 || second.ModelsFound != 3 || second.ID == first.ID {
		t.Fatalf("second scan %+v", second)
	}
	after := f.models(t, lib)
	for rel, b := range before {
		a := after[rel]
		if a.ID != b.ID || !a.UpdatedAt.Equal(b.UpdatedAt) || a.Status != "present" {
			t.Errorf("%s: before %+v after %+v", rel, b, a)
		}
	}
	if got := fileSnap(); got != files {
		t.Errorf("files rewritten:\n%s\n%s", files, got)
	}
	if f.thumbs.count() <= calls {
		t.Errorf("images not re-offered to the thumbnailer (missing files must regenerate)")
	}
	if n := f.count(t, `select count(*) from models where last_seen_scan_id=$1`, second.ID); n != 3 {
		t.Errorf("last_seen updated on %d models", n)
	}

	// A changed file is picked up.
	write(t, root, "parent1/Model 2/extra.stl")
	f.run(t)
	if n := f.count(t, `select count(*) from files f join models m on m.id=f.model_id where m.rel_path='parent1/Model 2'`); n != 2 {
		t.Errorf("Model 2 files = %d", n)
	}
	if a := f.models(t, lib)["parent1/Model 2"]; !a.UpdatedAt.After(before["parent1/Model 2"].UpdatedAt) {
		t.Errorf("updated_at not bumped")
	}
}

func suggestions(t *testing.T, f *fixture) map[[2]int64]float64 {
	t.Helper()
	rows, err := f.st.Pool.Query(context.Background(),
		`select missing_model_id, candidate_model_id, score from rename_suggestions where not dismissed`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[[2]int64]float64{}
	for rows.Next() {
		var m, c int64
		var s float64
		if err := rows.Scan(&m, &c, &s); err != nil {
			t.Fatal(err)
		}
		out[[2]int64{m, c}] = s
	}
	return out
}

func rename(t *testing.T, root, from, to string) {
	t.Helper()
	if err := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
		t.Fatal(err)
	}
}

func TestScanMarksMissingAndSuggests(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, basicTree...)
	lib := f.addLib(t, root)
	f.run(t)
	rename(t, root, "parent1/Model 1", "parent1/Model 1 renamed")

	st := f.run(t)
	if st.Status != "ok" || st.ModelsNew != 1 || st.ModelsMissing != 1 {
		t.Fatalf("scan %+v", st)
	}
	ms := f.models(t, lib)
	old, nw := ms["parent1/Model 1"], ms["parent1/Model 1 renamed"]
	if old.Status != "missing" || old.MissingSince == nil || nw.Status != "present" {
		t.Fatalf("old %+v new %+v", old, nw)
	}
	sg := suggestions(t, f)
	if len(sg) != 1 || sg[[2]int64{old.ID, nw.ID}] != 1.0 {
		t.Fatalf("suggestions %+v", sg)
	}
}

func TestDismissedSuggestionStaysDismissed(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, basicTree...)
	lib := f.addLib(t, root)
	f.run(t)
	rename(t, root, "parent1/Model 1", "parent1/Model 1 renamed")
	f.run(t)
	ms := f.models(t, lib)
	old, nw := ms["parent1/Model 1"].ID, ms["parent1/Model 1 renamed"].ID
	if _, err := f.st.Pool.Exec(context.Background(), `update rename_suggestions set dismissed=true`); err != nil {
		t.Fatal(err)
	}
	// A second copy elsewhere is the next best candidate once the pair is dismissed.
	write(t, root, "parent2/Copy/a.stl")
	f.run(t)
	cp := f.models(t, lib)["parent2/Copy"].ID
	sg := suggestions(t, f)
	if len(sg) != 1 || sg[[2]int64{old, cp}] != 1.0 {
		t.Fatalf("suggestions %+v", sg)
	}
	if n := f.count(t, `select count(*) from rename_suggestions where missing_model_id=$1 and candidate_model_id=$2 and dismissed`, old, nw); n != 1 {
		t.Errorf("dismissed pair lost")
	}
}

func TestReappearUnmarks(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, basicTree...)
	lib := f.addLib(t, root)
	f.run(t)
	rename(t, root, "parent1/Model 1", "parent1/Model 1 renamed")
	f.run(t)
	rename(t, root, "parent1/Model 1 renamed", "parent1/Model 1")

	f.run(t)
	ms := f.models(t, lib)
	old, nw := ms["parent1/Model 1"], ms["parent1/Model 1 renamed"]
	if old.Status != "present" || old.MissingSince != nil {
		t.Fatalf("old %+v", old)
	}
	sg := suggestions(t, f)
	if _, ok := sg[[2]int64{old.ID, nw.ID}]; ok {
		t.Fatalf("suggestion for reappeared model kept: %+v", sg)
	}
	// The renamed copy is now the missing one; it may point back at the original.
	if nw.Status != "missing" {
		t.Errorf("renamed copy %+v", nw)
	}
}

func TestScanEmptyRootDoesNotMarkMissing(t *testing.T) {
	for name, breakRoot := range map[string]func(string) error{
		"emptied": func(root string) error {
			ents, err := os.ReadDir(root)
			if err != nil {
				return err
			}
			for _, e := range ents {
				if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil {
					return err
				}
			}
			// Junk left on an unmounted share does not count as content.
			return os.WriteFile(filepath.Join(root, ".DS_Store"), []byte("x"), 0o600)
		},
		"deleted": os.RemoveAll,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			a, b := t.TempDir(), t.TempDir()
			write(t, a, basicTree...)
			write(t, b, "B1/x.stl")
			libA, libB := f.addLib(t, a), f.addLib(t, b)
			f.run(t)

			if err := breakRoot(a); err != nil {
				t.Fatal(err)
			}
			write(t, b, "B2/y.stl")
			st := f.run(t)
			if st.Status != "ok" || st.ModelsNew != 1 || st.ModelsMissing != 0 || !strings.Contains(st.Error, a) {
				t.Fatalf("scan %+v", st)
			}
			for rel, m := range f.models(t, libA) {
				if m.Status != "present" {
					t.Errorf("%s became %s", rel, m.Status)
				}
			}
			if len(f.models(t, libB)) != 2 {
				t.Errorf("library B not scanned")
			}
			var sa, sb string
			if err := f.st.Pool.QueryRow(context.Background(),
				`select (select last_status from library_roots where id=$1), (select last_status from library_roots where id=$2)`,
				libA, libB).Scan(&sa, &sb); err != nil {
				t.Fatal(err)
			}
			if sa != "unreachable" || sb != "ok" {
				t.Errorf("status a=%s b=%s", sa, sb)
			}
		})
	}
}

func TestScanSkipsRemovedLibrary(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, basicTree...)
	lib := f.addLib(t, root)
	f.run(t)
	if err := f.st.RemoveLibrary(context.Background(), lib); err != nil {
		t.Fatal(err)
	}
	snap := func() string {
		var s string
		if err := f.st.Pool.QueryRow(context.Background(), `select
			(select string_agg(id || status || coalesce(last_seen_scan_id, 0), ',' order by id) from models) ||
			(select count(*) from files)::text ||
			(select last_status || last_scan_id from library_roots where id=$1)`, lib).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := snap()
	rename(t, root, "parent1/Model 1", "parent1/Model 1 renamed")
	write(t, root, "New/n.stl")
	if _, err := f.r.Run(context.Background(), []int64{lib}); err != nil {
		t.Fatal(err)
	}
	st := f.run(t)
	if st.Status != "ok" || st.ModelsFound != 0 {
		t.Fatalf("scan %+v", st)
	}
	if after := snap(); after != before {
		t.Errorf("rows changed:\n%s\n%s", before, after)
	}
}

func TestScanLockSingleRunner(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	conn, err := f.st.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `select pg_advisory_lock($1)`, f.r.LockKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.Start(ctx, nil); !errors.Is(err, ErrBusy) {
		t.Fatalf("Start err = %v, want ErrBusy", err)
	}
	if _, err := f.r.Run(ctx, nil); !errors.Is(err, ErrBusy) {
		t.Fatalf("Run err = %v, want ErrBusy", err)
	}
	if n := f.count(t, `select count(*) from scans`); n != 0 {
		t.Errorf("scans rows = %d", n)
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_unlock($1)`, f.r.LockKey); err != nil {
		t.Fatal(err)
	}

	id, err := f.r.Start(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		st, err := f.st.LatestScan(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if st.ID == id && st.Status == "ok" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("scan not finished: %+v", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// The lock is released once the async scan finishes.
	deadline = time.Now().Add(10 * time.Second)
	for {
		if _, err := f.r.Run(ctx, nil); err == nil {
			break
		} else if !errors.Is(err, ErrBusy) || time.Now().After(deadline) {
			t.Fatalf("Run after Start: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestScanUsesGenericNamesFromSettings(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.r.Settings.Update(ctx, map[string]json.RawMessage{"model_subdir_names": json.RawMessage(`["bits"]`)}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write(t, root, "X/bits/a.stl")
	lib := f.addLib(t, root)
	f.run(t)
	ms := f.models(t, lib)
	if _, ok := ms["X"]; !ok || len(ms) != 1 {
		t.Fatalf("models %+v", ms)
	}
	if n := f.count(t, `select count(*) from files where rel_path='bits/a.stl'`); n != 1 {
		t.Errorf("file rel_path not relative to model")
	}
}

func TestScanUsesContainsNamesFromSettings(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	root := t.TempDir()
	write(t, root, "model_x/model_x_pre_supported_stl/a.stl", "model_x/model_x_no_supports/b.stl", "Fantasy/Castle/c.stl")
	lib := f.addLib(t, root)
	f.run(t)
	ms := f.models(t, lib)
	for _, rel := range []string{"model_x/model_x_pre_supported_stl", "model_x/model_x_no_supports", "Fantasy/Castle"} {
		if ms[rel].Status != "present" {
			t.Fatalf("first scan: %s %+v (all %+v)", rel, ms[rel], ms)
		}
	}
	if len(ms) != 3 {
		t.Fatalf("first scan models %+v", ms)
	}

	if _, err := f.r.Settings.Update(ctx, map[string]json.RawMessage{"model_subdir_contains": json.RawMessage(`["support"]`)}); err != nil {
		t.Fatal(err)
	}
	st := f.run(t)
	if st.ModelsMissing != 2 || st.ModelsNew != 1 {
		t.Fatalf("second scan %+v", st)
	}
	ms = f.models(t, lib)
	want := map[string]string{
		"model_x":                           "present",
		"Fantasy/Castle":                    "present",
		"model_x/model_x_pre_supported_stl": "missing",
		"model_x/model_x_no_supports":       "missing",
	}
	if len(ms) != len(want) {
		t.Fatalf("models %+v", ms)
	}
	for rel, status := range want {
		if ms[rel].Status != status {
			t.Errorf("%s: status %q want %q", rel, ms[rel].Status, status)
		}
	}
	if n := f.count(t, `select count(*) from files where rel_path='model_x_pre_supported_stl/a.stl'`); n != 1 {
		t.Errorf("merged file rel_path: count %d", n)
	}
	if s := suggestions(t, f); len(s) != 0 {
		t.Errorf("rename suggestions %v", s)
	}
}

// A model folder holding a single variant subfolder merges into a model with
// the same files, so the old row gets a rename suggestion (CHANGELOG 0.4.1).
func TestScanContainsMergeSuggestsRename(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	root := t.TempDir()
	write(t, root, "model_y/model_y_supported_v2/a.stl", "model_y/model_y_supported_v2/b.stl")
	lib := f.addLib(t, root)
	f.run(t)
	if _, err := f.r.Settings.Update(ctx, map[string]json.RawMessage{"model_subdir_contains": json.RawMessage(`["support"]`)}); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	ms := f.models(t, lib)
	if ms["model_y"].Status != "present" || ms["model_y/model_y_supported_v2"].Status != "missing" {
		t.Fatalf("models %+v", ms)
	}
	want := [2]int64{ms["model_y/model_y_supported_v2"].ID, ms["model_y"].ID}
	if s := suggestions(t, f); len(s) != 1 || s[want] != 1 {
		t.Fatalf("suggestions %v want %v", s, want)
	}
}

func TestNilThumbs(t *testing.T) {
	f := newFixture(t)
	f.r.Thumbs = nil
	root := t.TempDir()
	write(t, root, "M/x.stl", "M/x.png")
	f.addLib(t, root)
	if st := f.run(t); st.Status != "ok" || st.ModelsNew != 1 {
		t.Fatalf("scan %+v", st)
	}
}

func TestSchedulerRunsAndStops(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, "M/x.stl")
	f.addLib(t, root)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		RunScheduler(ctx, f.r, func() time.Duration { return 10 * time.Millisecond })
		close(done)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for f.count(t, `select count(*) from scans where status='ok'`) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("scheduler did not scan twice")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("scheduler did not stop")
	}
}

func TestDefaultLockKey(t *testing.T) {
	if got := (&Runner{}).lockKey(); got != 7_000_001 {
		t.Errorf("default lock key = %d", got)
	}
	if got := (&Runner{LockKey: 42}).lockKey(); got != 42 {
		t.Errorf("lock key = %d", got)
	}
}

func TestNilLogDefaults(t *testing.T) {
	f := newFixture(t)
	f.r.Log = nil
	root := t.TempDir()
	write(t, root, "M/x.stl")
	f.addLib(t, root)
	if st := f.run(t); st.Status != "ok" || st.ModelsNew != 1 {
		t.Fatalf("scan %+v", st)
	}
}

func TestEmptyLibraryIDsMeansAll(t *testing.T) {
	f := newFixture(t)
	a, b := t.TempDir(), t.TempDir()
	write(t, a, "A1/x.stl")
	write(t, b, "B1/y.stl")
	f.addLib(t, a)
	f.addLib(t, b)
	if _, err := f.r.Run(context.Background(), []int64{}); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `select count(*) from models where status='present'`); n != 2 {
		t.Errorf("present models = %d, want 2", n)
	}
}

func TestLibraryRemovedMidScan(t *testing.T) {
	for name, drop := range map[string]func(*store.Store, int64) error{
		"removed": func(s *store.Store, id int64) error { return s.RemoveLibrary(context.Background(), id) },
		"deleted": func(s *store.Store, id int64) error {
			_, err := s.DeleteLibraryData(context.Background(), id)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			a, b := t.TempDir(), t.TempDir()
			write(t, a, "A1/x.stl")
			write(t, b, "B1/y.stl", "B2/z.stl")
			libA, libB := f.addLib(t, a), f.addLib(t, b)
			f.run(t)

			// B changes on disk, then disappears from the DB mid-scan.
			if err := os.RemoveAll(filepath.Join(b, "B1")); err != nil {
				t.Fatal(err)
			}
			write(t, a, "A2/w.stl")
			f.r.beforeLibrary = func(id int64) {
				if id == libB {
					if err := drop(f.st, libB); err != nil {
						t.Error(err)
					}
				}
			}
			st := f.run(t)
			if st.Status != "ok" || st.ModelsNew != 1 || st.ModelsMissing != 0 {
				t.Fatalf("scan %+v", st)
			}
			if n := len(f.models(t, libA)); n != 2 {
				t.Errorf("library A models = %d, want 2", n)
			}
			if n := f.count(t, `select count(*) from models where root_id=$1 and status<>'present'`, libB); n != 0 {
				t.Errorf("library B models marked missing: %d", n)
			}
		})
	}
}

func TestSchedulerNilLog(t *testing.T) {
	f := newFixture(t)
	f.r.Log = nil
	bg := context.Background()
	conn, err := f.st.Pool.Acquire(bg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(bg, `select pg_advisory_lock($1)`, f.r.LockKey); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(bg, `select pg_advisory_unlock($1)`, f.r.LockKey) //nolint:errcheck
	ctx, cancel := context.WithTimeout(bg, 200*time.Millisecond)
	defer cancel()
	// Every tick hits ErrBusy (the debug log path); it must not panic.
	RunScheduler(ctx, f.r, func() time.Duration { return 5 * time.Millisecond })
}

func TestThumbnailRetriedWhenKeyMissing(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	write(t, root, "parent1/Model 1/a.stl", "parent1/Model 1/p.png")
	f.addLib(t, root)
	f.thumbs.fail = true
	f.run(t)
	if n := f.count(t, `select count(*) from files where kind='image' and thumb_key is not null`); n != 0 {
		t.Fatalf("keys stored despite failure: %d", n)
	}
	f.thumbs.fail = false
	calls := f.thumbs.count()
	f.run(t) // model unchanged, yet its image is retried
	if f.thumbs.count() != calls+1 {
		t.Errorf("calls %d -> %d, want one retry", calls, f.thumbs.count())
	}
	if n := f.count(t, `select count(*) from files where kind='image' and thumb_key is not null`); n != 1 {
		t.Errorf("keys = %d, want 1", n)
	}
	// Key stored but thumbnail file lost: the image is offered again, the
	// unchanged key is not rewritten.
	var xmin string
	q := `select xmin::text from files where kind='image'`
	if err := f.st.Pool.QueryRow(context.Background(), q).Scan(&xmin); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if f.thumbs.count() != calls+2 {
		t.Errorf("calls = %d, want %d: stored-key image must be re-enqueued", f.thumbs.count(), calls+2)
	}
	var after string
	if err := f.st.Pool.QueryRow(context.Background(), q).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != xmin {
		t.Errorf("unchanged key rewritten")
	}
}

func TestRunningReflectsLock(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if running, err := f.r.Running(ctx); err != nil || running {
		t.Fatalf("idle: running=%v err=%v", running, err)
	}
	conn, err := f.st.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `select pg_advisory_lock($1)`, f.r.LockKey); err != nil {
		t.Fatal(err)
	}
	if running, err := f.r.Running(ctx); err != nil || !running {
		t.Fatalf("locked: running=%v err=%v", running, err)
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_unlock($1)`, f.r.LockKey); err != nil {
		t.Fatal(err)
	}
	if running, err := f.r.Running(ctx); err != nil || running {
		t.Fatalf("unlocked: running=%v err=%v", running, err)
	}
}

func TestRecoverStaleFailsInterruptedScans(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.st.BeginScan(ctx); err != nil {
		t.Fatal(err)
	}

	// Another session holds the lock: a live scan, so nothing is touched.
	conn, err := f.st.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_lock($1)`, f.r.LockKey); err != nil {
		t.Fatal(err)
	}
	if n, err := f.r.RecoverStale(ctx); err != nil || n != 0 {
		t.Fatalf("locked: n=%d err=%v", n, err)
	}
	if st, err := f.st.LatestScan(ctx); err != nil || st.Status != "running" {
		t.Fatalf("locked: scan=%+v err=%v", st, err)
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_unlock($1)`, f.r.LockKey); err != nil {
		t.Fatal(err)
	}
	conn.Release()

	if n, err := f.r.RecoverStale(ctx); err != nil || n != 1 {
		t.Fatalf("unlocked: n=%d err=%v", n, err)
	}
	st, err := f.st.LatestScan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != "failed" || st.Error != "interrupted" || st.FinishedAt == nil {
		t.Fatalf("scan after recovery = %+v", st)
	}
	if running, err := f.r.Running(ctx); err != nil || running {
		t.Fatalf("lock still held after recovery: running=%v err=%v", running, err)
	}
}

// A scan start, holding the lock, closes rows left running by a crash in
// any replica, not only at startup.
func TestScanStartFailsLeftoverRunningScan(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	stale, err := f.st.BeginScan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.Run(ctx, nil); err != nil {
		t.Fatal(err)
	}
	var status, reason string
	if err := f.st.Pool.QueryRow(ctx, `select status, coalesce(error, '') from scans where id = $1`, stale).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || reason != "interrupted" {
		t.Fatalf("leftover scan: status=%q error=%q", status, reason)
	}
}
