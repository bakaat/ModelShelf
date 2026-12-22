package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"modelshelf/api/internal/auth"
)

type healthJSON struct {
	Status         string `json:"status"`
	DB             bool   `json:"db"`
	SetupCompleted bool   `json:"setup_completed"`
	Upgrade        bool   `json:"upgrade"`
	PreviewMaxMB   int    `json:"preview_max_mb"`
	Version        string `json:"version"`
}

// settingsJSON decodes the settings response (scan_interval stays a string).
type settingsJSON struct {
	Values struct {
		ScanWorkers  int `json:"scan_workers"`
		PreviewMaxMB int `json:"preview_max_mb"`
	} `json:"values"`
	Locked   map[string]bool `json:"locked"`
	Database struct {
		Host string `json:"host"`
		Name string `json:"name"`
	} `json:"database"`
	MountBase string `json:"mount_base"`
}

func TestHealthDBDown(t *testing.T) {
	h := NewServer(Deps{Boot: testBoot(t.TempDir()), DBReady: func() bool { return false }, Log: discardLog()})
	rec := do(t, h, "GET", "/api/health", nil)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[healthJSON](t, rec)
	want := healthJSON{Status: "db_unavailable", DB: false, SetupCompleted: false, PreviewMaxMB: 150, Version: "dev"}
	if got != want {
		t.Fatalf("health %+v, want %+v", got, want)
	}
	// Endpoints that need the database answer 503 instead of touching it.
	for _, p := range []string{"/api/setup", "/api/settings", "/api/libraries", "/api/mounts", "/api/scan/status"} {
		wantStatus(t, do(t, h, "GET", p, nil), http.StatusServiceUnavailable, "db_unavailable")
	}
}

func TestHealthDBUp(t *testing.T) {
	e := newEnv(t, map[string]string{"PREVIEW_MAX_MB": "80"})
	got := decode[healthJSON](t, e.do(t, "GET", "/api/health", nil))
	want := healthJSON{Status: "ok", DB: true, SetupCompleted: false, PreviewMaxMB: 80, Version: "dev"}
	if got != want {
		t.Fatalf("health %+v, want %+v", got, want)
	}
}

func TestSetupFlow(t *testing.T) {
	e := newEnv(t, nil)
	e.clearOwner(t)
	e.mkdirs(t, "prints/minis", "other")
	owner := map[string]any{"username": "boss", "pin": "4321"}
	type completed struct {
		Completed bool `json:"completed"`
	}
	if got := decode[completed](t, e.doAnon(t, "GET", "/api/setup", nil)); got.Completed {
		t.Fatal("completed before setup")
	}

	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{"settings": map[string]any{}, "libraries": []any{}, "owner": owner}),
		http.StatusBadRequest, "bad_request")

	// Everything is validated before anything is written.
	libs := []map[string]string{{"path": "prints", "label": "Prints"}}
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{
		"settings": map[string]any{"scan_workers": 99}, "libraries": libs, "owner": owner,
	}), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{
		"settings":  map[string]any{"scan_workers": 4},
		"libraries": []map[string]string{{"path": "prints"}, {"path": "prints/minis"}}, "owner": owner,
	}), http.StatusConflict, "conflict")
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{
		"settings":  map[string]any{"scan_workers": 4},
		"libraries": []map[string]string{{"path": "prints"}, {"path": "missing"}}, "owner": owner,
	}), http.StatusBadRequest, "bad_request")
	if n := len(decode[librariesJSON](t, e.do(t, "GET", "/api/libraries", nil)).Libraries); n != 0 {
		t.Fatalf("%d libraries written by rejected setup", n)
	}
	if got := decode[settingsJSON](t, e.doAnon(t, "GET", "/api/settings", nil)); got.Values.ScanWorkers != 2 {
		t.Fatalf("settings written by rejected setup: %+v", got.Values)
	}

	rec := e.doAnon(t, "POST", "/api/setup", map[string]any{
		"settings": map[string]any{"scan_workers": 4}, "libraries": libs, "owner": owner,
	})
	wantStatus(t, rec, http.StatusCreated, "")
	if !decode[completed](t, rec).Completed {
		t.Fatalf("POST setup body %s", rec.Body.String())
	}
	if got := decode[completed](t, e.doAnon(t, "GET", "/api/setup", nil)); !got.Completed {
		t.Fatal("not completed after setup")
	}
	if got := decode[settingsJSON](t, e.do(t, "GET", "/api/settings", nil)); got.Values.ScanWorkers != 4 {
		t.Fatalf("settings not saved: %+v", got.Values)
	}
	got := decode[librariesJSON](t, e.do(t, "GET", "/api/libraries", nil)).Libraries
	if len(got) != 1 || got[0].RelPath != "prints" || got[0].Label != "Prints" || got[0].Path != filepath.Join(e.base, "prints") {
		t.Fatalf("libraries %+v", got)
	}
	if st := decode[scanStatusJSON](t, e.do(t, "GET", "/api/scan/status", nil)); st.ScanRecord == nil {
		t.Fatal("setup did not start a scan")
	}

	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{"libraries": libs, "owner": owner}), http.StatusConflict, "conflict")
}

