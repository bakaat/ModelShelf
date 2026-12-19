package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/store"
)

type printedByJSON struct {
	User      string    `json:"user"`
	PrintedAt time.Time `json:"printed_at"`
}

type summaryJSON struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	DirName   string          `json:"dir_name"`
	Folder    string          `json:"folder"`
	Status    string          `json:"status"`
	Tags      []string        `json:"tags"`
	PrintedBy []printedByJSON `json:"printed_by"`
	FileCount int             `json:"file_count"`
	TotalSize int64           `json:"total_size"`
}

type listJSON struct {
	Items   []summaryJSON `json:"items"`
	Total   int           `json:"total"`
	Page    int           `json:"page"`
	PerPage int           `json:"per_page"`
}

type fileJSON struct {
	ID          int64  `json:"id"`
	RelPath     string `json:"rel_path"`
	Kind        string `json:"kind"`
	Size        int64  `json:"size"`
	Previewable bool   `json:"previewable"`
}

type detailJSON struct {
	summaryJSON
	Path        string     `json:"path"`
	DisplayName *string    `json:"display_name"`
	CoverFileID *int64     `json:"cover_file_id"`
	Files       []fileJSON `json:"files"`
}

// scan runs a synchronous scan of every active library.
func (e *testEnv) scan(t *testing.T) {
	t.Helper()
	if _, err := e.d.Runner.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}

// modelID returns the id of the present model whose dir name is dir.
func (e *testEnv) modelID(t *testing.T, dir string) int64 {
	t.Helper()
	for _, m := range decode[listJSON](t, e.do(t, "GET", "/api/models?per_page=200", nil)).Items {
		if m.DirName == dir {
			return m.ID
		}
	}
	t.Fatalf("model %q not found", dir)
	return 0
}

func (e *testEnv) detail(t *testing.T, id int64) detailJSON {
	t.Helper()
	rec := e.do(t, "GET", fmt.Sprintf("/api/models/%d", id), nil)
	wantStatus(t, rec, http.StatusOK, "")
	return decode[detailJSON](t, rec)
}

func TestParseListQuery(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/models?q=drag&library=3&tags=a,%20b,,c&printed=true&folder=parent1&status=missing&sort=-size&page=2&per_page=10", nil)
	got, err := parseListQuery(r)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	want := store.ListQuery{Q: "drag", LibraryID: 3, Folder: "parent1", Tags: []string{"a", "b", "c"},
		Printed: &yes, Status: "missing", Sort: "-size", Page: 2, PerPage: 10}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	r = httptest.NewRequest("GET", "/api/models?per_page=1000&page=0&printed=false", nil)
	got, err = parseListQuery(r)
	if err != nil || got.PerPage != 200 || got.Page != 1 || got.Printed == nil || *got.Printed || got.Status != "present" {
		t.Fatalf("clamped %+v %v", got, err)
	}
	r = httptest.NewRequest("GET", "/api/models?page=999999999", nil)
	if got, _ := parseListQuery(r); got.Page != 100000 || got.PerPage != 48 {
		t.Fatalf("defaults %+v", got)
	}
	for _, q := range []string{"printed=yes", "status=gone", "page=x", "per_page=1.5", "library=x"} {
		if _, err := parseListQuery(httptest.NewRequest("GET", "/api/models?"+q, nil)); err == nil {
			t.Errorf("%s: no error", q)
		}
	}
}

