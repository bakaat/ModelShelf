package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	"modelshelf/api/internal/thumbs"
)

// fileID returns the id of the file rel of model dir.
func (e *testEnv) fileID(t *testing.T, dir, rel string) int64 {
	t.Helper()
	for _, f := range e.detail(t, e.modelID(t, dir)).Files {
		if f.RelPath == rel {
			return f.ID
		}
	}
	t.Fatalf("file %s/%s not found", dir, rel)
	return 0
}

// writeFile writes content to rel below MOUNT_BASE.
func (e *testEnv) writeFile(t *testing.T, rel string, content []byte) {
	t.Helper()
	p := filepath.Join(e.base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantSafeHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("safety headers %v", rec.Header())
	}
}

func TestContentDisposition(t *testing.T) {
	cases := []struct {
		kind, name string
		inline     bool
		want       string
	}{
		{"model", `Dräche #1 "v2" 100%.stl`, false,
			`attachment; filename="Dr_che _1 _v2_ 100_.stl"; filename*=UTF-8''Dr%C3%A4che%20%231%20%22v2%22%20100%25.stl`},
		{"model", "a.stl", true, `inline; filename="a.stl"; filename*=UTF-8''a.stl`},
		{"image", "a.png", true, `inline; filename="a.png"; filename*=UTF-8''a.png`},
		{"video", "a.mp4", true, `inline; filename="a.mp4"; filename*=UTF-8''a.mp4`},
		{"video", "a.mp4", false, `attachment; filename="a.mp4"; filename*=UTF-8''a.mp4`},
		{"other", "x.html", true, `attachment; filename="x.html"; filename*=UTF-8''x.html`},
		{"archive", "x.zip", true, `attachment; filename="x.zip"; filename*=UTF-8''x.zip`},
		{"other", "a;b\\c'(d)*\r\n.txt", false,
			`attachment; filename="a_b_c'(d)*__.txt"; filename*=UTF-8''a%3Bb%5Cc%27%28d%29%2A%0D%0A.txt`},
	}
	for _, c := range cases {
		if got := contentDisposition(c.kind, c.name, c.inline); got != c.want {
			t.Errorf("%q inline=%v:\n got %s\nwant %s", c.name, c.inline, got, c.want)
		}
	}
}

func TestFileContentTypeVideo(t *testing.T) {
	cases := map[string]string{"x.mp4": "video/mp4", "x.m4v": "video/mp4", "x.webm": "video/webm", "x.MOV": "video/quicktime"}
	for rel, want := range cases {
		if got := fileContentType(rel); got != want {
			t.Errorf("%s: %q want %q", rel, got, want)
		}
	}
}

