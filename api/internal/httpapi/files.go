package httpapi

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"modelshelf/api/internal/fsafe"
	"modelshelf/api/internal/store"
)

// registerFiles adds single-file, thumbnail and zip download routes.
func registerFiles(mux *http.ServeMux, s *server) {
	mux.HandleFunc("GET /api/files/{id}", s.needDB(s.getFile))
	mux.HandleFunc("GET /api/files/{id}/thumb", s.needDB(s.getThumb))
	mux.HandleFunc("GET /api/models/{id}/download", s.needDB(s.downloadModel))
}

// fileContentType returns a safe Content-Type for rel based only on its
// extension. Active document formats (HTML, SVG, JS, etc.) always map to
// application/octet-stream so they can never execute in the browser.
func fileContentType(rel string) string {
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".stl":
		return "model/stl"
	case ".obj":
		return "model/obj"
	case ".3mf":
		return "model/3mf"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".avif":
		return "image/avif"
	case ".bmp":
		return "image/bmp"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	default:
		return "application/octet-stream"
	}
}

// contentDisposition formats a Content-Disposition header with both an ASCII
// fallback filename and an RFC 5987 UTF-8 filename*. Only model, image and
// video files may be served inline; every other kind is forced to attachment.
func contentDisposition(kind, name string, inline bool) string {
	disp := "attachment"
	if inline && (kind == "model" || kind == "image" || kind == "video") {
		disp = "inline"
	}
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, disp, asciiFallback(name), rfc5987Encode(name))
}

func asciiFallback(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if r < 0x20 || r > 0x7e || strings.ContainsRune(`"\/;#%`, r) {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func rfc5987Encode(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		}
	}
	return b.String()
}

func setFileSafetyHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
}

func isNotFoundOrOutside(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, fsafe.ErrOutside)
}

func (s *server) getFile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	fi, root, modelRel, err := s.Store.GetFile(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "File not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.serveFile(w, r, fi, root, modelRel, r.URL.Query().Get("inline") == "1")
}