func TestListModelsQueryParams(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/parent1/Dragon/dragon.stl", "prints/parent1/Benchy/benchy.stl", "prints/other/Cube/cube.stl")
	e.addLibrary(t, "prints")
	e.scan(t)
	dragon := e.modelID(t, "Dragon")
	wantStatus(t, e.do(t, "PUT", fmt.Sprintf("/api/models/%d/tags", dragon), []string{"a", "b"}), http.StatusOK, "")
	wantStatus(t, e.do(t, "PUT", fmt.Sprintf("/api/models/%d/tags", e.modelID(t, "Benchy")), []string{"a"}), http.StatusOK, "")
	wantStatus(t, e.do(t, "PUT", fmt.Sprintf("/api/models/%d/printed", dragon), nil), http.StatusNoContent, "")

	rec := e.do(t, "GET", "/api/models?tags=a,b&printed=true&folder=parent1&sort=-size&page=1&per_page=10", nil)
	wantStatus(t, rec, http.StatusOK, "")
	l := decode[listJSON](t, rec)
	if l.Total != 1 || len(l.Items) != 1 || l.Items[0].ID != dragon || l.Page != 1 || l.PerPage != 10 {
		t.Fatalf("list %+v", l)
	}
	m := l.Items[0]
	if m.Folder != "parent1" || !reflect.DeepEqual(m.Tags, []string{"a", "b"}) || len(m.PrintedBy) != 1 ||
		m.PrintedBy[0].User != "testadmin" || m.PrintedBy[0].PrintedAt.IsZero() || m.FileCount != 1 {
		t.Fatalf("summary %+v", m)
	}
	if l := decode[listJSON](t, e.do(t, "GET", "/api/models?per_page=1000", nil)); l.PerPage != 200 || l.Total != 3 {
		t.Fatalf("clamped list %+v", l)
	}
	wantStatus(t, e.do(t, "GET", "/api/models?printed=maybe", nil), http.StatusBadRequest, "bad_request")
	if !rawHasKey(t, e.do(t, "GET", "/api/models?q=nothing-matches", nil).Body.Bytes(), "items", "[]") {
		t.Fatal("empty items must be []")
	}
}

func TestModelDetailAndRename(t *testing.T) {
	e := newEnv(t, map[string]string{"PREVIEW_MAX_MB": "1"})
	e.writeFiles(t, "prints/Dragon/dragon.stl", "prints/Dragon/notes.txt", "prints/Dragon/big.obj")
	if err := os.Truncate(filepath.Join(e.base, "prints/Dragon/big.obj"), 1<<20+1); err != nil {
		t.Fatal(err)
	}
	e.addLibrary(t, "prints")
	e.scan(t)
	id := e.modelID(t, "Dragon")

	d := e.detail(t, id)
	if d.Path != filepath.Join(e.base, "prints", "Dragon") || d.DisplayName != nil || d.Name != "Dragon" || len(d.Files) != 3 {
		t.Fatalf("detail %+v", d)
	}
	prev := map[string]bool{}
	for _, f := range d.Files {
		prev[f.RelPath] = f.Previewable
	}
	if want := map[string]bool{"big.obj": false, "dragon.stl": true, "notes.txt": false}; !reflect.DeepEqual(prev, want) {
		t.Fatalf("previewable %v", prev)
	}

	rec := e.do(t, "PATCH", fmt.Sprintf("/api/models/%d", id), map[string]any{"display_name": "Big Dragon"})
	wantStatus(t, rec, http.StatusOK, "")
	if d := decode[detailJSON](t, rec); d.Name != "Big Dragon" || d.DisplayName == nil || *d.DisplayName != "Big Dragon" {
		t.Fatalf("renamed %+v", d)
	}
	rec = e.do(t, "PATCH", fmt.Sprintf("/api/models/%d", id), map[string]any{"display_name": nil})
	if d := decode[detailJSON](t, rec); d.Name != "Dragon" || d.DisplayName != nil {
		t.Fatalf("reset %+v", d)
	}
	wantStatus(t, e.do(t, "PATCH", fmt.Sprintf("/api/models/%d", id), map[string]any{}), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "PATCH", "/api/models/9999", map[string]any{"display_name": "x"}), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "GET", "/api/models/9999", nil), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "GET", "/api/models/abc", nil), http.StatusNotFound, "not_found")
}

