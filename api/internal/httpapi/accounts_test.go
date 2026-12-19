package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"modelshelf/api/internal/store"
)

type userResp struct {
	User *store.User `json:"user"`
}

type sessionResp struct {
	User        *store.User `json:"user"`
	AllowSignup bool        `json:"allow_signup"`
}

// cookieFrom returns the Cookie header value set by rec, or "".
func cookieFrom(rec *httptest.ResponseRecorder) string {
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie && c.MaxAge > 0 {
			return c.Name + "=" + c.Value
		}
	}
	return ""
}

func (e *testEnv) allowSignup(t *testing.T) {
	t.Helper()
	wantStatus(t, e.do(t, "PUT", "/api/settings", map[string]any{"allow_signup": true}), 200, "")
}

func TestLoginLogout(t *testing.T) {
	e := newEnv(t, nil)
	e.login(t, "bob", false)
	rec := e.doAnon(t, "POST", "/api/session", map[string]string{"username": "BOB", "pin": "1234"})
	wantStatus(t, rec, 200, "")
	cookie := cookieFrom(rec)
	if cookie == "" {
		t.Fatal("no session cookie")
	}
	got := decode[sessionResp](t, e.doAs(t, cookie, "GET", "/api/session", nil))
	if got.User == nil || got.User.Username != "bob" {
		t.Fatalf("session user: %+v", got.User)
	}
	wantStatus(t, e.doAs(t, cookie, "DELETE", "/api/session", nil), 204, "")
	got = decode[sessionResp](t, e.doAs(t, cookie, "GET", "/api/session", nil))
	if got.User != nil {
		t.Fatalf("still logged in: %+v", got.User)
	}
	wantStatus(t, e.doAnon(t, "DELETE", "/api/session", nil), 204, "")
}

func TestLoginWrongPIN(t *testing.T) {
	e := newEnv(t, nil)
	e.login(t, "bob", false)
	rec := e.doAnon(t, "POST", "/api/session", map[string]string{"username": "bob", "pin": "9999"})
	wantStatus(t, rec, 401, "unauthenticated")
	if m := decode[errorBody](t, rec).Error.Message; m != "Unknown username or PIN" {
		t.Fatalf("message %q", m)
	}
}

func TestLoginUnknownUser(t *testing.T) {
	e := newEnv(t, nil)
	rec := e.doAnon(t, "POST", "/api/session", map[string]string{"username": "nobody", "pin": "1234"})
	wantStatus(t, rec, 401, "unauthenticated")
	if m := decode[errorBody](t, rec).Error.Message; m != "Unknown username or PIN" {
		t.Fatalf("message %q", m)
	}
}

func TestSessionClearsStaleCookie(t *testing.T) {
	e := newEnv(t, nil)
	rec := e.doAs(t, sessionCookie+"=garbage", "GET", "/api/session", nil)
	wantStatus(t, rec, 200, "")
	if !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("Set-Cookie %q", rec.Header().Get("Set-Cookie"))
	}
	if decode[sessionResp](t, rec).User != nil {
		t.Fatal("user not null")
	}
	// No cookie sent: nothing to clear.
	if c := e.doAnon(t, "GET", "/api/session", nil).Header().Get("Set-Cookie"); c != "" {
		t.Fatalf("unexpected Set-Cookie %q", c)
	}
}

func TestSignupOffByDefault(t *testing.T) {
	e := newEnv(t, nil)
	e.completeSetup(t)
	rec := e.doAnon(t, "POST", "/api/signup", map[string]string{"username": "eve", "pin": "1234"})
	wantStatus(t, rec, 403, "forbidden")
	if m := decode[errorBody](t, rec).Error.Message; m != "Sign-up is turned off" {
		t.Fatalf("message %q", m)
	}
}

func TestSignupOn(t *testing.T) {
	e := newEnv(t, nil)
	e.completeSetup(t)
	e.allowSignup(t)
	if !decode[sessionResp](t, e.doAnon(t, "GET", "/api/session", nil)).AllowSignup {
		t.Fatal("allow_signup not reported")
	}
	rec := e.doAnon(t, "POST", "/api/signup", map[string]string{"username": "Eve", "name": " Eve E ", "pin": "1234"})
	wantStatus(t, rec, 201, "")
	u := decode[userResp](t, rec).User
	if u == nil || u.Username != "Eve" || u.Name != "Eve E" || u.IsAdmin || u.IsOwner {
		t.Fatalf("user %+v", u)
	}
	cookie := cookieFrom(rec)
	if got := decode[sessionResp](t, e.doAs(t, cookie, "GET", "/api/session", nil)).User; got == nil || got.Username != "Eve" {
		t.Fatalf("cookie does not work: %+v", got)
	}
	wantStatus(t, e.doAnon(t, "POST", "/api/signup", map[string]string{"username": "x", "pin": "12"}), 400, "bad_request")
}