func TestLibrariesTotalSize(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	lib, err := e.d.Store.AddLibrary(ctx, filepath.Join(e.base, "prints"), "Prints")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into models (root_id, rel_path, dir_name, total_size)
		values ($1, 'dragon', 'dragon', 2048)`, lib.ID); err != nil {
		t.Fatal(err)
	}
	rec := e.do(t, "GET", "/api/libraries", nil)
	wantStatus(t, rec, http.StatusOK, "")
	if body := rec.Body.String(); !strings.Contains(body, `"total_size":2048`) {
		t.Fatalf("no total_size in %s", body)
	}
}

func TestSettingsNeverLeaksPassword(t *testing.T) {
	e := newEnv(t, nil)
	for _, p := range []string{"/api/settings", "/api/health", "/api/setup"} {
		if body := e.do(t, "GET", p, nil).Body.String(); strings.Contains(body, "s3cret") {
			t.Fatalf("%s leaks the password: %s", p, body)
		}
	}
	got := decode[settingsJSON](t, e.do(t, "GET", "/api/settings", nil))
	if got.Database.Host != "dbhost" || got.Database.Name != "modelshelf" || got.MountBase != e.base {
		t.Fatalf("settings %+v", got)
	}
}

func TestSettingsLocked(t *testing.T) {
	e := newEnv(t, map[string]string{"SCAN_WORKERS": "3"})
	got := decode[settingsJSON](t, e.do(t, "GET", "/api/settings", nil))
	if !got.Locked["scan_workers"] || got.Values.ScanWorkers != 3 {
		t.Fatalf("settings %+v", got)
	}
	wantStatus(t, e.do(t, "PUT", "/api/settings", map[string]any{"scan_workers": 4}), http.StatusConflict, "locked")
	wantStatus(t, e.do(t, "PUT", "/api/settings", map[string]any{"preview_max_mb": 0}), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "PUT", "/api/settings", "{not json"), http.StatusBadRequest, "bad_request")

	rec := e.do(t, "PUT", "/api/settings", map[string]any{"preview_max_mb": 80})
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[settingsJSON](t, rec); got.Values.PreviewMaxMB != 80 || got.Database.Host != "dbhost" {
		t.Fatalf("PUT response %+v", got)
	}
}

func TestMountsConfined(t *testing.T) {
	e := newEnv(t, nil)
	e.mkdirs(t, "prints/minis", "prints/terrain", "nas2", ".hidden")
	e.writeFiles(t, "readme.txt", "prints/cover.png")

	got := decode[mountsResponse](t, e.do(t, "GET", "/api/mounts", nil))
	if got.Path != "" || fmt.Sprint(got.Dirs) != "[{nas2 nas2 false false} {prints prints false false}]" {
		t.Fatalf("root listing %+v", got)
	}
	for _, p := range []string{"../", "..", "/etc", "prints/../../x"} {
		wantStatus(t, e.do(t, "GET", "/api/mounts?path="+p, nil), http.StatusBadRequest, "bad_request")
	}
	wantStatus(t, e.do(t, "GET", "/api/mounts?path=nope", nil), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "GET", "/api/mounts?path=readme.txt", nil), http.StatusNotFound, "not_found")

	e.addLibrary(t, "prints")
	got = decode[mountsResponse](t, e.do(t, "GET", "/api/mounts", nil))
	if fmt.Sprint(got.Dirs) != "[{nas2 nas2 false false} {prints prints true false}]" {
		t.Fatalf("root listing with library %+v", got)
	}
	got = decode[mountsResponse](t, e.do(t, "GET", "/api/mounts?path=prints/", nil))
	if got.Path != "prints" || fmt.Sprint(got.Dirs) != "[{minis prints/minis false true} {terrain prints/terrain false true}]" {
		t.Fatalf("prints listing %+v", got)
	}
	if strings.Contains(e.do(t, "GET", "/api/mounts", nil).Body.String(), "inside_library") {
		t.Fatal("inside_library should be omitted when false")
	}
}

func TestLibraryOverlap409(t *testing.T) {
	e := newEnv(t, nil)
	e.mkdirs(t, "prints/minis", "nas2")
	rec := e.do(t, "POST", "/api/libraries", map[string]string{"path": "prints", "label": "Prints"})
	wantStatus(t, rec, http.StatusCreated, "")
	lib := decode[libraryJSON](t, rec)
	if lib.Path != filepath.Join(e.base, "prints") || lib.RelPath != "prints" || lib.Label != "Prints" || lib.State != "active" {
		t.Fatalf("library %+v", lib)
	}

	for _, p := range []string{"prints/minis", "prints", "."} {
		rec = e.do(t, "POST", "/api/libraries", map[string]string{"path": p})
		wantStatus(t, rec, http.StatusConflict, "conflict")
		if ov := decode[overlapBody](t, rec).Overlaps; ov == nil || ov.ID != lib.ID || ov.Label != "Prints" {
			t.Fatalf("%s: overlap body %s", p, rec.Body.String())
		}
	}

	wantStatus(t, e.do(t, "POST", "/api/libraries", map[string]string{"path": "../x"}), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "POST", "/api/libraries", map[string]string{"path": ""}), http.StatusBadRequest, "bad_request")
	rec = e.do(t, "POST", "/api/libraries", map[string]string{"path": "nope"})
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if msg := decode[errorBody](t, rec).Error.Message; msg != "Folder not found under the mount base" {
		t.Fatalf("message %q", msg)
	}

	// Rename, remove, re-add keeps the id.
	rec = e.do(t, "PATCH", fmt.Sprintf("/api/libraries/%d", lib.ID), map[string]string{"label": "Shelf"})
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[libraryJSON](t, rec); got.Label != "Shelf" {
		t.Fatalf("renamed %+v", got)
	}
	wantStatus(t, e.do(t, "PATCH", "/api/libraries/999", map[string]string{"label": "x"}), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "POST", fmt.Sprintf("/api/libraries/%d/remove", lib.ID), nil), http.StatusNoContent, "")
	wantStatus(t, e.do(t, "POST", "/api/libraries/999/remove", nil), http.StatusNotFound, "not_found")
	libs := decode[librariesJSON](t, e.do(t, "GET", "/api/libraries", nil)).Libraries
	if len(libs) != 1 || libs[0].State != "removed" || libs[0].RemovedAt == nil {
		t.Fatalf("after remove %+v", libs)
	}
	if id := e.addLibrary(t, "prints"); id != lib.ID {
		t.Fatalf("re-add id %d, want %d", id, lib.ID)
	}
}

func TestDeleteDataNeedsConfirm(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/Dragon/dragon.stl", "prints/Knight/knight.stl")
	id := e.addLibrary(t, "prints")
	if _, err := e.d.Runner.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("/api/libraries/%d?delete_data=true", id)

	rec := e.do(t, "DELETE", url, nil)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	type countsBody struct {
		Counts struct {
			Models   int `json:"models"`
			TagLinks int `json:"tag_links"`
			Prints   int `json:"prints"`
		} `json:"counts"`
	}
	if c := decode[countsBody](t, rec).Counts; c.Models != 2 || c.TagLinks != 0 || c.Prints != 0 {
		t.Fatalf("counts %+v; body %s", c, rec.Body.String())
	}
	wantStatus(t, e.do(t, "DELETE", url+"&confirm=3", nil), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "DELETE", fmt.Sprintf("/api/libraries/%d?confirm=2", id), nil), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.do(t, "DELETE", "/api/libraries/999?delete_data=true&confirm=0", nil), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "DELETE", url+"&confirm=2", nil), http.StatusNoContent, "")
	if libs := decode[librariesJSON](t, e.do(t, "GET", "/api/libraries", nil)).Libraries; len(libs) != 0 {
		t.Fatalf("library still listed: %+v", libs)
	}
}

func TestScanEndpointConflict(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFiles(t, "prints/Dragon/dragon.stl")
	id := e.addLibrary(t, "prints")
	ctx := context.Background()

	conn, err := e.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `select pg_advisory_lock($1)`, e.d.Runner.LockKey); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.do(t, "POST", "/api/scan", nil), http.StatusConflict, "conflict")
	wantStatus(t, e.do(t, "POST", fmt.Sprintf("/api/libraries/%d/scan", id), nil), http.StatusConflict, "conflict")
	if st := decode[scanStatusJSON](t, e.do(t, "GET", "/api/scan/status", nil)); !st.Running || st.ScanRecord != nil {
		t.Fatalf("status while locked %+v", st)
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_unlock($1)`, e.d.Runner.LockKey); err != nil {
		t.Fatal(err)
	}

	rec := e.do(t, "POST", fmt.Sprintf("/api/libraries/%d/scan", id), nil)
	wantStatus(t, rec, http.StatusAccepted, "")
	scanID := decode[struct {
		ScanID int64 `json:"scan_id"`
	}](t, rec).ScanID
	if scanID <= 0 {
		t.Fatalf("scan_id %d", scanID)
	}
	st := decode[scanStatusJSON](t, e.do(t, "GET", "/api/scan/status", nil))
	if st.ScanRecord == nil || st.ID != scanID {
		t.Fatalf("status %+v, want scan %d", st, scanID)
	}
	wantStatus(t, e.do(t, "POST", "/api/libraries/999/scan", nil), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "POST", fmt.Sprintf("/api/libraries/%d/remove", id), nil), http.StatusNoContent, "")
	wantStatus(t, e.do(t, "POST", fmt.Sprintf("/api/libraries/%d/scan", id), nil), http.StatusNotFound, "not_found")
}