func TestPrintedPutDelete(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/Dragon/dragon.stl")
	e.addLibrary(t, "prints")
	e.scan(t)
	id := e.modelID(t, "Dragon")
	url := fmt.Sprintf("/api/models/%d/printed", id)

	before := time.Now().Add(-time.Second)
	wantStatus(t, e.do(t, "PUT", url, nil), http.StatusNoContent, "")
	pb := e.detail(t, id).PrintedBy
	if len(pb) != 1 || pb[0].User != "testadmin" || pb[0].PrintedAt.Before(before) {
		t.Fatalf("printed_by now %+v", pb)
	}

	wantStatus(t, e.do(t, "PUT", url, map[string]string{"printed_at": "2025-11-20T10:00:00Z"}), http.StatusNoContent, "")
	pb = e.detail(t, id).PrintedBy
	if len(pb) != 1 || !pb[0].PrintedAt.Equal(time.Date(2025, 11, 20, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("printed_by dated %+v", pb)
	}
	if !rawHasKey(t, e.do(t, "GET", fmt.Sprintf("/api/models/%d", id), nil).Body.Bytes(), "printed_by",
		`[{"user":"testadmin","printed_at":"2025-11-20T10:00:00Z"}]`) {
		t.Fatal("printed_by JSON shape")
	}

	wantStatus(t, e.do(t, "PUT", url, map[string]string{"printed_at": "yesterday"}), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "PUT", url, `{"printed_at":"2025-11-20T10:00:00Z"}`, "Content-Type", "text/plain"),
		http.StatusUnsupportedMediaType, "unsupported_media_type")
	wantStatus(t, e.do(t, "PUT", "/api/models/9999/printed", nil), http.StatusNotFound, "not_found")

	wantStatus(t, e.do(t, "DELETE", url, nil), http.StatusNoContent, "")
	if pb := e.detail(t, id).PrintedBy; len(pb) != 0 || pb == nil {
		t.Fatalf("printed_by after delete %#v", pb)
	}
}

func TestTagsPut(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/Dragon/dragon.stl", "prints/Benchy/benchy.stl")
	e.addLibrary(t, "prints")
	e.scan(t)
	id := e.modelID(t, "Dragon")
	url := fmt.Sprintf("/api/models/%d/tags", id)

	rec := e.do(t, "PUT", url, []string{"Gift", " articulated ", "gift", ""})
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[map[string][]string](t, rec)["tags"]; !reflect.DeepEqual(got, []string{"Gift", "articulated"}) {
		t.Fatalf("tags %v", got)
	}
	if got := e.detail(t, id).Tags; !reflect.DeepEqual(got, []string{"articulated", "Gift"}) {
		t.Fatalf("detail tags %v", got)
	}
	tags := decode[tagsJSON](t, e.do(t, "GET", "/api/tags", nil))
	if len(tags.Tags) != 2 || tags.Tags[0].Name != "articulated" || tags.Tags[0].Count != 1 {
		t.Fatalf("GET /api/tags %+v", tags)
	}

	rec = e.do(t, "PUT", url, []string{})
	if got := decode[map[string][]string](t, rec)["tags"]; got == nil || len(got) != 0 {
		t.Fatalf("cleared tags %#v", got)
	}
	wantStatus(t, e.do(t, "PUT", url, map[string]string{"a": "b"}), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "PUT", url, []string{string(make([]byte, 101))}), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "PUT", url, []string{"bad\x00tag"}), http.StatusBadRequest, "bad_request")
	tooMany := make([]string, 201)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("t%d", i)
	}
	wantStatus(t, e.do(t, "PUT", url, tooMany), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "PUT", "/api/models/9999/tags", []string{"a"}), http.StatusNotFound, "not_found")
}

func TestFoldersTree(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/parent1/Dragon/dragon.stl", "prints/parent1/sub/Benchy/benchy.stl")
	lib := e.addLibrary(t, "prints")
	e.scan(t)
	rec := e.do(t, "GET", "/api/folders", nil)
	wantStatus(t, rec, http.StatusOK, "")
	f := decode[struct {
		Folders []folderJSON `json:"folders"`
	}](t, rec).Folders
	if len(f) != 1 || f[0].LibraryID != lib || f[0].Count != 2 || len(f[0].Children) != 1 ||
		f[0].Children[0].Path != "parent1" || f[0].Children[0].Count != 2 || f[0].Children[0].Children[0].Path != "parent1/sub" {
		t.Fatalf("folders %+v", f)
	}
}

type tagsJSON struct {
	Tags []struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	} `json:"tags"`
}

