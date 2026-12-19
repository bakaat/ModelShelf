package httpapi

import (
	"errors"
	"net/http"
	"time"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/store"
)

const (
	sessionCookie = "modelshelf_session"
	sessionMaxAge = 365 * 24 * 60 * 60 // seconds; one year
	// touchAfter throttles last_seen_at writes.
	touchAfter = time.Hour
)

// withSession resolves the session cookie to a user and puts it on the
// request context. A missing, unknown or unreadable session serves the
// request as anonymous; it never fails the request.
func (s *server) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" && s.dbReady() {
			hash := auth.HashToken(c.Value)
			u, seen, err := s.Store.SessionUser(r.Context(), hash)
			switch {
			case err == nil:
				if time.Since(seen) > touchAfter {
					if err := s.Store.TouchSession(r.Context(), hash); err != nil {
						s.Log.Warn("touch session", "err", err)
					}
				}
				r = r.WithContext(auth.WithUser(r.Context(), authUser(u)))
			case !errors.Is(err, store.ErrNotFound):
				s.Log.Warn("session lookup", "err", err)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func authUser(u store.User) auth.User {
	return auth.User{ID: u.ID, Username: u.Username, Name: u.Name, IsAdmin: u.IsAdmin, IsOwner: u.IsOwner}
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, raw string) {
	// #nosec G124 -- Secure is set when the request is https (or behind a TLS proxy); plain http installs must still work.
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: raw, Path: "/", MaxAge: sessionMaxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	// #nosec G124 -- see setSessionCookie.
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
}