func TestCORSBootstrap(t *testing.T) {
	e := newEnv(t, nil)
	acao := func(origin string) string {
		return e.do(t, "GET", "/api/health", nil, "Origin", origin).Header().Get("Access-Control-Allow-Origin")
	}
	if got := acao("https://anything.example"); got != "https://anything.example" {
		t.Fatalf("bootstrap ACAO %q", got)
	}
	// Stored as entered; compared case-insensitively.
	wantStatus(t, e.do(t, "PUT", "/api/settings", map[string]any{"cors_origins": []string{"https://Models.LAN"}}), http.StatusOK, "")
	if got := acao("https://models.lan"); got != "https://models.lan" {
		t.Fatalf("allowed origin ACAO %q", got)
	}
	if got := acao("https://evil.example"); got != "" {
		t.Fatalf("other origin ACAO %q", got)
	}
	if got := e.do(t, "GET", "/api/health", nil).Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("no-origin ACAO %q", got)
	}

	rec := e.do(t, "OPTIONS", "/api/settings", nil, "Origin", "https://models.lan", "Access-Control-Request-Method", "PUT")
	wantStatus(t, rec, http.StatusNoContent, "")
	h := rec.Header()
	if h.Get("Access-Control-Allow-Origin") != "https://models.lan" ||
		h.Get("Access-Control-Allow-Methods") != "GET, POST, PUT, PATCH, DELETE, OPTIONS" ||
		h.Get("Access-Control-Allow-Headers") != "Content-Type" || h.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight headers %v", h)
	}
	rec = e.do(t, "OPTIONS", "/api/settings", nil, "Origin", "https://evil.example", "Access-Control-Request-Method", "PUT")
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("disallowed preflight %d %v", rec.Code, rec.Header())
	}
}

