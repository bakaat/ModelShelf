package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/fsafe"
	"modelshelf/api/internal/scan/runner"
	"modelshelf/api/internal/settings"
	"modelshelf/api/internal/store"
)

// registerSystem adds health, setup, settings, mounts, libraries and scan routes.
func registerSystem(mux *http.ServeMux, s *server) {
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/setup", s.needDB(s.getSetup))
	mux.HandleFunc("POST /api/setup", s.needDB(s.postSetup))
	mux.HandleFunc("GET /api/settings", s.needDB(s.getSettings))
	mux.HandleFunc("PUT /api/settings", s.needDB(s.putSettings))
	mux.HandleFunc("GET /api/mounts", s.needDB(s.mounts))
	mux.HandleFunc("GET /api/libraries", s.needDB(s.listLibraries))
	mux.HandleFunc("POST /api/libraries", s.needDB(s.addLibrary))
	mux.HandleFunc("PATCH /api/libraries/{id}", s.needDB(s.renameLibrary))
	mux.HandleFunc("POST /api/libraries/{id}/remove", s.needDB(s.removeLibrary))
	mux.HandleFunc("DELETE /api/libraries/{id}", s.needDB(s.deleteLibrary))
	mux.HandleFunc("POST /api/libraries/{id}/scan", s.needDB(s.scanLibrary))
	mux.HandleFunc("POST /api/scan", s.needDB(s.startScan))
	mux.HandleFunc("GET /api/scan/status", s.needDB(s.scanStatus))
}

const (
	msgFolderNotFound = "Folder not found under the mount base"
	msgScanBusy       = "A scan is already running"
	maxLabelLen       = 200
)

// ---- health and setup ----

// setupNeeded reports whether first-run setup is unfinished: the flag is
// unset or no owner exists.
func (s *server) setupNeeded(ctx context.Context) (bool, error) {
	done, owner, err := s.setupState(ctx)
	return !done || !owner, err
}

// setupState reads the stored setup flag and whether an owner exists. Setup
// is an upgrade when the flag is set but no owner exists (a 0.3 database).
func (s *server) setupState(ctx context.Context) (done, owner bool, err error) {
	if done, err = s.Settings.SetupCompleted(ctx); err != nil {
		return false, false, err
	}
	if owner, err = s.Store.OwnerExists(ctx); err != nil {
		return false, false, err
	}
	return done, owner, nil
}

// allowSettingsRead gates the settings and mounts reads: admin only, but open
// while setup is needed so the wizard can use them before any admin exists.
func (s *server) allowSettingsRead(w http.ResponseWriter, r *http.Request) bool {
	needed, err := s.setupNeeded(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return false
	}
	return needed || allow(w, r, auth.SettingsRead, nil)
}

type healthResponse struct {
	Status         string `json:"status"`
	DB             bool   `json:"db"`
	SetupCompleted bool   `json:"setup_completed"`
	Upgrade        bool   `json:"upgrade"`
	PreviewMaxMB   int    `json:"preview_max_mb"`
	Version        string `json:"version"`
}

// health always answers 200 so the UI can show the database screen.
func (s *server) health(w http.ResponseWriter, r *http.Request) {
	down := healthResponse{Status: "db_unavailable", PreviewMaxMB: settings.Defaults().PreviewMaxMB, Version: Version}
	if !s.dbReady() {
		writeJSON(w, http.StatusOK, down)
		return
	}
	done, owner, err := s.setupState(r.Context())
	if err != nil {
		s.Log.Warn("health: database check failed", "err", err)
		writeJSON(w, http.StatusOK, down)
		return
	}
	resp := down
	resp.Status, resp.DB, resp.SetupCompleted, resp.Upgrade = "ok", true, done && owner, done && !owner
	if eff, err := s.Settings.Get(r.Context()); err != nil {
		s.Log.Warn("health: load settings", "err", err)
	} else {
		resp.PreviewMaxMB = eff.Values.PreviewMaxMB
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) getSetup(w http.ResponseWriter, r *http.Request) {
	done, owner, err := s.setupState(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"completed": done && owner, "upgrade": done && !owner})
}

type libraryInput struct {
	Path  string `json:"path"`
	Label string `json:"label"`
}