// serveFile streams one file of a model (Range supported).
func (s *server) serveFile(w http.ResponseWriter, r *http.Request, fi store.FileInfo, root, modelRel string, inline bool) {
	// Pin the model dir through an os.Root below the library root, then open
	// fi.RelPath inside it so a tampered rel_path or symlink swap cannot escape.
	dir, err := fsafe.OpenDir(root, modelRel)
	if isNotFoundOrOutside(err) {
		writeError(w, http.StatusNotFound, codeNotFound, "File not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer dir.Close()
	f, stat, err := dir.Open(fi.RelPath)
	if isNotFoundOrOutside(err) {
		writeError(w, http.StatusNotFound, codeNotFound, "File not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer f.Close()

	setFileSafetyHeaders(w)
	w.Header().Set("Content-Type", fileContentType(fi.RelPath))
	w.Header().Set("Content-Disposition", contentDisposition(fi.Kind, path.Base(fi.RelPath), inline))
	http.ServeContent(w, r, "", stat.ModTime(), f)
}

func (s *server) getThumb(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.Thumbs == nil {
		writeError(w, http.StatusNotFound, codeNotFound, "Thumbnail not found")
		return
	}
	key, err := s.Store.FileThumbKey(r.Context(), id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internalError(w, r, err)
		return
	}
	if err == nil && key == "" {
		// Go cannot decode AVIF, so it never gets a thumbnail: serve the
		// original, which browsers display themselves.
		fi, root, modelRel, ferr := s.Store.GetFile(r.Context(), id)
		if ferr == nil && fi.Kind == "image" && isAvif(fi.RelPath) {
			s.serveFile(w, r, fi, root, modelRel, true)
			return
		}
	}
	if err != nil || key == "" {
		writeError(w, http.StatusNotFound, codeNotFound, "Thumbnail not found")
		return
	}
	if strings.ContainsAny(key, `/\`) {
		writeError(w, http.StatusNotFound, codeNotFound, "Thumbnail not found")
		return
	}
	f, stat, err := fsafe.Open(s.Thumbs.Dir, key+".jpg")
	if isNotFoundOrOutside(err) {
		writeError(w, http.StatusNotFound, codeNotFound, "Thumbnail not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer f.Close()

	setFileSafetyHeaders(w)
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeContent(w, r, "", stat.ModTime(), f)
}

func isAvif(rel string) bool {
	return strings.EqualFold(path.Ext(rel), ".avif")
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func (s *server) downloadModel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	// r.URL.Query() silently drops pairs it cannot parse, which would turn a
	// malformed folder into a whole-model zip; reject those, and repeats.
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["folder"]) > 1 {
		writeError(w, http.StatusBadRequest, codeBadRequest, "folder must be . or a folder of the model")
		return
	}
	scoped := q.Has("folder")
	folder := q.Get("folder")
	if scoped && !validZipFolder(folder) {
		writeError(w, http.StatusBadRequest, codeBadRequest, "folder must be . or a folder of the model")
		return
	}
	d, err := s.Store.GetModel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// folder is matched against the model's own DB rows only; it is never
	// resolved on disk. An unknown folder looks exactly like an unknown model.
	// An empty zip is never sent: a folder holding only images, videos or
	// subfolders gets the same 404 as an unknown one.
	entries := zipSelection(d.Files, folder, scoped)
	if (scoped && !modelFolders(d.Files)[folder]) || len(entries) == 0 {
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	}
	dir, err := fsafe.OpenDir(d.LibraryPath, d.RelPath)
	if isNotFoundOrOutside(err) {
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer dir.Close()

	zipName := d.Name
	if scoped && folder != "." {
		zipName += " - " + folder
	}
	zipBase := sanitizeDownloadName(zipName) + ".zip"
	setFileSafetyHeaders(w)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("archive", zipBase, false))

	zw := zip.NewWriter(w)
	ctx := r.Context()
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		rel, name := cleanZipRel(entry.rel), cleanZipRel(entry.name)
		if rel == "" || name == "" {
			s.Log.Warn("download zip: skipping unsafe path", "model_id", id, "file", entry.rel)
			continue
		}
		// The 200 is already sent, so a file that cannot be opened (gone,
		// unsafe, unreadable) is skipped; only a failed write aborts the zip.
		file, stat, err := dir.Open(rel)
		if err != nil {
			s.Log.Warn("download zip: skipping file", "model_id", id, "file", rel, "err", err)
			continue
		}
		err = writeZipEntry(ctx, zw, name, file, stat)
		_ = file.Close()
		if err != nil {
			if ctx.Err() == nil {
				s.Log.Warn("download zip write failed", "model_id", id, "file", rel, "err", err)
			}
			return
		}
	}
	if err := zw.Close(); err != nil && ctx.Err() == nil {
		s.Log.Warn("download zip close failed", "model_id", id, "err", err)
	}
}

// sanitizeDownloadName strips path separators and control characters so a
// user-edited display_name never injects path components into filename*.
func sanitizeDownloadName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" || out == "." || out == ".." {
		return "model"
	}
	return out
}

// validZipFolder reports whether folder is "." or a clean slash-separated
// relative path: no empty, "." or ".." segment, no backslash or control
// character. Anything else (leading or trailing "/", "//", "./x", "../x")
// is rejected before it is compared with the model's folders.
func validZipFolder(folder string) bool {
	if folder == "." {
		return true
	}
	for _, r := range folder {
		if r == '\\' || r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, seg := range strings.Split(folder, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// modelFolders returns "." plus every folder that holds a file of the model,
// with all their ancestors, as slash-separated paths relative to the model.
func modelFolders(files []store.FileInfo) map[string]bool {
	folders := map[string]bool{".": true}
	for _, f := range files {
		for dir := path.Dir(f.RelPath); dir != "." && dir != "/" && !folders[dir]; dir = path.Dir(dir) {
			folders[dir] = true
		}
	}
	return folders
}

type zipEntry struct {
	rel  string // relative to the model dir, used to open the file
	name string // entry name inside the zip
}

// zipSelection lists the files a zip contains: never images or videos.
// Unscoped, every other file with its model-relative name; scoped, only the
// files directly in folder, named by their base name.
func zipSelection(files []store.FileInfo, folder string, scoped bool) []zipEntry {
	var out []zipEntry
	for _, f := range files {
		if f.Kind == "image" || f.Kind == "video" {
			continue
		}
		switch {
		case !scoped:
			out = append(out, zipEntry{rel: f.RelPath, name: f.RelPath})
		case path.Dir(f.RelPath) == folder:
			out = append(out, zipEntry{rel: f.RelPath, name: path.Base(f.RelPath)})
		}
	}
	return out
}

// cleanZipRel returns a safe forward-slash relative entry name or "" if rel
// contains backslashes, NUL bytes, leading slashes or traversal segments.
func cleanZipRel(rel string) string {
	if rel == "" || strings.ContainsAny(rel, "\\\x00") || strings.HasPrefix(rel, "/") {
		return ""
	}
	c := path.Clean(rel)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") || strings.HasPrefix(c, "/") {
		return ""
	}
	return c
}

func writeZipEntry(ctx context.Context, zw *zip.Writer, rel string, f io.Reader, stat fs.FileInfo) error {
	hdr := &zip.FileHeader{
		Name:     rel,
		Method:   zip.Store,
		Modified: stat.ModTime(),
	}
	entry, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, ctxReader{ctx: ctx, r: f})
	return err
}