func TestCORSEnvOrigins(t *testing.T) {
	e := newEnv(t, map[string]string{"CORS_ORIGINS": "https://env.lan"})
	if got := e.do(t, "GET", "/api/health", nil, "Origin", "https://other.lan").Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("ACAO %q with env origins set", got)
	}
}

func TestMutationsCallCan(t *testing.T) {
	e := newEnv(t, nil)
	e.mkdirs(t, "prints")
	id := e.addLibrary(t, "prints")

	orig := auth.Can
	t.Cleanup(func() { auth.Can = orig })
	var got []auth.Action
	auth.Can = func(u auth.User, a auth.Action, _ any) bool {
		if u.Username != "testadmin" {
			t.Errorf("Can called with user %+v", u)
		}
		got = append(got, a)
		return false
	}
	cases := []struct {
		method, path string
		body         any
		action       auth.Action
	}{
		{"PUT", "/api/settings", map[string]any{"scan_workers": 3}, auth.SettingsWrite},
		{"POST", "/api/libraries", map[string]string{"path": "prints"}, auth.LibraryWrite},
		{"PATCH", fmt.Sprintf("/api/libraries/%d", id), map[string]string{"label": "x"}, auth.LibraryWrite},
		{"POST", fmt.Sprintf("/api/libraries/%d/remove", id), nil, auth.LibraryWrite},
		{"DELETE", fmt.Sprintf("/api/libraries/%d?delete_data=true&confirm=0", id), nil, auth.LibraryWrite},
		{"POST", "/api/scan", nil, auth.ScanStart},
		{"POST", fmt.Sprintf("/api/libraries/%d/scan", id), nil, auth.ScanStart},
	}
	for _, c := range cases {
		got = nil
		wantStatus(t, e.do(t, c.method, c.path, c.body), http.StatusForbidden, "forbidden")
		if len(got) != 1 || got[0] != c.action {
			t.Fatalf("%s %s: Can actions %v, want [%s]", c.method, c.path, got, c.action)
		}
	}
	auth.Can = orig
	libs := decode[librariesJSON](t, e.do(t, "GET", "/api/libraries", nil)).Libraries
	if len(libs) != 1 || libs[0].Label != "" || libs[0].State != "active" {
		t.Fatalf("denied mutations changed data: %+v", libs)
	}
}

