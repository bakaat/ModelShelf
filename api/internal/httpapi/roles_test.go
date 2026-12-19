package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// TestRoleMatrix pins who may call every mutating route and the settings and
// mounts reads (spec section 7). Handlers check the role before anything else,
// so dummy ids and bodies are enough: an allowed admin may get 400/404/409 but
// never 401/403.
func TestRoleMatrix(t *testing.T) {
	e := newEnv(t, nil)
	// The owner (testadmin) exists; completing setup closes the open reads.
	if err := e.d.Settings.MarkSetupCompleted(context.Background()); err != nil {
		t.Fatal(err)
	}
	user := e.login(t, "standard", false)

	cases := []struct {
		method, path string
		body         any
		loginOnly    bool // standard users pass too
	}{
		{"PUT", "/api/models/1/printed", nil, true},
		{"DELETE", "/api/models/1/printed", nil, true},
		{"PUT", "/api/models/1/tags", map[string]any{"tags": []string{}}, true},
		{"PATCH", "/api/models/1", map[string]any{"display_name": "x"}, false},
		{"PUT", "/api/models/1/cover", map[string]any{"file_id": 1}, false},
		{"POST", "/api/missing/1/migrate", map[string]any{"to_model_id": 2}, false},
		{"POST", "/api/missing/1/dismiss", nil, false},
		{"DELETE", "/api/missing/1", nil, false},
		{"POST", "/api/scan", nil, false},
		{"POST", "/api/libraries/1/scan", nil, false},
		{"POST", "/api/libraries", map[string]any{"path": "nope"}, false},
		{"PATCH", "/api/libraries/1", map[string]any{"label": "x"}, false},
		{"POST", "/api/libraries/1/remove", map[string]any{}, false},
		{"DELETE", "/api/libraries/1", nil, false},
		{"PUT", "/api/settings", map[string]any{}, false},
		{"GET", "/api/settings", nil, false},
		{"GET", "/api/mounts", nil, false},
	}
	for _, c := range cases {
		name := c.method + " " + c.path
		t.Run(name, func(t *testing.T) {
			wantStatus(t, e.doAnon(t, c.method, c.path, c.body), http.StatusUnauthorized, "unauthenticated")
			std := e.doAs(t, user, c.method, c.path, c.body)
			if c.loginOnly {
				if std.Code == http.StatusUnauthorized || std.Code == http.StatusForbidden {
					t.Fatalf("standard user got %d: %s", std.Code, std.Body.String())
				}
			} else {
				wantStatus(t, std, http.StatusForbidden, "forbidden")
			}
			if adm := e.do(t, c.method, c.path, c.body); adm.Code == http.StatusUnauthorized || adm.Code == http.StatusForbidden {
				t.Fatalf("admin got %d: %s", adm.Code, adm.Body.String())
			}
		})
	}
}

// While setup is needed the wizard has no admin yet, so the settings and
// mounts reads stay open to anyone.
func TestSettingsMountsOpenWhileSetupNeeded(t *testing.T) {
	e := newEnv(t, nil) // setup not completed
	for _, p := range []string{"/api/settings", "/api/mounts"} {
		wantStatus(t, e.doAnon(t, "GET", p, nil), http.StatusOK, "")
	}
}

func TestBrowseReadsOpen(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/a.png", []byte("png"))
	e.writeFile(t, "prints/Dragon/d.stl", []byte("stl"))
	e.addLibrary(t, "prints")
	e.scan(t)
	if err := e.d.Settings.MarkSetupCompleted(context.Background()); err != nil {
		t.Fatal(err)
	}
	id := e.modelID(t, "Dragon")
	fid := e.fileID(t, "Dragon", "a.png")

	for _, p := range []string{
		"/api/models", fmt.Sprintf("/api/models/%d", id), "/api/folders", "/api/tags",
		"/api/libraries", "/api/missing", "/api/scan/status",
		fmt.Sprintf("/api/files/%d", fid), fmt.Sprintf("/api/models/%d/download", id),
	} {
		wantStatus(t, e.doAnon(t, "GET", p, nil), http.StatusOK, "")
	}
	// The thumbnail may fail without a thumbs service, but never on auth.
	if rec := e.doAnon(t, "GET", fmt.Sprintf("/api/files/%d/thumb", fid), nil); rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
		t.Fatalf("thumb got %d", rec.Code)
	}
}
