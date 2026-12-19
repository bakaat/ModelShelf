package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"modelshelf/api/internal/auth"
)

func sessionProbe(e *testEnv) http.Handler {
	return (&server{Deps: e.d}).withSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := auth.Current(r)
		if !u.LoggedIn() {
			_, _ = w.Write([]byte("anon"))
			return
		}
		_, _ = w.Write([]byte(u.Username))
	}))
}

func TestSessionMiddlewareResolvesUser(t *testing.T) {
	e := newEnv(t, nil)
	cookie := e.login(t, "bob", false)
	rec := do(t, sessionProbe(e), "GET", "/", nil, "Cookie", cookie)
	if rec.Code != 200 || rec.Body.String() != "bob" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestSessionMiddlewareGarbageCookie(t *testing.T) {
	e := newEnv(t, nil)
	rec := do(t, sessionProbe(e), "GET", "/", nil, "Cookie", sessionCookie+"=x")
	if rec.Code != 200 || rec.Body.String() != "anon" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestSessionMiddlewareDeletedSession(t *testing.T) {
	e := newEnv(t, nil)
	cookie := e.login(t, "bob", false)
	if _, err := e.pool.Exec(context.Background(), `delete from sessions`); err != nil {
		t.Fatal(err)
	}
	rec := do(t, sessionProbe(e), "GET", "/", nil, "Cookie", cookie)
	if rec.Code != 200 || rec.Body.String() != "anon" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestSessionTouchThrottled(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	cookie := e.login(t, "bob", false)
	seen := func() time.Time {
		var ts time.Time
		if err := e.pool.QueryRow(ctx, `select s.last_seen_at from sessions s join users u on u.id = s.user_id where u.username = 'bob'`).Scan(&ts); err != nil {
			t.Fatal(err)
		}
		return ts
	}
	if _, err := e.pool.Exec(ctx, `update sessions set last_seen_at = now() - interval '2 hours' where user_id = (select id from users where username = 'bob')`); err != nil {
		t.Fatal(err)
	}
	old := seen()
	do(t, sessionProbe(e), "GET", "/", nil, "Cookie", cookie)
	touched := seen()
	if !touched.After(old.Add(time.Hour)) {
		t.Fatalf("stale session not touched: %v -> %v", old, touched)
	}
	do(t, sessionProbe(e), "GET", "/", nil, "Cookie", cookie)
	if got := seen(); !got.Equal(touched) {
		t.Fatalf("fresh session touched again: %v -> %v", touched, got)
	}
}

func TestAllowAnon401(t *testing.T) {
	e := newEnv(t, nil)
	wantStatus(t, e.doAnon(t, "POST", "/api/scan", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestAllowStandard403(t *testing.T) {
	e := newEnv(t, nil)
	cookie := e.login(t, "bob", false)
	wantStatus(t, e.doAs(t, cookie, "POST", "/api/scan", nil), http.StatusForbidden, "forbidden")
}

func TestCookieFlags(t *testing.T) {
	for _, https := range []bool{false, true} {
		r := httptest.NewRequest("GET", "/", nil)
		if https {
			r.Header.Set("X-Forwarded-Proto", "https")
		}
		w := httptest.NewRecorder()
		setSessionCookie(w, r, "tok")
		c := w.Result().Cookies()
		if len(c) != 1 {
			t.Fatalf("cookies: %v", c)
		}
		if c[0].Name != sessionCookie || c[0].Value != "tok" || !c[0].HttpOnly || c[0].SameSite != http.SameSiteLaxMode ||
			c[0].MaxAge != 31536000 || c[0].Path != "/" || c[0].Secure != https {
			t.Errorf("https=%v cookie %+v", https, c[0])
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	clearSessionCookie(w, r)
	if h := w.Header().Get("Set-Cookie"); !strings.Contains(h, "Max-Age=0") || !strings.Contains(h, sessionCookie+"=;") {
		t.Errorf("clear header %q", h)
	}
}