func TestSignupRefusedWhileSetupNeeded(t *testing.T) {
	e := newEnv(t, nil) // owner exists, setup flag unset
	e.allowSignup(t)
	rec := e.doAnon(t, "POST", "/api/signup", map[string]string{"username": "eve", "pin": "1234"})
	wantStatus(t, rec, 409, "conflict")
	if m := decode[errorBody](t, rec).Error.Message; m != "Finish setup first" {
		t.Fatalf("message %q", m)
	}
	// Flag set but no owner: still needed.
	e.completeSetup(t)
	if _, err := e.pool.Exec(t.Context(), `update users set is_owner = false`); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.doAnon(t, "POST", "/api/signup", map[string]string{"username": "eve", "pin": "1234"}), 409, "conflict")
}

func TestSignupEnvLocked(t *testing.T) {
	e := newEnv(t, map[string]string{"ALLOW_SIGNUP": "true"})
	e.completeSetup(t)
	wantStatus(t, e.doAnon(t, "POST", "/api/signup", map[string]string{"username": "eve", "pin": "1234"}), 201, "")
	type settingsResp struct {
		Locked map[string]bool `json:"locked"`
	}
	if !decode[settingsResp](t, e.do(t, "GET", "/api/settings", nil)).Locked["allow_signup"] {
		t.Fatal("allow_signup not locked")
	}
}

func TestSignupTakenAnyCase(t *testing.T) {
	e := newEnv(t, nil)
	e.completeSetup(t)
	e.allowSignup(t)
	e.login(t, "bob", false)
	rec := e.doAnon(t, "POST", "/api/signup", map[string]string{"username": "Bob", "pin": "1234"})
	wantStatus(t, rec, 409, "conflict")
	if m := decode[errorBody](t, rec).Error.Message; m != "Username is taken" {
		t.Fatalf("message %q", m)
	}
}

func TestPatchMe(t *testing.T) {
	e := newEnv(t, nil)
	bob := e.login(t, "bob", false)
	e.login(t, "carol", false)

	rec := e.doAs(t, bob, "PATCH", "/api/me", map[string]string{"name": " Bobby "})
	wantStatus(t, rec, 200, "")
	if u := decode[userResp](t, rec).User; u.Name != "Bobby" || u.Username != "bob" {
		t.Fatalf("name: %+v", u)
	}
	// Changing only the case of your own name is allowed.
	rec = e.doAs(t, bob, "PATCH", "/api/me", map[string]string{"username": "Bob"})
	wantStatus(t, rec, 200, "")
	if u := decode[userResp](t, rec).User; u.Username != "Bob" || u.Name != "Bobby" {
		t.Fatalf("username: %+v", u)
	}
	wantStatus(t, e.doAs(t, bob, "PATCH", "/api/me", map[string]string{"name": ""}), 200, "")

	wantStatus(t, e.doAs(t, bob, "PATCH", "/api/me", map[string]string{"pin": "4321"}), 200, "")
	wantStatus(t, e.doAnon(t, "POST", "/api/session", map[string]string{"username": "bob", "pin": "1234"}), 401, "")
	wantStatus(t, e.doAnon(t, "POST", "/api/session", map[string]string{"username": "bob", "pin": "4321"}), 200, "")

	for _, tc := range []struct{ field, val, msg string }{
		{"username", "no good", "Username must be 1–32 letters or digits"},
		{"name", strings.Repeat("x", 65), "Name must be at most 64 characters"},
		{"pin", "12a4", "PIN must be exactly 4 digits"},
	} {
		rec := e.doAs(t, bob, "PATCH", "/api/me", map[string]string{tc.field: tc.val})
		wantStatus(t, rec, 400, "bad_request")
		if m := decode[errorBody](t, rec).Error.Message; m != tc.msg {
			t.Fatalf("%s: message %q, want %q", tc.field, m, tc.msg)
		}
	}
	rec = e.doAs(t, bob, "PATCH", "/api/me", map[string]string{"username": "CAROL"})
	wantStatus(t, rec, 409, "conflict")
	if m := decode[errorBody](t, rec).Error.Message; m != "Username is taken" {
		t.Fatalf("message %q", m)
	}
	wantStatus(t, e.doAnon(t, "PATCH", "/api/me", map[string]string{"name": "x"}), http.StatusUnauthorized, "unauthenticated")
}

func TestSessionNeverReturnsHash(t *testing.T) {
	e := newEnv(t, nil)
	e.completeSetup(t)
	e.allowSignup(t)
	bob := e.login(t, "bob", false)
	bodies := []*httptest.ResponseRecorder{
		e.doAnon(t, "POST", "/api/session", map[string]string{"username": "bob", "pin": "1234"}),
		e.doAs(t, bob, "GET", "/api/session", nil),
		e.doAnon(t, "POST", "/api/signup", map[string]string{"username": "eve", "pin": "1234"}),
		e.doAs(t, bob, "PATCH", "/api/me", map[string]string{"pin": "4321"}),
	}
	for i, rec := range bodies {
		b := rec.Body.String()
		for _, bad := range []string{"password_hash", "pin", "$2a$", "$2b$"} {
			if strings.Contains(b, bad) {
				t.Fatalf("response %d contains %q: %s", i, bad, b)
			}
		}
	}
}