func TestRecoverReturns500(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	h := withMiddleware(mux, &server{Deps: Deps{Log: discardLog()}, origins: &originCache{}})
	wantStatus(t, do(t, h, "GET", "/boom", nil), http.StatusInternalServerError, "internal")
}

func TestQueryInt(t *testing.T) {
	cases := []struct {
		q    string
		want int
		ok   bool
	}{
		{"", 1, true}, {"page=3", 3, true}, {"page=0", 1, true}, {"page=500", 100, true},
		{"page=x", 0, false}, {"page=1.5", 0, false},
	}
	for _, c := range cases {
		r, _ := http.NewRequest("GET", "/?"+c.q, nil)
		got, err := queryInt(r, "page", 1, 1, 100)
		if (err == nil) != c.ok || (c.ok && got != c.want) {
			t.Errorf("%q: got %d, %v", c.q, got, err)
		}
	}
}

// completeSetup marks setup completed directly in the store.
func (e *testEnv) completeSetup(t *testing.T) {
	t.Helper()
	if err := e.d.Settings.MarkSetupCompleted(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestCrossOriginWriteBlocked(t *testing.T) {
	e := newEnv(t, nil)
	e.mkdirs(t, "prints")
	id := e.addLibrary(t, "prints")
	e.completeSetup(t)
	wantStatus(t, e.do(t, "PUT", "/api/settings", map[string]any{"cors_origins": []string{"https://models.lan"}}), http.StatusOK, "")

	url := fmt.Sprintf("/api/libraries/%d/remove", id)
	rec := e.do(t, "POST", url, nil, "Origin", "https://evil.example")
	wantStatus(t, rec, http.StatusForbidden, "origin_not_allowed")
	if msg := decode[errorBody](t, rec).Error.Message; msg != "Origin not allowed. Add this address in Settings → Access, or set CORS_ORIGINS." {
		t.Fatalf("message %q", msg)
	}
	if rec.Header().Get("Vary") != "Origin" {
		t.Fatalf("Vary %q", rec.Header().Get("Vary"))
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("ACAO %q for an origin that may not read", got)
	}
	if libs := decode[librariesJSON](t, e.do(t, "GET", "/api/libraries", nil)).Libraries; libs[0].State != "active" {
		t.Fatalf("library changed by blocked request: %+v", libs[0])
	}
	wantStatus(t, e.do(t, "POST", url, nil, "Origin", "https://models.lan"), http.StatusNoContent, "")
}

// With nothing configured and setup done, an unknown origin is refused and,
// by R10, may not read the 403 either.
func TestCrossOriginWriteRefusalUnreadableAfterSetup(t *testing.T) {
	e := newEnv(t, nil)
	e.completeSetup(t)
	rec := e.do(t, "POST", "/api/scan", nil, "Origin", "https://nas.lan")
	wantStatus(t, rec, http.StatusForbidden, "origin_not_allowed")
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("ACAO %q", got)
	}
	if rec.Header().Get("Vary") != "Origin" {
		t.Fatalf("Vary %q", rec.Header().Get("Vary"))
	}
}

// Saved origins with a default port match the browser's Origin, which
// never carries one.
func TestCrossOriginWriteDefaultPortOrigin(t *testing.T) {
	e := newEnv(t, map[string]string{"CORS_ORIGINS": "https://models.lan:443,HTTP://Env.Lan:80"})
	e.completeSetup(t)
	wantStatus(t, e.do(t, "POST", "/api/scan", nil, "Origin", "https://models.lan"), http.StatusAccepted, "")
	rec := e.do(t, "GET", "/api/health", nil, "Origin", "http://env.lan")
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://env.lan" {
		t.Fatalf("ACAO %q", got)
	}
}

func TestCrossOriginWriteEnvOrigins(t *testing.T) {
	e := newEnv(t, map[string]string{"CORS_ORIGINS": "https://env.lan"})
	e.completeSetup(t)
	wantStatus(t, e.do(t, "POST", "/api/scan", nil, "Origin", "https://evil.example"), http.StatusForbidden, "origin_not_allowed")
	wantStatus(t, e.do(t, "POST", "/api/scan", nil, "Origin", "HTTPS://ENV.LAN"), http.StatusAccepted, "")
}

