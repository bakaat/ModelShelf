package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"modelshelf/api/internal/settings"
)

// originTTL bounds how long allowed origins are cached, so changes made by
// another api replica apply without a restart.
const originTTL = 30 * time.Second

// originCache holds the allowed CORS origins, lowercased. Empty means
// nothing is configured (nothing saved and no CORS_ORIGINS env): any origin
// is allowed only while setup is needed.
type originCache struct {
	mu      sync.Mutex
	loaded  bool
	expires time.Time
	origins []string
}

func (c *originCache) invalidate() {
	c.mu.Lock()
	c.expires = time.Time{}
	c.mu.Unlock()
}

// allowed returns the cached origins, reloading them when stale. When the
// database cannot be read it keeps the last known list; before any list was
// loaded it allows any origin so the UI can show the database screen.
func (s *server) allowedOrigins(ctx context.Context) []string {
	c := s.origins
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded && time.Now().Before(c.expires) {
		return c.origins
	}
	if !s.dbReady() {
		return c.origins
	}
	eff, err := s.Settings.Get(ctx)
	if err != nil {
		s.Log.Warn("load CORS origins", "err", err)
		return c.origins
	}
	c.origins = make([]string, 0, len(eff.Values.CORSOrigins))
	for _, o := range eff.Values.CORSOrigins {
		c.origins = append(c.origins, settings.CanonOrigin(o))
	}
	c.loaded, c.expires = true, time.Now().Add(originTTL)
	return c.origins
}

// originAllowed decides whether origin may read responses. It reads the list
// once: a non-empty list must contain origin; an empty list allows any origin
// only while setup is needed (NPM-mode wizard), or while the database is down
// so the UI can show the database screen.
func (s *server) originAllowed(ctx context.Context, origin string) bool {
	list := s.allowedOrigins(ctx)
	if len(list) > 0 {
		return slices.Contains(list, settings.CanonOrigin(origin))
	}
	if !s.dbReady() {
		return true
	}
	needed, err := s.setupNeeded(ctx)
	if err != nil {
		s.Log.Warn("origin check: read setup state", "err", err)
		return false
	}
	return needed
}

// msgOriginNotAllowed answers a cross-origin write from an origin that is
// not allowed.
const msgOriginNotAllowed = "Origin not allowed. Add this address in Settings → Access, or set CORS_ORIGINS."

// hostPort returns lowercased host:port, filling in the scheme's default
// port when port is empty.
func hostPort(host, port, scheme string) string {
	if port == "" {
		port = "80"
		if scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(strings.ToLower(host), port)
}

// sameHost reports whether origin's host[:port] is the request's Host,
// so same-origin requests (also through a Host-preserving proxy) pass.
func sameHost(origin *url.URL, reqHost string) bool {
	h, p, err := net.SplitHostPort(reqHost)
	if err != nil { // no port
		h, p = strings.TrimSuffix(strings.TrimPrefix(reqHost, "["), "]"), ""
	}
	return hostPort(origin.Hostname(), origin.Port(), origin.Scheme) == hostPort(h, p, origin.Scheme)
}

// writeOriginAllowed decides a state-changing request that carries Origin.
// CORS only hides responses from other sites; it does not stop "simple"
// cross-origin POSTs, so writes are checked here. Allowed: same host, an
// origin in the effective list (settings or CORS_ORIGINS), or, while nothing
// is configured and setup is needed (not completed, or no owner), any origin (NPM-mode wizard).
// While the database is down, only same-host writes pass.
func (s *server) writeOriginAllowed(r *http.Request, origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	if sameHost(u, r.Host) {
		return true
	}
	if !s.dbReady() {
		return false // the allowed list and setup state are unknown
	}
	list := s.allowedOrigins(r.Context())
	if len(list) > 0 {
		return slices.Contains(list, settings.CanonOrigin(origin))
	}
	needed, err := s.setupNeeded(r.Context())
	if err != nil {
		s.Log.Warn("origin check: read setup state", "err", err)
		return false
	}
	return needed
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// cors echoes allowed origins (with credentials), answers preflights 204 and
// rejects writes from origins that are not allowed.
func (s *server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		preflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
		if origin != "" {
			if s.originAllowed(r.Context(), origin) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Expose-Headers", "Content-Range, Accept-Ranges")
				// The web client always sends credentials, and the browser
				// rejects a response (and its preflight) without this. Safe
				// even for the any-origin echo: that only happens while
				// setup is needed, when no account can hold a session.
				h.Set("Access-Control-Allow-Credentials", "true")
				if preflight {
					h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					h.Set("Access-Control-Allow-Headers", "Content-Type")
					h.Set("Access-Control-Max-Age", "600")
				}
			}
		}
		// After the CORS headers, so a readable origin can see why its
		// write was refused.
		if origin != "" && !safeMethod(r.Method) && !s.writeOriginAllowed(r, origin) {
			writeError(w, http.StatusForbidden, codeOriginNotAllowed, msgOriginNotAllowed)
			return
		}
		if preflight {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
