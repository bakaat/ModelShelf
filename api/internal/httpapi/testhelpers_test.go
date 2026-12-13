package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"hash/fnv"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"modelshelf/api/internal/config"
	"modelshelf/api/internal/db/testdb"
	"modelshelf/api/internal/scan/runner"
	"modelshelf/api/internal/settings"
	"modelshelf/api/internal/store"
)

// testEnv is a server over a fresh test schema and a temp MOUNT_BASE.
type testEnv struct {
	h    http.Handler
	d    Deps
	pool *pgxpool.Pool
	base string // MOUNT_BASE
}

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// testBoot is a bootstrap whose DB password is "s3cret".
func testBoot(mountBase string) config.Bootstrap {
	return config.Bootstrap{
		DatabaseURL: "postgres://modelshelf:s3cret@dbhost:5432/modelshelf?sslmode=disable",
		DBHost:      "dbhost",
		DBName:      "modelshelf",
		MountBase:   mountBase,
	}
}

// testLockKey gives each test its own scan lock so parallel packages and
// tests never make each other's scans busy.
func testLockKey(t *testing.T) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte("httpapi_test/" + t.Name()))
	return int64(h.Sum64() >> 1) // #nosec G115 -- shifted into int64 range
}

// newEnv builds a server; env holds app-setting environment variables.
func newEnv(t *testing.T, env map[string]string) *testEnv {
	t.Helper()
	pool := testdb.New(t)
	base := t.TempDir()
	st := &store.Store{Pool: pool}
	set := settings.NewStore(pool, func(k string) string { return env[k] })
	r := &runner.Runner{Store: st, Settings: set, Log: discardLog(), LockKey: testLockKey(t)}
	d := Deps{
		Store:    st,
		Settings: set,
		Runner:   r,
		Boot:     testBoot(base),
		DBReady:  func() bool { return true },
		Log:      discardLog(),
	}
	// Runs before the pool closes: let background scans finish first.
	t.Cleanup(func() {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if running, err := r.Running(context.Background()); err != nil || !running {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Error("scan still running at cleanup")
	})
	return &testEnv{h: NewServer(d), d: d, pool: pool, base: base}
}

// mkdirs creates directories below MOUNT_BASE.
func (e *testEnv) mkdirs(t *testing.T, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		if err := os.MkdirAll(filepath.Join(e.base, filepath.FromSlash(rel)), 0o750); err != nil {
			t.Fatal(err)
		}
	}
}

// writeFiles creates small files below MOUNT_BASE.
func (e *testEnv) writeFiles(t *testing.T, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		p := filepath.Join(e.base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// do sends a request; body, when not nil, is JSON-encoded unless it is a string.
func do(t *testing.T, h http.Handler, method, path string, body any, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = bytes.NewBufferString(b)
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(buf)
	}
	req := httptest.NewRequest(method, path, rd)
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) do(t *testing.T, method, path string, body any, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, e.h, method, path, body, header...)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type errorBody struct {
	Error struct{ Code, Message string } `json:"error"`
}

// wantStatus fails unless rec has the status (and, when code != "", the error code).
func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	if code != "" {
		if got := decode[errorBody](t, rec).Error.Code; got != code {
			t.Fatalf("error code %q, want %q; body %s", got, code, rec.Body.String())
		}
	}
}

// addLibrary adds rel via the API and returns its id.
func (e *testEnv) addLibrary(t *testing.T, rel string) int64 {
	t.Helper()
	rec := e.do(t, "POST", "/api/libraries", map[string]string{"path": rel})
	wantStatus(t, rec, http.StatusCreated, "")
	return decode[libraryJSON](t, rec).ID
}