func TestSameHostWriteAllowed(t *testing.T) {
	e := newEnv(t, nil)
	e.completeSetup(t)
	// httptest requests have Host "example.com".
	for _, o := range []string{"http://example.com", "http://EXAMPLE.com:80", "https://example.com:443"} {
		rec := e.do(t, "PUT", "/api/settings", map[string]any{"scan_workers": 3}, "Origin", o)
		wantStatus(t, rec, http.StatusOK, "")
	}
	for _, o := range []string{"http://example.com:8080", "http://other.example", "null"} {
		wantStatus(t, e.do(t, "PUT", "/api/settings", map[string]any{"scan_workers": 3}, "Origin", o), http.StatusForbidden, "origin_not_allowed")
	}
	// Explicit port on both sides; default port only on the request side.
	h := e.h
	req := func(host, origin string) int {
		r := httptest.NewRequest("POST", "/api/scan", nil)
		r.Host = host
		r.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	if c := req("nas.lan:8080", "http://NAS.lan:8080"); c == http.StatusForbidden {
		t.Fatal("same host:port rejected")
	}
	if c := req("nas.lan", "https://nas.lan:443"); c == http.StatusForbidden {
		t.Fatal("same host with default port rejected")
	}
	if c := req("nas.lan:8080", "http://nas.lan"); c != http.StatusForbidden {
		t.Fatalf("different port allowed: %d", c)
	}
}

func TestBootstrapWriteAllowedBeforeSetup(t *testing.T) {
	e := newEnv(t, nil)
	e.clearOwner(t)
	e.mkdirs(t, "prints")
	rec := e.doAnon(t, "POST", "/api/setup", map[string]any{
		"libraries": []map[string]string{{"path": "prints"}}, "owner": map[string]any{"username": "boss", "pin": "4321"}},
		"Origin", "https://anything.example")
	wantStatus(t, rec, http.StatusCreated, "")
	wantStatus(t, e.do(t, "POST", "/api/scan", nil, "Origin", "https://anything.example"), http.StatusForbidden, "origin_not_allowed")
	// No Origin header (curl) still passes.
	if rec := e.do(t, "POST", "/api/scan", nil); rec.Code == http.StatusForbidden {
		t.Fatalf("no-origin request blocked: %s", rec.Body.String())
	}
}

func TestJSONContentTypeRequired(t *testing.T) {
	e := newEnv(t, nil)
	wantStatus(t, e.do(t, "PUT", "/api/settings", `{"scan_workers":3}`, "Content-Type", "text/plain"),
		http.StatusUnsupportedMediaType, "unsupported_media_type")
	wantStatus(t, e.do(t, "PUT", "/api/settings", `{"scan_workers":3}`, "Content-Type", ""),
		http.StatusUnsupportedMediaType, "unsupported_media_type")
	wantStatus(t, e.do(t, "PUT", "/api/settings", `{"scan_workers":3}`, "Content-Type", "application/json; charset=utf-8"),
		http.StatusOK, "")
}

func TestSetupRetryIdempotent(t *testing.T) {
	e := newEnv(t, nil)
	e.clearOwner(t)
	e.mkdirs(t, "prints", "nas2")
	// A first attempt that added the library but never marked setup completed.
	first, err := e.d.Store.AddLibrary(context.Background(), filepath.Join(e.base, "prints"), "Prints")
	if err != nil {
		t.Fatal(err)
	}
	rec := e.doAnon(t, "POST", "/api/setup", map[string]any{
		"libraries": []map[string]string{{"path": "prints", "label": "Prints"}, {"path": "nas2"}},
		"owner":     map[string]any{"username": "boss", "pin": "4321"},
	})
	wantStatus(t, rec, http.StatusCreated, "")
	libs := decode[librariesJSON](t, e.do(t, "GET", "/api/libraries", nil)).Libraries
	if len(libs) != 2 || libs[0].RelPath != "nas2" || libs[1].ID != first.ID {
		t.Fatalf("libraries %+v", libs)
	}
	// /api/libraries still rejects the same active path.
	wantStatus(t, e.do(t, "POST", "/api/libraries", map[string]string{"path": "prints"}), http.StatusConflict, "conflict")
}

func TestCrossOriginWriteDeniedWhileDBDown(t *testing.T) {
	h := NewServer(Deps{Boot: testBoot(t.TempDir()), DBReady: func() bool { return false }, Log: discardLog()})
	rec := do(t, h, "POST", "/api/scan", nil, "Origin", "https://evil.example")
	wantStatus(t, rec, http.StatusForbidden, "origin_not_allowed")
	// Same host still reaches the handler, which reports the database.
	wantStatus(t, do(t, h, "POST", "/api/scan", nil, "Origin", "http://example.com"), http.StatusServiceUnavailable, "db_unavailable")
}

// clearOwner returns the env to "no owner exists" (a fresh install or a 0.3
// database); the default admin stays a plain admin.
func (e *testEnv) clearOwner(t *testing.T) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `update users set is_owner = false`); err != nil {
		t.Fatal(err)
	}
}