func TestVideoServedInlineWithRange(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	e.writeFile(t, "prints/Dragon/clip.mp4", bytes.Repeat([]byte("v"), 1000))
	e.addLibrary(t, "prints")
	e.scan(t)
	fid := e.fileID(t, "Dragon", "clip.mp4")
	for _, f := range e.detail(t, e.modelID(t, "Dragon")).Files {
		if f.ID == fid && f.Kind != "video" {
			t.Fatalf("clip.mp4 kind %q, want video", f.Kind)
		}
	}
	rec := e.do(t, "GET", fmt.Sprintf("/api/files/%d?inline=1", fid), nil, "Range", "bytes=0-99")
	if rec.Code != http.StatusPartialContent || rec.Body.Len() != 100 ||
		rec.Header().Get("Content-Range") != "bytes 0-99/1000" {
		t.Fatalf("range %d len %d %v", rec.Code, rec.Body.Len(), rec.Header())
	}
	if got := rec.Header().Get("Content-Type"); got != "video/mp4" {
		t.Fatalf("Content-Type %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); !bytes.HasPrefix([]byte(got), []byte("inline;")) {
		t.Fatalf("Content-Disposition %q", got)
	}
	wantSafeHeaders(t, rec)
}

func TestFileServedWithType(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/dragon.STL", []byte("solid x"))
	e.writeFile(t, "prints/Dragon/part.obj", []byte("v 0 0 0"))
	e.writeFile(t, "prints/Dragon/cover.png", []byte("not really a png"))
	e.writeFile(t, "prints/Dragon/readme.html", []byte("<script>alert(1)</script>"))
	e.writeFile(t, "prints/Dragon/logo.svg", []byte("<svg onload=alert(1)>"))
	e.addLibrary(t, "prints")
	e.scan(t)

	cases := []struct{ rel, ctype, disp string }{
		{"dragon.STL", "model/stl", "inline"},
		{"part.obj", "model/obj", "inline"},
		{"cover.png", "image/png", "inline"},
		{"readme.html", "application/octet-stream", "attachment"},
		{"logo.svg", "application/octet-stream", "attachment"},
	}
	for _, c := range cases {
		rec := e.do(t, "GET", fmt.Sprintf("/api/files/%d?inline=1", e.fileID(t, "Dragon", c.rel)), nil)
		wantStatus(t, rec, http.StatusOK, "")
		wantSafeHeaders(t, rec)
		if got := rec.Header().Get("Content-Type"); got != c.ctype {
			t.Errorf("%s: Content-Type %q, want %q", c.rel, got, c.ctype)
		}
		if got := rec.Header().Get("Content-Disposition"); !bytes.HasPrefix([]byte(got), []byte(c.disp+";")) {
			t.Errorf("%s: Content-Disposition %q, want %s", c.rel, got, c.disp)
		}
	}
	rec := e.do(t, "GET", fmt.Sprintf("/api/files/%d", e.fileID(t, "Dragon", "dragon.STL")), nil)
	if rec.Body.String() != "solid x" || rec.Header().Get("Last-Modified") == "" {
		t.Fatalf("body %q headers %v", rec.Body.String(), rec.Header())
	}
	wantStatus(t, e.do(t, "GET", "/api/files/9999", nil), http.StatusNotFound, "not_found")
}

func TestFileRangeRequest(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("0123456789abcdefghij"))
	e.addLibrary(t, "prints")
	e.scan(t)
	rec := e.do(t, "GET", fmt.Sprintf("/api/files/%d", e.fileID(t, "Dragon", "dragon.stl")), nil, "Range", "bytes=0-9")
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "0123456789" ||
		rec.Header().Get("Content-Range") != "bytes 0-9/20" {
		t.Fatalf("range %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
}

func TestFileDownloadContentDisposition(t *testing.T) {
	e := newEnv(t, nil)
	name := `Dräche #1 "v2" 100%.stl`
	e.writeFile(t, "prints/Dragon/"+name, []byte("solid"))
	e.addLibrary(t, "prints")
	e.scan(t)
	url := fmt.Sprintf("/api/files/%d", e.fileID(t, "Dragon", name))
	rec := e.do(t, "GET", url, nil)
	wantStatus(t, rec, http.StatusOK, "")
	want := `attachment; filename="Dr_che _1 _v2_ 100_.stl"; filename*=UTF-8''Dr%C3%A4che%20%231%20%22v2%22%20100%25.stl`
	if got := rec.Header().Get("Content-Disposition"); got != want {
		t.Fatalf("Content-Disposition\n got %s\nwant %s", got, want)
	}
	inline := `inline; filename="Dr_che _1 _v2_ 100_.stl"; filename*=UTF-8''Dr%C3%A4che%20%231%20%22v2%22%20100%25.stl`
	if got := e.do(t, "GET", url+"?inline=1", nil).Header().Get("Content-Disposition"); got != inline {
		t.Fatalf("inline Content-Disposition %s", got)
	}
}

func TestFileOfRemovedLibrary404(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	lib := e.addLibrary(t, "prints")
	e.scan(t)
	fid := e.fileID(t, "Dragon", "dragon.stl")
	mid := e.modelID(t, "Dragon")
	wantStatus(t, e.do(t, "POST", fmt.Sprintf("/api/libraries/%d/remove", lib), nil), http.StatusNoContent, "")
	wantStatus(t, e.do(t, "GET", fmt.Sprintf("/api/files/%d", fid), nil), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "GET", fmt.Sprintf("/api/models/%d/download", mid), nil), http.StatusNotFound, "not_found")
}

func TestFileTamperedPath(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	e.writeFile(t, "prints/secret.txt", []byte("secret"))
	e.addLibrary(t, "prints")
	e.scan(t)
	fid := e.fileID(t, "Dragon", "dragon.stl")
	for _, rel := range []string{"../../etc/passwd", "../secret.txt", "/etc/passwd"} {
		if _, err := e.pool.Exec(context.Background(), `update files set rel_path = $2 where id = $1`, fid, rel); err != nil {
			t.Fatal(err)
		}
		rec := e.do(t, "GET", fmt.Sprintf("/api/files/%d", fid), nil)
		wantStatus(t, rec, http.StatusNotFound, "not_found")
	}
}

func TestFileMissingOnDisk404(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	e.addLibrary(t, "prints")
	e.scan(t)
	fid := e.fileID(t, "Dragon", "dragon.stl")
	if err := os.Remove(filepath.Join(e.base, "prints/Dragon/dragon.stl")); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.do(t, "GET", fmt.Sprintf("/api/files/%d", fid), nil), http.StatusNotFound, "not_found")
}

