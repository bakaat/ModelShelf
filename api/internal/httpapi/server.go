// Package httpapi is the JSON HTTP API. server.go wires the mux and
// middleware; each area registers its routes from its own file.
package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/config"
	"modelshelf/api/internal/scan/runner"
	"modelshelf/api/internal/settings"
	"modelshelf/api/internal/store"
	"modelshelf/api/internal/thumbs"
)

// Version is reported by /api/health; set at build time via
// -ldflags "-X modelshelf/api/internal/httpapi.Version=...".
var Version = "dev"

// Deps are the server's collaborators. Store, Settings, Runner and Thumbs
// are only used while DBReady reports true.
type Deps struct {
	Store    *store.Store
	Settings *settings.Store
	Runner   *runner.Runner
	Thumbs   *thumbs.Service
	Boot     config.Bootstrap
	DBReady  func() bool
	Log      *slog.Logger
}

// server is shared by all handlers.
type server struct {
	Deps
	origins *originCache
}

// NewServer returns the API handler.
func NewServer(d Deps) http.Handler {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	s := &server{Deps: d, origins: &originCache{}}
	mux := http.NewServeMux()
	registerSystem(mux, s)
	registerAccounts(mux, s)
	registerCatalogue(mux, s)
	registerFiles(mux, s)
	registerMissing(mux, s)
	return withMiddleware(mux, s)
}

// withMiddleware wraps h, outermost first: recover, request log, CORS, session.
func withMiddleware(h http.Handler, s *server) http.Handler {
	return s.recoverPanics(s.logRequests(s.cors(s.withSession(h))))
}

func (s *server) dbReady() bool { return s.DBReady == nil || s.DBReady() }

// needDB answers 503 db_unavailable while the database is not ready.
func (s *server) needDB(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.dbReady() {
			writeError(w, http.StatusServiceUnavailable, codeDBUnavailable, "Database unavailable")
			return
		}
		h(w, r)
	}
}

// allow checks auth.Can for the current user; when denied it writes 401 for
// an anonymous caller or 403 otherwise, and returns false. Every mutating handler calls it first.
func allow(w http.ResponseWriter, r *http.Request, a auth.Action, resource any) bool {
	if auth.Can(auth.Current(r), a, resource) {
		return true
	}
	if !auth.Current(r).LoggedIn() {
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, "Log in to do that")
		return false
	}
	writeError(w, http.StatusForbidden, codeForbidden, "Not allowed")
	return false
}

// internalError logs err (which may hold host paths or DB details) and sends
// a generic 500.
func (s *server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, codeInternal, "Internal error")
}

func (s *server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(v)
			}
			s.Log.Error("panic in handler", "method", r.Method, "path", r.URL.Path, "panic", v)
			writeError(w, http.StatusInternalServerError, codeInternal, "Internal error")
		}()
		next.ServeHTTP(w, r)
	})
}

// statusWriter records the response status for logging.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush etc. on the real writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		s.Log.Debug("request", "method", r.Method, "path", r.URL.Path, "status", sw.status,
			"duration", time.Since(start).Round(time.Microsecond))
	})
}