type folderJSON struct {
	LibraryID int64        `json:"library_id"`
	Path      string       `json:"path"`
	Count     int          `json:"count"`
	Children  []folderJSON `json:"children"`
}

// rawHasKey reports whether the JSON object body has key, not null, and,
// when want is not "", with exactly that raw value.
func rawHasKey(t *testing.T, body []byte, key, want string) bool {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	v, ok := m[key]
	if !ok || string(v) == "null" {
		return false
	}
	return want == "" || string(v) == want
}

type missingJSON struct {
	Items []struct {
		Model        summaryJSON `json:"model"`
		MissingSince time.Time   `json:"missing_since"`
		Suggestion   *struct {
			Model   summaryJSON `json:"model"`
			Score   float64     `json:"score"`
			Matched int         `json:"matched"`
			Total   int         `json:"total"`
		} `json:"suggestion"`
	} `json:"items"`
}

func TestMissingMigrateEndpoint(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/Dragon v2/dragon.stl", "prints/Dragon v2/wing.stl", "prints/Old Benchy/benchy.stl")
	e.addLibrary(t, "prints")
	e.scan(t)
	old := e.modelID(t, "Dragon v2")
	benchy := e.modelID(t, "Old Benchy")
	wantStatus(t, e.do(t, "PUT", fmt.Sprintf("/api/models/%d/tags", old), []string{"gift"}), http.StatusOK, "")
	wantStatus(t, e.do(t, "PUT", fmt.Sprintf("/api/models/%d/printed", old), map[string]string{"printed_at": "2025-11-20T00:00:00Z"}), http.StatusNoContent, "")

	if err := os.Rename(filepath.Join(e.base, "prints/Dragon v2"), filepath.Join(e.base, "prints/Articulated Dragon")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(e.base, "prints/Old Benchy")); err != nil {
		t.Fatal(err)
	}
	e.scan(t)
	target := e.modelID(t, "Articulated Dragon")

	rec := e.do(t, "GET", "/api/missing", nil)
	wantStatus(t, rec, http.StatusOK, "")
	items := decode[missingJSON](t, rec).Items
	if len(items) != 2 {
		t.Fatalf("missing %+v", items)
	}
	byID := map[int64]int{}
	for i, it := range items {
		byID[it.Model.ID] = i
		if it.Model.Status != "missing" || it.MissingSince.IsZero() {
			t.Fatalf("item %+v", it)
		}
	}
	s := items[byID[old]].Suggestion
	if s == nil || s.Model.ID != target || s.Score != 1 || s.Matched != 2 || s.Total != 2 {
		t.Fatalf("suggestion %+v", s)
	}
	if items[byID[benchy]].Suggestion != nil {
		t.Fatalf("benchy suggestion %+v", items[byID[benchy]].Suggestion)
	}
	if !rawHasKey(t, rec.Body.Bytes(), "items", "") {
		t.Fatal("items key")
	}

	url := fmt.Sprintf("/api/missing/%d/migrate", old)
	wantStatus(t, e.do(t, "POST", url, map[string]int64{"target_model_id": 9999}), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "POST", fmt.Sprintf("/api/missing/%d/migrate", target), map[string]int64{"target_model_id": old}),
		http.StatusConflict, "conflict")
	wantStatus(t, e.do(t, "POST", url, map[string]int64{"target_model_id": target}), http.StatusNoContent, "")
	d := e.detail(t, target)
	if !reflect.DeepEqual(d.Tags, []string{"gift"}) || len(d.PrintedBy) != 1 ||
		!d.PrintedBy[0].PrintedAt.Equal(time.Date(2025, 11, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("migrated %+v", d)
	}
	wantStatus(t, e.do(t, "GET", fmt.Sprintf("/api/models/%d", old), nil), http.StatusNotFound, "not_found")

	wantStatus(t, e.do(t, "DELETE", fmt.Sprintf("/api/missing/%d", target), nil), http.StatusConflict, "conflict")
	wantStatus(t, e.do(t, "DELETE", fmt.Sprintf("/api/missing/%d", benchy), nil), http.StatusNoContent, "")
	if items := decode[missingJSON](t, e.do(t, "GET", "/api/missing", nil)).Items; len(items) != 0 {
		t.Fatalf("missing after delete %+v", items)
	}
}