func TestDownloadAllZip(t *testing.T) {
	e := newEnv(t, nil)
	files := map[string]string{
		"dragon.stl":         "solid dragon",
		"parts/wing.stl":     "solid wing",
		"images/render.png":  "png",
		"video/clip.mp4":     "mp4",
		"parts/gone.stl":     "gone",
		"Dräche #1 100%.stl": "unicode",
	}
	for rel, body := range files {
		e.writeFile(t, "prints/Dragon/"+rel, []byte(body))
	}
	e.addLibrary(t, "prints")
	e.scan(t)
	id := e.modelID(t, "Dragon")
	// A file that vanished after the scan is skipped; the zip still completes.
	if err := os.Remove(filepath.Join(e.base, "prints/Dragon/parts/gone.stl")); err != nil {
		t.Fatal(err)
	}
	delete(files, "parts/gone.stl")

	rec := e.do(t, "GET", fmt.Sprintf("/api/models/%d/download", id), nil)
	wantStatus(t, rec, http.StatusOK, "")
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="Dragon.zip"; filename*=UTF-8''Dragon.zip` {
		t.Fatalf("Content-Disposition %s", got)
	}
	if rec.Header().Get("Content-Type") != "application/zip" || rec.Header().Get("Content-Length") != "" {
		t.Fatalf("headers %v", rec.Header())
	}
	body := rec.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Method != zip.Store {
			t.Errorf("%s: method %d", f.Name, f.Method)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil || string(got) != files[f.Name] {
			t.Errorf("%s: %q %v", f.Name, got, err)
		}
	}
	sort.Strings(names)
	if want := []string{"Dräche #1 100%.stl", "dragon.stl", "parts/wing.stl"}; fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("entries %q, want %q", names, want)
	}

	wantStatus(t, e.do(t, "PATCH", fmt.Sprintf("/api/models/%d", id), map[string]any{"display_name": "Big \"Dragon\""}), http.StatusOK, "")
	got := e.do(t, "GET", fmt.Sprintf("/api/models/%d/download", id), nil).Header().Get("Content-Disposition")
	if got != `attachment; filename="Big _Dragon_.zip"; filename*=UTF-8''Big%20%22Dragon%22.zip` {
		t.Fatalf("renamed Content-Disposition %s", got)
	}
	wantStatus(t, e.do(t, "GET", "/api/models/9999/download", nil), http.StatusNotFound, "not_found")
}

// openFDsTo counts this process's open descriptors that refer to path.
func openFDsTo(t *testing.T, path string) int {
	t.Helper()
	ents, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range ents {
		if target, err := os.Readlink(filepath.Join("/proc/self/fd", e.Name())); err == nil && target == path {
			n++
		}
	}
	return n
}

func TestDownloadAllStopsOnClientCancel(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Big/big.stl", nil)
	big := filepath.Join(e.base, "prints/Big/big.stl")
	if err := os.Truncate(big, 50<<20); err != nil {
		t.Fatal(err)
	}
	e.addLibrary(t, "prints")
	e.scan(t)
	id := e.modelID(t, "Big")
	_, procFD := os.Stat("/proc/self/fd")

	baseline := runtime.NumGoroutine()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		e.h.ServeHTTP(w, r)
	}))
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/models/%d/download", srv.URL, id), nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(resp.Body, make([]byte, 64<<10)); err != nil {
		t.Fatal(err)
	}
	if procFD == nil && openFDsTo(t, big) != 1 {
		t.Fatalf("file not open mid-download (fds %d)", openFDsTo(t, big))
	}
	cancel()
	_ = resp.Body.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handler still running 1s after cancel")
	}
	client.CloseIdleConnections()
	srv.Close()

	if procFD == nil {
		if n := openFDsTo(t, big); n != 0 {
			t.Fatalf("%d fds still open for the file", n)
		}
	} else {
		t.Log("no /proc/self/fd: fd check skipped")
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > baseline && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > baseline {
		t.Fatalf("goroutines %d, baseline %d", n, baseline)
	}
}

// withThumbs rebuilds the server with a thumbnail service over a temp dir.
func (e *testEnv) withThumbs(t *testing.T) *thumbs.Service {
	t.Helper()
	ts := &thumbs.Service{Dir: t.TempDir()}
	e.d.Thumbs = ts
	e.h = NewServer(e.d)
	return ts
}

func TestThumb404WhenNotGenerated(t *testing.T) {
	e := newEnv(t, nil)
	ts := e.withThumbs(t)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	e.writeFile(t, "prints/Dragon/cover.png", []byte("png"))
	e.addLibrary(t, "prints")
	e.scan(t)
	fid := e.fileID(t, "Dragon", "cover.png")
	url := fmt.Sprintf("/api/files/%d/thumb", fid)
	wantStatus(t, e.do(t, "GET", url, nil), http.StatusNotFound, "not_found")

	// A key whose file was never written.
	if err := e.d.Store.SetThumbKey(context.Background(), fid, "abc123"); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.do(t, "GET", url, nil), http.StatusNotFound, "not_found")
	// A tampered key never leaves the thumbs dir.
	if err := os.WriteFile(filepath.Join(filepath.Dir(ts.Dir), "x.jpg"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.d.Store.SetThumbKey(context.Background(), fid, "../x"); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.do(t, "GET", url, nil), http.StatusNotFound, "not_found")
	wantStatus(t, e.do(t, "GET", "/api/files/9999/thumb", nil), http.StatusNotFound, "not_found")
}

func TestThumbServed(t *testing.T) {
	e := newEnv(t, nil)
	ts := e.withThumbs(t)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	e.writeFile(t, "prints/Dragon/cover.png", []byte("png"))
	e.addLibrary(t, "prints")
	e.scan(t)
	fid := e.fileID(t, "Dragon", "cover.png")
	key := "0123456789abcdef0123456789abcdef01234567"
	if err := e.d.Store.SetThumbKey(context.Background(), fid, key); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(ts.Dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ts.Path(key), []byte("jpegdata"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := e.do(t, "GET", fmt.Sprintf("/api/files/%d/thumb", fid), nil)
	wantStatus(t, rec, http.StatusOK, "")
	wantSafeHeaders(t, rec)
	if rec.Body.String() != "jpegdata" || rec.Header().Get("Content-Type") != "image/jpeg" ||
		rec.Header().Get("Cache-Control") != "public, max-age=86400" {
		t.Fatalf("thumb %q %v", rec.Body.String(), rec.Header())
	}
}

func TestFileSymlinkAndZipTamper(t *testing.T) {
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	e.writeFile(t, "prints/Dragon/sub/wing.stl", []byte("wing"))
	e.writeFile(t, "prints/secret.txt", []byte("secret"))
	e.addLibrary(t, "prints")
	e.scan(t)
	mid := e.modelID(t, "Dragon")
	fid := e.fileID(t, "Dragon", "dragon.stl")

	// Tamper one file to traversal path, another to uncleaned path; zip must skip traversal and clean entry names.
	wingID := e.fileID(t, "Dragon", "sub/wing.stl")
	if _, err := e.pool.Exec(context.Background(), `update files set rel_path = $2 where id = $1`, wingID, "../secret.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `update files set rel_path = $2 where id = $1`, fid, "sub/../dragon.stl"); err != nil {
		t.Fatal(err)
	}
	rec := e.do(t, "GET", fmt.Sprintf("/api/models/%d/download", mid), nil)
	wantStatus(t, rec, http.StatusOK, "")
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "dragon.stl" {
		t.Fatalf("zip entries = %v, want [dragon.stl]", zr.File)
	}

	// Replace dragon.stl with a symlink to ../secret.txt: getFile must return 404.
	if _, err := e.pool.Exec(context.Background(), `update files set rel_path = 'dragon.stl' where id = $1`, fid); err != nil {
		t.Fatal(err)
	}
	dragonPath := filepath.Join(e.base, "prints/Dragon/dragon.stl")
	if err := os.Remove(dragonPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(e.base, "prints/secret.txt"), dragonPath); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.do(t, "GET", fmt.Sprintf("/api/files/%d", fid), nil), http.StatusNotFound, "not_found")
}

func TestDownloadAllSkipsUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	e := newEnv(t, nil)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid dragon"))
	e.writeFile(t, "prints/Dragon/locked.stl", []byte("solid locked"))
	e.writeFile(t, "prints/Dragon/wing.stl", []byte("solid wing"))
	e.addLibrary(t, "prints")
	e.scan(t)
	id := e.modelID(t, "Dragon")
	locked := filepath.Join(e.base, "prints/Dragon/locked.stl")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })

	rec := e.do(t, "GET", fmt.Sprintf("/api/models/%d/download", id), nil)
	wantStatus(t, rec, http.StatusOK, "")
	body := rec.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("zip is not valid: %v", err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	if want := []string{"dragon.stl", "wing.stl"}; fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("entries %q, want %q", names, want)
	}
}

func TestThumbDBErrorIs500(t *testing.T) {
	e := newEnv(t, nil)
	e.withThumbs(t)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	e.writeFile(t, "prints/Dragon/cover.png", []byte("png"))
	e.addLibrary(t, "prints")
	e.scan(t)
	fid := e.fileID(t, "Dragon", "cover.png")
	// Break the query so FileThumbKey fails with a real DB error.
	if _, err := e.d.Store.Pool.Exec(context.Background(), `alter table files rename to files_gone`); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.do(t, "GET", fmt.Sprintf("/api/files/%d/thumb", fid), nil), http.StatusInternalServerError, "internal")
}

// zipEntries returns the sorted entry names of a zip response body.
func zipEntries(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	body := rec.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names
}

// folderFixture is a Dragon model with nested folders and media, plus a
// second model Other with a folder of its own.
func folderFixture(t *testing.T) (*testEnv, int64) {
	t.Helper()
	e := newEnv(t, nil)
	for _, rel := range []string{
		"Dragon/dragon.stl", "Dragon/cover.png", "Dragon/parts/wing.stl",
		"Dragon/parts/readme.txt", "Dragon/parts/inner/tail.stl",
		"Dragon/parts/photo.jpg", "Dragon/Dräche #1 100%/x.stl",
		"Dragon/renders/r.png", "Dragon/deep/a/b.stl",
		"Other/other.stl", "Other/secret/s.stl",
	} {
		e.writeFile(t, "prints/"+rel, []byte(rel))
	}
	e.addLibrary(t, "prints")
	e.scan(t)
	return e, e.modelID(t, "Dragon")
}

func folderURL(id int64, folder string) string {
	return fmt.Sprintf("/api/models/%d/download?%s", id, url.Values{"folder": {folder}}.Encode())
}

func TestDownloadFolderZip(t *testing.T) {
	e, id := folderFixture(t)
	for _, tc := range []struct {
		folder, filename string
		want             []string
	}{
		{".", "Dragon.zip", []string{"dragon.stl"}},
		{"parts", "Dragon - parts.zip", []string{"readme.txt", "wing.stl"}},
		{"parts/inner", "Dragon - parts_inner.zip", []string{"tail.stl"}},
		{"Dräche #1 100%", "", []string{"x.stl"}},
	} {
		rec := e.do(t, "GET", folderURL(id, tc.folder), nil)
		wantStatus(t, rec, http.StatusOK, "")
		if got := zipEntries(t, rec); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("folder %q: entries %q, want %q", tc.folder, got, tc.want)
		}
		cd := rec.Header().Get("Content-Disposition")
		if tc.filename != "" && cd != fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, tc.filename, url.PathEscape(tc.filename)) {
			t.Errorf("folder %q: Content-Disposition %s", tc.folder, cd)
		}
	}
}

func TestDownloadFolderRejectsBadPaths(t *testing.T) {
	e, id := folderFixture(t)
	for _, v := range []string{
		"", "/", "/parts", "/etc", "../x", "..", "./parts", "parts/.", "parts/",
		"parts//inner", "a/../parts", `parts\inner`, "pa\x00rts", "pa\nrts",
	} {
		rec := e.do(t, "GET", folderURL(id, v), nil)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("folder %q: status %d, want 400", v, rec.Code)
		}
	}
	for _, raw := range []string{
		"folder=%2e%2e%2fx", "folder=%2Fparts", "folder=.%2Fparts",
		// Unparseable or repeated pairs must not fall back to the whole model.
		"folder=a;b", "folder=%zz", "folder=parts&folder=..%2Fx",
	} {
		rec := e.do(t, "GET", fmt.Sprintf("/api/models/%d/download?%s", id, raw), nil)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", raw, rec.Code)
		}
	}
}

func TestDownloadFolderAllowlist(t *testing.T) {
	e, id := folderFixture(t)
	unknown := e.do(t, "GET", "/api/models/9999/download", nil)
	wantStatus(t, unknown, http.StatusNotFound, "not_found")
	for _, v := range []string{"images", "Parts", "parts/wing.stl", "secret", "parts/inner/deeper"} {
		rec := e.do(t, "GET", folderURL(id, v), nil)
		wantStatus(t, rec, http.StatusNotFound, "not_found")
		if rec.Body.String() != unknown.Body.String() {
			t.Errorf("folder %q: body %q, want %q", v, rec.Body.String(), unknown.Body.String())
		}
	}
}

func TestDownloadFolderWithNothingToZipIs404(t *testing.T) {
	e, id := folderFixture(t)
	unknown := e.do(t, "GET", "/api/models/9999/download", nil)
	// renders holds only an image, deep only a subfolder: both are folders of
	// the model, but an empty zip is never sent.
	for _, v := range []string{"renders", "deep"} {
		rec := e.do(t, "GET", folderURL(id, v), nil)
		wantStatus(t, rec, http.StatusNotFound, "not_found")
		if rec.Body.String() != unknown.Body.String() {
			t.Errorf("folder %q: body %q, want %q", v, rec.Body.String(), unknown.Body.String())
		}
	}
	wantStatus(t, e.do(t, "GET", folderURL(id, "deep/a"), nil), http.StatusOK, "")
}

// Go cannot decode AVIF, so the thumb endpoint serves the original instead;
// browsers display it themselves.
func TestAvifServedInPlaceOfThumb(t *testing.T) {
	if got := fileContentType("x.AVIF"); got != "image/avif" {
		t.Fatalf("content type %q", got)
	}
	e := newEnv(t, nil)
	e.withThumbs(t)
	e.writeFile(t, "prints/Dragon/dragon.stl", []byte("solid"))
	e.writeFile(t, "prints/Dragon/render.avif", []byte("avifdata"))
	e.writeFile(t, "prints/Dragon/cover.png", []byte("png"))
	e.addLibrary(t, "prints")
	e.scan(t)
	rec := e.do(t, "GET", fmt.Sprintf("/api/files/%d/thumb", e.fileID(t, "Dragon", "render.avif")), nil)
	wantStatus(t, rec, http.StatusOK, "")
	wantSafeHeaders(t, rec)
	if rec.Body.String() != "avifdata" || rec.Header().Get("Content-Type") != "image/avif" {
		t.Fatalf("avif thumb %q %v", rec.Body.String(), rec.Header())
	}
	// Other images without a thumbnail still 404.
	wantStatus(t, e.do(t, "GET", fmt.Sprintf("/api/files/%d/thumb", e.fileID(t, "Dragon", "cover.png")), nil), http.StatusNotFound, "not_found")
}
