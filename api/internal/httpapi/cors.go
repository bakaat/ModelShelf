package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

// originTTL bounds how long allowed origins are cached, so changes made by
// another api replica apply without a restart.
const originTTL = 30 * time.Second

// originCache holds the allowed CORS origins, lowercased. Empty means any
// origin is allowed (bootstrap: nothing saved and no CORS_ORIGINS env).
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
		c.origins = append(c.origins, strings.ToLower(o))
	}
	c.loaded, c.expires = true, time.Now().Add(originTTL)
	return c.origins
}

func (s *server) originAllowed(ctx context.Context, origin string) bool {
	list := s.allowedOrigins(ctx)
	if len(list) == 0 {
		return true
	}
	o := strings.ToLower(origin)
	for _, a := range list {
		if a == o {
			return true
		}
	}
	return false
}

// cors echoes allowed origins (no credentials) and answers preflights 204.
func (s *server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		preflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
		if origin != "" {
			w.Header().Add("Vary", "Origin")
			if s.originAllowed(r.Context(), origin) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				if preflight {
					h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					h.Set("Access-Control-Allow-Headers", "Content-Type")
					h.Set("Access-Control-Max-Age", "600")
				}
			}
		}
		if preflight {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