func TestMissingDismissEndpoint(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/Dragon v2/dragon.stl")
	e.addLibrary(t, "prints")
	e.scan(t)
	old := e.modelID(t, "Dragon v2")
	if err := os.Rename(filepath.Join(e.base, "prints/Dragon v2"), filepath.Join(e.base, "prints/Dragon v3")); err != nil {
		t.Fatal(err)
	}
	e.scan(t)
	target := e.modelID(t, "Dragon v3")

	url := fmt.Sprintf("/api/missing/%d/dismiss", old)
	wantStatus(t, e.do(t, "POST", url, map[string]int64{"candidate_model_id": 9999}), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "POST", url, map[string]int64{"candidate_model_id": target}), http.StatusNoContent, "")
	items := decode[missingJSON](t, e.do(t, "GET", "/api/missing", nil)).Items
	if len(items) != 1 || items[0].Suggestion != nil {
		t.Fatalf("after dismiss %+v", items)
	}
	if !rawHasKey(t, e.do(t, "GET", "/api/missing", nil).Body.Bytes(), "items", "") {
		t.Fatal("items key")
	}
}

func TestCatalogueMutationsCallCan(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/Dragon/dragon.stl")
	e.addLibrary(t, "prints")
	e.scan(t)
	id := e.modelID(t, "Dragon")

	orig := auth.Can
	t.Cleanup(func() { auth.Can = orig })
	var got []auth.Action
	auth.Can = func(_ auth.User, a auth.Action, _ any) bool {
		got = append(got, a)
		return false
	}
	cases := []struct {
		method, path string
		body         any
		action       auth.Action
	}{
		{"PATCH", fmt.Sprintf("/api/models/%d", id), map[string]any{"display_name": "x"}, auth.ModelWrite},
		{"PUT", fmt.Sprintf("/api/models/%d/printed", id), nil, auth.PrintedWrite},
		{"DELETE", fmt.Sprintf("/api/models/%d/printed", id), nil, auth.PrintedWrite},
		{"PUT", fmt.Sprintf("/api/models/%d/tags", id), []string{"a"}, auth.TagsWrite},
		{"POST", fmt.Sprintf("/api/missing/%d/migrate", id), map[string]int64{"target_model_id": id}, auth.MissingWrite},
		{"POST", fmt.Sprintf("/api/missing/%d/dismiss", id), map[string]int64{"candidate_model_id": id}, auth.MissingWrite},
		{"DELETE", fmt.Sprintf("/api/missing/%d", id), nil, auth.MissingWrite},
	}
	for _, c := range cases {
		got = nil
		wantStatus(t, e.do(t, c.method, c.path, c.body), http.StatusForbidden, "forbidden")
		if len(got) != 1 || got[0] != c.action {
			t.Fatalf("%s %s: Can actions %v, want [%s]", c.method, c.path, got, c.action)
		}
	}
	auth.Can = orig
	if d := e.detail(t, id); d.DisplayName != nil || len(d.Tags) != 0 || len(d.PrintedBy) != 0 {
		t.Fatalf("denied mutations changed data: %+v", d)
	}
}

func TestCatalogueNeedsDB(t *testing.T) {
	h := NewServer(Deps{Boot: testBoot(t.TempDir()), DBReady: func() bool { return false }, Log: discardLog()})
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/models"}, {"GET", "/api/models/1"}, {"PATCH", "/api/models/1"},
		{"PUT", "/api/models/1/printed"}, {"DELETE", "/api/models/1/printed"}, {"PUT", "/api/models/1/tags"},
		{"GET", "/api/models/1/download"}, {"GET", "/api/files/1"}, {"GET", "/api/files/1/thumb"},
		{"GET", "/api/folders"}, {"GET", "/api/tags"}, {"GET", "/api/missing"},
		{"POST", "/api/missing/1/migrate"}, {"POST", "/api/missing/1/dismiss"}, {"DELETE", "/api/missing/1"},
	} {
		rec := do(t, h, c.method, c.path, nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: %d", c.method, c.path, rec.Code)
		}
	}
}