// postSetup needs no login. It validates everything first, then saves
// settings and adds the libraries (both safe to repeat), then in one
// transaction makes the owner and marks setup completed, starts the session
// and, when there is something new to scan, the first scan. A failure before
// the transaction leaves "setup needed" true, so the wizard can retry.
func (s *server) postSetup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Settings  map[string]json.RawMessage `json:"settings"`
		Libraries []libraryInput             `json:"libraries"`
		Owner     *struct {
			Username string `json:"username"`
			Name     string `json:"name"`
			PIN      string `json:"pin"`
		} `json:"owner"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx := r.Context()
	done, owner, err := s.setupState(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if done && owner {
		writeError(w, http.StatusConflict, codeConflict, "Setup is already completed")
		return
	}
	if body.Owner == nil {
		writeError(w, http.StatusBadRequest, codeBadRequest, "Choose the owner's username and PIN")
		return
	}
	ownerName, ownerPIN := body.Owner.Name, body.Owner.PIN
	if !s.validateAccount(w, &body.Owner.Username, &ownerName, &ownerPIN) {
		return
	}
	pinHash, err := auth.HashPIN(ownerPIN)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := s.Settings.Validate(body.Settings); err != nil {
		s.settingsError(w, r, err)
		return
	}
	// exists marks a path that is already an active library: a retry after a
	// partial setup skips it instead of reporting an overlap.
	type lib struct {
		abs, rel, label string
		exists          bool
	}
	libs := make([]lib, 0, len(body.Libraries))
	for _, in := range body.Libraries {
		label, ok := cleanLabel(w, in.Label)
		if !ok {
			return
		}
		abs, ok := s.libraryPath(w, r, in.Path)
		if !ok {
			return
		}
		for _, l := range libs {
			if fsafe.Overlaps(l.abs, abs) {
				writeError(w, http.StatusConflict, codeConflict,
					fmt.Sprintf("Libraries %q and %q overlap", l.rel, s.relPath(abs)))
				return
			}
		}
		libs = append(libs, lib{abs: abs, rel: s.relPath(abs), label: label})
	}
	existing, err := s.Store.ListLibraries(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	active, added := 0, 0
	for _, e := range existing {
		if e.State == "active" {
			active++
		}
	}
	for i, l := range libs {
		if slices.ContainsFunc(existing, func(e store.Library) bool { return e.Path == l.abs && e.State == "active" }) {
			libs[i].exists = true
			continue
		}
		if ov := overlapping(existing, l.abs); ov != nil {
			writeOverlap(w, s, *ov)
			return
		}
		added++
	}
	// An upgrade keeps its libraries and may add none.
	if active+added == 0 {
		writeError(w, http.StatusBadRequest, codeBadRequest, "Add at least one library")
		return
	}

	// Validated: write. A failure from here on is unexpected. A client that
	// disconnects must not cut the writes short.
	ctx = context.WithoutCancel(ctx)
	if len(body.Settings) > 0 {
		if _, err := s.Settings.Update(ctx, body.Settings); err != nil {
			s.internalError(w, r, fmt.Errorf("setup: save settings: %w", err))
			return
		}
		s.origins.invalidate()
	}
	for _, l := range libs {
		if l.exists {
			continue
		}
		if _, err := s.Store.AddLibrary(ctx, l.abs, l.label); err != nil {
			s.internalError(w, r, fmt.Errorf("setup: add library %s: %w", l.abs, err))
			return
		}
	}
	u, err := s.claimOwner(ctx, body.Owner.Username, ownerName, pinHash)
	if errors.Is(err, store.ErrOwnerExists) {
		writeError(w, http.StatusConflict, codeConflict, "Setup is already completed")
		return
	}
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, codeConflict, "Username is taken")
		return
	}
	if err != nil {
		s.internalError(w, r, fmt.Errorf("setup: claim owner: %w", err))
		return
	}
	// Setup is committed. A session failure must not undo it: the owner can
	// still log in with the PIN just chosen.
	if err := s.startSession(w, r.WithContext(ctx), u); err != nil {
		s.Log.Error("setup: start owner session", "err", err)
	}
	if added > 0 || !done {
		if _, err := s.Runner.Start(ctx, nil); err != nil && !errors.Is(err, runner.ErrBusy) {
			s.Log.Error("setup: start first scan", "err", err)
		}
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"completed": true})
}

// claimOwner makes the owner and marks setup completed in one transaction.
func (s *server) claimOwner(ctx context.Context, username, name, pinHash string) (store.User, error) {
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return store.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	u, err := s.Store.ClaimOwner(ctx, tx, username, name, pinHash)
	if err != nil {
		return store.User{}, err
	}
	if err := s.Settings.MarkSetupCompletedTx(ctx, tx); err != nil {
		return store.User{}, err
	}
	return u, tx.Commit(ctx)
}

// ---- settings ----

type settingsResponse struct {
	Values   settings.Values `json:"values"`
	Locked   map[string]bool `json:"locked"`
	Database struct {
		Host string `json:"host"`
		Name string `json:"name"`
	} `json:"database"`
	MountBase string `json:"mount_base"`
}

// settingsBody never includes the DB password or connection URL.
func (s *server) settingsBody(eff settings.Effective) settingsResponse {
	resp := settingsResponse{Values: eff.Values, Locked: eff.Locked, MountBase: s.Boot.MountBase}
	resp.Database.Host, resp.Database.Name = s.Boot.DBHost, s.Boot.DBName
	return resp
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	if !s.allowSettingsRead(w, r) {
		return
	}
	eff, err := s.Settings.Get(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.settingsBody(eff))
}

func (s *server) putSettings(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.SettingsWrite, nil) {
		return
	}
	var patch map[string]json.RawMessage
	if !readJSON(w, r, &patch) {
		return
	}
	eff, err := s.Settings.Update(r.Context(), patch)
	if err != nil {
		s.settingsError(w, r, err)
		return
	}
	s.origins.invalidate()
	writeJSON(w, http.StatusOK, s.settingsBody(eff))
}

func (s *server) settingsError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *settings.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, codeBadRequest, ve.Error())
	case errors.Is(err, settings.ErrLocked):
		writeError(w, http.StatusConflict, codeLocked, err.Error())
	default:
		s.internalError(w, r, err)
	}
}

// ---- mounts (folder picker) ----

type mountDir struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	IsLibrary     bool   `json:"is_library"`
	InsideLibrary bool   `json:"inside_library,omitempty"`
}

type mountsResponse struct {
	Path string     `json:"path"`
	Dirs []mountDir `json:"dirs"`
}

// mountErr maps a fsafe.ListDirs error to a client error; ok is false for
// unexpected errors.
func mountErr(err error) (status int, code, msg string, ok bool) {
	switch {
	case errors.Is(err, fsafe.ErrOutside):
		return http.StatusBadRequest, codeBadRequest, "Path must be a folder under the mount base", true
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return http.StatusNotFound, codeNotFound, msgFolderNotFound, true
	case errors.Is(err, fs.ErrPermission):
		return http.StatusBadRequest, codeBadRequest, "Folder cannot be read", true
	}
	return 0, "", "", false
}

func (s *server) mountBase() string { return filepath.Clean(s.Boot.MountBase) }

// relPath is abs relative to MOUNT_BASE, slash-separated; "" for MOUNT_BASE
// itself or for a path outside it.
func (s *server) relPath(abs string) string {
	rel, err := filepath.Rel(s.mountBase(), abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (s *server) mounts(w http.ResponseWriter, r *http.Request) {
	if !s.allowSettingsRead(w, r) {
		return
	}
	rel := r.URL.Query().Get("path")
	dirs, err := fsafe.ListDirs(s.mountBase(), rel)
	if err != nil {
		if status, code, msg, ok := mountErr(err); ok {
			writeError(w, status, code, msg)
			return
		}
		s.internalError(w, r, err)
		return
	}
	libs, err := s.Store.ListLibraries(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	resp := mountsResponse{Path: s.relPath(filepath.Join(s.mountBase(), filepath.FromSlash(rel))), Dirs: []mountDir{}}
	for _, d := range dirs {
		abs := filepath.Join(s.mountBase(), filepath.FromSlash(d.RelPath))
		md := mountDir{Name: d.Name, Path: d.RelPath}
		for _, l := range libs {
			switch {
			case l.Path == abs:
				md.IsLibrary = true
			case fsafe.Overlaps(l.Path, abs) && len(abs) > len(l.Path):
				md.InsideLibrary = true
			}
		}
		resp.Dirs = append(resp.Dirs, md)
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---- libraries ----

type libraryJSON struct {
	ID         int64      `json:"id"`
	Path       string     `json:"path"`     // absolute, for display
	RelPath    string     `json:"rel_path"` // relative to MOUNT_BASE
	Label      string     `json:"label"`
	State      string     `json:"state"`       // active|removed
	LastStatus string     `json:"last_status"` // ok|unreachable|never
	LastScanAt *time.Time `json:"last_scan_at"`
	ModelCount int        `json:"model_count"`
	TotalSize  int64      `json:"total_size"` // bytes, present models only
	CreatedAt  time.Time  `json:"created_at"`
	RemovedAt  *time.Time `json:"removed_at"`
}

type librariesJSON struct {
	Libraries []libraryJSON `json:"libraries"`
}

func (s *server) libraryJSON(l store.Library) libraryJSON {
	return libraryJSON{
		ID: l.ID, Path: l.Path, RelPath: s.relPath(l.Path), Label: l.Label, State: l.State,
		LastStatus: l.LastStatus, LastScanAt: l.LastScanAt, ModelCount: l.ModelCount,
		TotalSize: l.TotalSize, CreatedAt: l.CreatedAt, RemovedAt: l.RemovedAt,
	}
}

// overlapBody is the 409 for a library that overlaps an existing one.
type overlapBody struct {
	errorResponse
	Overlaps *libraryJSON `json:"overlaps"`
}

func writeOverlap(w http.ResponseWriter, s *server, l store.Library) {
	lj := s.libraryJSON(l)
	writeJSON(w, http.StatusConflict, overlapBody{
		errorResponse: errorResponse{Error: apiError{Code: codeConflict, Message: "This folder overlaps an existing library"}},
		Overlaps:      &lj,
	})
}

// overlapping returns the library that blocks adding abs, or nil. Re-adding
// a removed library's own path is allowed.
func overlapping(libs []store.Library, abs string) *store.Library {
	for i, l := range libs {
		if l.Path == abs && l.State == "removed" {
			continue
		}
		if fsafe.Overlaps(l.Path, abs) {
			return &libs[i]
		}
	}
	return nil
}

// libraryPath validates rel (relative to MOUNT_BASE) as an existing plain
// directory and returns its cleaned absolute path. On failure it writes 400.
func (s *server) libraryPath(w http.ResponseWriter, r *http.Request, rel string) (string, bool) {
	if strings.TrimSpace(rel) == "" {
		writeError(w, http.StatusBadRequest, codeBadRequest, "Choose a folder")
		return "", false
	}
	if _, err := fsafe.ListDirs(s.mountBase(), rel); err != nil {
		_, _, msg, ok := mountErr(err)
		if !ok {
			s.internalError(w, r, err)
			return "", false
		}
		writeError(w, http.StatusBadRequest, codeBadRequest, msg)
		return "", false
	}
	return filepath.Join(s.mountBase(), filepath.FromSlash(rel)), true
}

func cleanLabel(w http.ResponseWriter, label string) (string, bool) {
	label = strings.TrimSpace(label)
	if utf8.RuneCountInString(label) > maxLabelLen {
		writeError(w, http.StatusBadRequest, codeBadRequest, fmt.Sprintf("Label is longer than %d characters", maxLabelLen))
		return "", false
	}
	return label, true
}

func (s *server) listLibraries(w http.ResponseWriter, r *http.Request) {
	libs, err := s.Store.ListLibraries(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	resp := librariesJSON{Libraries: make([]libraryJSON, 0, len(libs))}
	for _, l := range libs {
		resp.Libraries = append(resp.Libraries, s.libraryJSON(l))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) addLibrary(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.LibraryWrite, nil) {
		return
	}
	var in libraryInput
	if !readJSON(w, r, &in) {
		return
	}
	label, ok := cleanLabel(w, in.Label)
	if !ok {
		return
	}
	abs, ok := s.libraryPath(w, r, in.Path)
	if !ok {
		return
	}
	lib, err := s.Store.AddLibrary(r.Context(), abs, label)
	if errors.Is(err, store.ErrOverlap) {
		libs, lerr := s.Store.ListLibraries(r.Context())
		if lerr != nil {
			s.internalError(w, r, lerr)
			return
		}
		if ov := overlapping(libs, abs); ov != nil {
			writeOverlap(w, s, *ov)
			return
		}
		writeError(w, http.StatusConflict, codeConflict, "This folder overlaps an existing library")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.libraryJSON(lib))
}

// library returns library id, removed ones included, or store.ErrNotFound.
func (s *server) library(r *http.Request, id int64) (store.Library, error) {
	libs, err := s.Store.ListLibraries(r.Context())
	if err != nil {
		return store.Library{}, err
	}
	for _, l := range libs {
		if l.ID == id {
			return l, nil
		}
	}
	return store.Library{}, store.ErrNotFound
}

// libraryError maps store.ErrNotFound to 404 and anything else to 500.
func (s *server) libraryError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Library not found")
		return
	}
	s.internalError(w, r, err)
}

func (s *server) renameLibrary(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok || !allow(w, r, auth.LibraryWrite, id) {
		return
	}
	var in struct {
		Label *string `json:"label"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Label != nil {
		label, ok := cleanLabel(w, *in.Label)
		if !ok {
			return
		}
		if err := s.Store.RenameLibrary(r.Context(), id, label); err != nil {
			s.libraryError(w, r, err)
			return
		}
	}
	lib, err := s.library(r, id)
	if err != nil {
		s.libraryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.libraryJSON(lib))
}