func TestSetupCreatesOwnerAndLogsIn(t *testing.T) {
	e := newEnv(t, nil)
	e.clearOwner(t)
	e.mkdirs(t, "prints")
	rec := e.doAnon(t, "POST", "/api/setup", map[string]any{
		"libraries": []map[string]string{{"path": "prints"}},
		"owner":     map[string]any{"username": "Boss", "name": " The Boss ", "pin": "4321"},
	})
	wantStatus(t, rec, http.StatusCreated, "")
	var cookie string
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			cookie = c.Name + "=" + c.Value
		}
	}
	if cookie == "" {
		t.Fatal("no session cookie")
	}
	got := decode[struct {
		User *struct {
			ID      int64 `json:"id"`
			IsAdmin bool  `json:"is_admin"`
			IsOwner bool  `json:"is_owner"`
		} `json:"user"`
	}](t, e.doAs(t, cookie, "GET", "/api/session", nil))
	if got.User == nil || got.User.ID != 1 || !got.User.IsOwner || !got.User.IsAdmin {
		t.Fatalf("session user %+v", got.User)
	}
	var username, name string
	if err := e.pool.QueryRow(context.Background(), `select username::text, name from users where id = 1`).Scan(&username, &name); err != nil {
		t.Fatal(err)
	}
	if username != "Boss" || name != "The Boss" {
		t.Fatalf("row 1: %q %q", username, name)
	}
}

func TestSetupRequiresOwner(t *testing.T) {
	e := newEnv(t, nil)
	e.clearOwner(t)
	e.mkdirs(t, "prints")
	libs := []map[string]string{{"path": "prints"}}
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{"libraries": libs}), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{
		"libraries": libs, "owner": map[string]any{"username": "boss", "pin": "12"},
	}), http.StatusBadRequest, "bad_request")
	if done, _ := e.d.Settings.SetupCompleted(context.Background()); done {
		t.Fatal("setup completed without an owner")
	}
}

func TestSetupRefusedOnceOwnerExists(t *testing.T) {
	e := newEnv(t, nil) // testadmin is the owner
	e.mkdirs(t, "prints")
	e.completeSetup(t)
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{
		"libraries": []map[string]string{{"path": "prints"}},
		"owner":     map[string]any{"username": "boss", "pin": "4321"},
	}), http.StatusConflict, "conflict")
}