func TestPutCover(t *testing.T) {
	e := newEnv(t, nil)
	for _, rel := range []string{"Dragon/a.png", "Dragon/cover.png", "Dragon/clip.mp4", "Dragon/d.stl", "Other/o.png", "Other/o.stl"} {
		e.writeFile(t, "prints/"+rel, []byte(rel))
	}
	e.addLibrary(t, "prints")
	e.scan(t)
	id := e.modelID(t, "Dragon")
	a := e.fileID(t, "Dragon", "a.png")
	url := fmt.Sprintf("/api/models/%d/cover", id)

	wantStatus(t, e.do(t, "PUT", url, map[string]any{"file_id": a}), http.StatusNoContent, "")
	if got := e.detail(t, id).CoverFileID; got == nil || *got != a {
		t.Fatalf("cover_file_id = %v, want %d", got, a)
	}
	e.scan(t)
	if got := e.detail(t, id).CoverFileID; got == nil || *got != a {
		t.Fatalf("after rescan cover_file_id = %v, want %d", got, a)
	}

	for name, body := range map[string]any{
		"video":       map[string]any{"file_id": e.fileID(t, "Dragon", "clip.mp4")},
		"stl":         map[string]any{"file_id": e.fileID(t, "Dragon", "d.stl")},
		"other model": map[string]any{"file_id": e.fileID(t, "Other", "o.png")},
		"missing id":  map[string]any{},
		"not object":  "a.png",
	} {
		wantStatus(t, e.do(t, "PUT", url, body), http.StatusBadRequest, "bad_request")
		_ = name
	}
	wantStatus(t, e.do(t, "PUT", "/api/models/9999/cover", map[string]any{"file_id": a}), http.StatusNotFound, "not_found")
}

func TestListPrintedByMe(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/Dragon/dragon.stl", "prints/Benchy/benchy.stl")
	e.addLibrary(t, "prints")
	e.scan(t)
	dragon, benchy := e.modelID(t, "Dragon"), e.modelID(t, "Benchy")
	bob := e.login(t, "bob", false)
	wantStatus(t, e.do(t, "PUT", fmt.Sprintf("/api/models/%d/printed", dragon), nil), http.StatusNoContent, "")
	wantStatus(t, e.doAs(t, bob, "PUT", fmt.Sprintf("/api/models/%d/printed", benchy), nil), http.StatusNoContent, "")

	ids := func(cookie, query string) []int64 {
		rec := e.doAs(t, cookie, "GET", "/api/models?"+query, nil)
		wantStatus(t, rec, http.StatusOK, "")
		var out []int64
		for _, it := range decode[listJSON](t, rec).Items {
			out = append(out, it.ID)
		}
		return out
	}
	admin := e.cookie
	if got := ids(admin, "printed=true&printed_by=me"); !reflect.DeepEqual(got, []int64{dragon}) {
		t.Errorf("admin printed by me = %v", got)
	}
	if got := ids(admin, "printed=false&printed_by=me"); !reflect.DeepEqual(got, []int64{benchy}) {
		t.Errorf("admin not printed by me = %v", got)
	}
	if got := ids(bob, "printed=true&printed_by=me"); !reflect.DeepEqual(got, []int64{benchy}) {
		t.Errorf("bob printed by me = %v", got)
	}
	if got := ids(bob, "printed_by=me"); len(got) != 2 {
		t.Errorf("printed_by without printed = %v, want both models", got)
	}
	wantStatus(t, e.do(t, "GET", "/api/models?printed=true&printed_by=you", nil), http.StatusBadRequest, "bad_request")
}

func TestListPrintedByMeAnon401(t *testing.T) {
	e := newEnv(t, nil)
	wantStatus(t, e.doAnon(t, "GET", "/api/models?printed=true&printed_by=me", nil), http.StatusUnauthorized, "unauthenticated")
	wantStatus(t, e.doAnon(t, "GET", "/api/models?printed=true", nil), http.StatusOK, "")
}