func (s *server) removeLibrary(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok || !allow(w, r, auth.LibraryWrite, id) {
		return
	}
	if err := s.Store.RemoveLibrary(r.Context(), id); err != nil {
		s.libraryError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type deleteCountsJSON struct {
	Models   int `json:"models"`
	TagLinks int `json:"tag_links"`
	Prints   int `json:"prints"`
}

// deleteLibrary permanently deletes a library and its data. It needs
// delete_data=true and confirm=<model count>; without a matching confirm it
// answers 400 with the counts so the UI can ask the user.
func (s *server) deleteLibrary(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok || !allow(w, r, auth.LibraryWrite, id) {
		return
	}
	q := r.URL.Query()
	if q.Get("delete_data") != "true" {
		writeError(w, http.StatusBadRequest, codeBadRequest,
			"delete_data=true is required; use POST /api/libraries/{id}/remove to keep the data")
		return
	}
	c, err := s.Store.DeleteLibraryCounts(r.Context(), id)
	if err != nil {
		s.libraryError(w, r, err)
		return
	}
	if confirm, err := strconv.Atoi(q.Get("confirm")); err != nil || confirm != c.Models {
		writeJSON(w, http.StatusBadRequest, struct {
			errorResponse
			Counts deleteCountsJSON `json:"counts"`
		}{
			errorResponse{Error: apiError{Code: codeBadRequest, Message: "Confirm with confirm=<number of models>"}},
			deleteCountsJSON{Models: c.Models, TagLinks: c.TagLinks, Prints: c.Prints},
		})
		return
	}
	if _, err := s.Store.DeleteLibraryData(r.Context(), id); err != nil {
		s.libraryError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- scans ----

func (s *server) startScan(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.ScanStart, nil) {
		return
	}
	s.start(w, r, nil)
}

func (s *server) scanLibrary(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok || !allow(w, r, auth.ScanStart, id) {
		return
	}
	libs, err := s.Store.ActiveLibraries(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	for _, l := range libs {
		if l.ID == id {
			s.start(w, r, []int64{id})
			return
		}
	}
	writeError(w, http.StatusNotFound, codeNotFound, "Library not found")
}

func (s *server) start(w http.ResponseWriter, r *http.Request, ids []int64) {
	scanID, err := s.Runner.Start(r.Context(), ids)
	if errors.Is(err, runner.ErrBusy) {
		writeError(w, http.StatusConflict, codeConflict, msgScanBusy)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]int64{"scan_id": scanID})
}

// ScanRecord is the latest scan in /api/scan/status.
type ScanRecord struct {
	ID            int64      `json:"id"`
	Status        string     `json:"status"` // running|ok|failed
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	ModelsFound   int        `json:"models_found"`
	ModelsNew     int        `json:"models_new"`
	ModelsMissing int        `json:"models_missing"`
	Error         string     `json:"error"`
}

// scanStatusJSON is the latest scan (fields absent when there is none) plus
// whether a scan holds the lock right now.
type scanStatusJSON struct {
	*ScanRecord
	Running bool `json:"running"`
}

// publicScanError hides failure details (DB errors, host paths) from
// clients; they are in the server log. A successful scan's error only lists
// unreachable library paths, which the UI shows anyway.
func publicScanError(st store.ScanStatus) string {
	if st.Status == "failed" {
		return "Scan failed; see the server log"
	}
	return st.Error
}

func (s *server) scanStatus(w http.ResponseWriter, r *http.Request) {
	running, err := s.Runner.Running(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	latest, err := s.Store.LatestScan(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	resp := scanStatusJSON{Running: running}
	if latest != nil {
		resp.ScanRecord = &ScanRecord{
			ID: latest.ID, Status: latest.Status, StartedAt: latest.StartedAt, FinishedAt: latest.FinishedAt,
			ModelsFound: latest.ModelsFound, ModelsNew: latest.ModelsNew, ModelsMissing: latest.ModelsMissing,
			Error: publicScanError(*latest),
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