// A 0.3 database: setup completed, a library, prints and tags, only "Local".
func TestUpgradeMode(t *testing.T) {
	e := newEnv(t, nil)
	e.mkdirs(t, "prints")
	libID := e.addLibrary(t, "prints")
	e.completeSetup(t)
	e.clearOwner(t)
	ctx := context.Background()
	var modelID int64
	if err := e.pool.QueryRow(ctx, `insert into models (root_id, rel_path, dir_name) values ($1, 'a', 'a') returning id`, libID).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	count := func(q string) (n int) {
		t.Helper()
		if err := e.pool.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := e.pool.Exec(ctx, `insert into tags (name) values ('keep')`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into prints (model_id, user_id) values ($1, 1)`, modelID); err != nil {
		t.Fatal(err)
	}

	h := decode[healthJSON](t, e.doAnon(t, "GET", "/api/health", nil))
	if h.SetupCompleted || !h.Upgrade {
		t.Fatalf("health %+v", h)
	}
	wantStatus(t, e.doAnon(t, "GET", "/api/settings", nil), http.StatusOK, "")
	wantStatus(t, e.doAnon(t, "GET", "/api/mounts", nil), http.StatusOK, "")

	users, libs, tags, prints, models := count(`select count(*) from users`), count(`select count(*) from library_roots`),
		count(`select count(*) from tags`), count(`select count(*) from prints`), count(`select count(*) from models`)
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{
		"owner": map[string]any{"username": "boss", "pin": "4321"},
	}), http.StatusCreated, "")
	for _, c := range []struct {
		what string
		q    string
		want int
	}{
		{"users", `select count(*) from users`, users},
		{"libraries", `select count(*) from library_roots`, libs},
		{"tags", `select count(*) from tags`, tags},
		{"prints", `select count(*) from prints`, prints},
		{"models", `select count(*) from models`, models},
	} {
		if got := count(c.q); got != c.want {
			t.Fatalf("%s: %d, was %d", c.what, got, c.want)
		}
	}
	if n := count(`select count(*) from prints p join users u on u.id = p.user_id where u.id = 1 and u.is_owner and u.username = 'boss'`); n != 1 {
		t.Fatal("print does not belong to the owner")
	}
	if st := decode[scanStatusJSON](t, e.do(t, "GET", "/api/scan/status", nil)); st.ScanRecord != nil {
		t.Fatalf("upgrade without a new library started a scan: %+v", st.ScanRecord)
	}
	h = decode[healthJSON](t, e.doAnon(t, "GET", "/api/health", nil))
	if !h.SetupCompleted || h.Upgrade {
		t.Fatalf("health after upgrade %+v", h)
	}
}

func TestCORSBootstrapDuringUpgrade(t *testing.T) {
	e := newEnv(t, nil)
	e.mkdirs(t, "prints")
	e.addLibrary(t, "prints")
	e.completeSetup(t)
	e.clearOwner(t)
	body := map[string]any{"owner": map[string]any{"username": "boss", "pin": "4321"}}
	// Refused by the origin check would be 403 origin_not_allowed; a different status
	// means the check let the request through.
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", map[string]any{"owner": map[string]any{"username": "bad name", "pin": "4321"}},
		"Origin", "https://nas.lan"), http.StatusBadRequest, "bad_request")
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", body, "Origin", "https://nas.lan"), http.StatusCreated, "")
	wantStatus(t, e.doAnon(t, "POST", "/api/setup", body, "Origin", "https://nas.lan"), http.StatusForbidden, "origin_not_allowed")
}

func TestCORSCredentialsOnlyForConfiguredOrigins(t *testing.T) {
	e := newEnv(t, nil)
	creds := func(origin string) (string, string) {
		h := e.do(t, "GET", "/api/health", nil, "Origin", origin).Header()
		return h.Get("Access-Control-Allow-Origin"), h.Get("Access-Control-Allow-Credentials")
	}
	// Bootstrap (setup needed, nothing configured): any origin, with credentials,
	// because the browser client always sends them.
	if o, c := creds("https://anything.example"); o != "https://anything.example" || c != "true" {
		t.Fatalf("bootstrap ACAO %q credentials %q", o, c)
	}
	wantStatus(t, e.do(t, "PUT", "/api/settings", map[string]any{"cors_origins": []string{"https://models.lan"}}), http.StatusOK, "")
	if o, c := creds("https://models.lan"); o != "https://models.lan" || c != "true" {
		t.Fatalf("configured ACAO %q credentials %q", o, c)
	}
	if o, c := creds("https://evil.example"); o != "" || c != "" {
		t.Fatalf("other origin ACAO %q credentials %q", o, c)
	}
	if c := e.do(t, "GET", "/api/health", nil).Header().Get("Access-Control-Allow-Credentials"); c != "" {
		t.Fatalf("no-origin credentials %q", c)
	}
}

func TestCORSBootstrapPreflightAllowsCredentials(t *testing.T) {
	e := newEnv(t, nil)
	rec := e.doAnon(t, "OPTIONS", "/api/setup", nil, "Origin", "http://other.example",
		"Access-Control-Request-Method", "POST", "Access-Control-Request-Headers", "content-type")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status %d", rec.Code)
	}
	h := rec.Header()
	if h.Get("Access-Control-Allow-Origin") != "http://other.example" || h.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("ACAO %q ACAC %q", h.Get("Access-Control-Allow-Origin"), h.Get("Access-Control-Allow-Credentials"))
	}
}

func TestCORSAfterSetupEmptyListRefusesUnknownOrigin(t *testing.T) {
	e := newEnv(t, nil)
	e.mkdirs(t, "prints")
	e.addLibrary(t, "prints")
	e.completeSetup(t)
	h := e.do(t, "GET", "/api/health", nil, "Origin", "https://evil.example").Header()
	if h.Get("Access-Control-Allow-Origin") != "" || h.Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("ACAO %q ACAC %q", h.Get("Access-Control-Allow-Origin"), h.Get("Access-Control-Allow-Credentials"))
	}
}

func TestOriginRefusalCode(t *testing.T) {
	e := newEnv(t, map[string]string{"CORS_ORIGINS": "https://env.lan"})
	e.completeSetup(t)
	rec := e.do(t, "POST", "/api/scan", nil, "Origin", "https://evil.example")
	wantStatus(t, rec, http.StatusForbidden, "origin_not_allowed")
}
