package httpapi

import (
	"context"
	"fmt"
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

type usersResp struct {
	Users []store.User `json:"users"`
}

func userPath(id int64, suffix string) string { return fmt.Sprintf("/api/users/%d%s", id, suffix) }

func TestUsersAdminOnly(t *testing.T) {
	e := newEnv(t, nil)
	bob := e.login(t, "bob", false)
	for _, rt := range []struct{ method, path string }{
		{"GET", "/api/users"},
		{"POST", "/api/users"},
		{"PATCH", "/api/users/1"},
		{"GET", "/api/users/1/counts"},
		{"DELETE", "/api/users/1"},
	} {
		wantStatus(t, e.doAnon(t, rt.method, rt.path, map[string]any{}), 401, "unauthenticated")
		wantStatus(t, e.doAs(t, bob, rt.method, rt.path, map[string]any{}), 403, "forbidden")
	}
}

func TestCreateListUsers(t *testing.T) {
	e := newEnv(t, nil)
	rec := e.do(t, "POST", "/api/users", map[string]any{"username": "zed", "name": " Zed ", "pin": "1234", "is_admin": true})
	wantStatus(t, rec, 201, "")
	if u := decode[userResp](t, rec).User; u.Username != "zed" || u.Name != "Zed" || !u.IsAdmin || u.IsOwner {
		t.Fatalf("created %+v", u)
	}
	wantStatus(t, e.do(t, "POST", "/api/users", map[string]any{"username": "Alice", "pin": "1234"}), 201, "")
	wantStatus(t, e.doAnon(t, "POST", "/api/session", map[string]string{"username": "zed", "pin": "1234"}), 200, "")

	rec = e.do(t, "POST", "/api/users", map[string]any{"username": "ZED", "pin": "1234"})
	wantStatus(t, rec, 409, "conflict")
	if m := decode[errorBody](t, rec).Error.Message; m != "Username is taken" {
		t.Fatalf("message %q", m)
	}
	for _, tc := range []struct {
		body map[string]any
		msg  string
	}{
		{map[string]any{"username": "no good", "pin": "1234"}, "Username must be 1–32 letters or digits"},
		{map[string]any{"username": "x1", "pin": "12"}, "PIN must be exactly 4 digits"},
		{map[string]any{"username": "x2"}, "PIN must be exactly 4 digits"},
		{map[string]any{"username": "x3", "name": strings.Repeat("x", 65), "pin": "1234"}, "Name must be at most 64 characters"},
	} {
		rec := e.do(t, "POST", "/api/users", tc.body)
		wantStatus(t, rec, 400, "bad_request")
		if m := decode[errorBody](t, rec).Error.Message; m != tc.msg {
			t.Fatalf("message %q, want %q", m, tc.msg)
		}
	}

	rec = e.do(t, "GET", "/api/users", nil)
	wantStatus(t, rec, 200, "")
	us := decode[usersResp](t, rec).Users
	// The seeded "Local" row sorts between Alice and zed.
	if len(us) != 4 || us[0].Username != "testadmin" || !us[0].IsOwner || us[1].Username != "Alice" || us[2].Username != "Local" || us[3].Username != "zed" {
		t.Fatalf("list %+v", us)
	}
	for _, bad := range []string{"password_hash", "pin", "$2a$", "$2b$"} {
		if strings.Contains(rec.Body.String(), bad) {
			t.Fatalf("list contains %q", bad)
		}
	}
}

func TestPatchUserTypeAndPIN(t *testing.T) {
	e := newEnv(t, nil)
	e.login(t, "bob", false)
	bob := userID(t, e, "bob")

	rec := e.do(t, "PATCH", userPath(bob, ""), map[string]any{"is_admin": true, "pin": "4321"})
	wantStatus(t, rec, 200, "")
	if u := decode[userResp](t, rec).User; !u.IsAdmin || u.Username != "bob" {
		t.Fatalf("patched %+v", u)
	}
	wantStatus(t, e.doAnon(t, "POST", "/api/session", map[string]string{"username": "bob", "pin": "1234"}), 401, "")
	wantStatus(t, e.doAnon(t, "POST", "/api/session", map[string]string{"username": "bob", "pin": "4321"}), 200, "")

	// An admin can demote another admin.
	rec = e.do(t, "PATCH", userPath(bob, ""), map[string]any{"is_admin": false})
	wantStatus(t, rec, 200, "")
	if u := decode[userResp](t, rec).User; u.IsAdmin {
		t.Fatalf("still admin %+v", u)
	}
	rec = e.do(t, "PATCH", userPath(bob, ""), map[string]any{"pin": "12"})
	wantStatus(t, rec, 400, "bad_request")
	wantStatus(t, e.do(t, "PATCH", userPath(999999, ""), map[string]any{"is_admin": true}), 404, "not_found")
}

func userID(t *testing.T, e *testEnv, username string) int64 {
	t.Helper()
	u, _, err := e.d.Store.UserByUsername(context.Background(), username)
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestOwnerNotDemotable(t *testing.T) {
	e := newEnv(t, nil)
	owner := userID(t, e, "testadmin")
	rec := e.do(t, "PATCH", userPath(owner, ""), map[string]any{"is_admin": false})
	wantStatus(t, rec, 409, "conflict")
	if m := decode[errorBody](t, rec).Error.Message; m != "The owner is always an admin" {
		t.Fatalf("message %q", m)
	}
	// Another admin cannot demote the owner either; the owner can change its own PIN.
	other := e.login(t, "other", true)
	wantStatus(t, e.doAs(t, other, "PATCH", userPath(owner, ""), map[string]any{"is_admin": false}), 409, "conflict")
	wantStatus(t, e.doAs(t, other, "PATCH", userPath(owner, ""), map[string]any{"is_admin": true, "pin": "9999"}), 200, "")
}

func TestDeleteUserRules(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	owner := userID(t, e, "testadmin")
	second := e.login(t, "second", true)
	secondID := userID(t, e, "second")
	bobCookie := e.login(t, "bob", false)
	bob := userID(t, e, "bob")

	lib, err := e.d.Store.AddLibrary(ctx, "/lib", "lib")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"m1", "m2"} {
		var mid int64
		if err := e.pool.QueryRow(ctx, `insert into models (root_id, rel_path, dir_name) values ($1,$2,$2) returning id`, lib.ID, rel).Scan(&mid); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, `insert into prints (model_id, user_id) values ($1,$2)`, mid, bob); err != nil {
			t.Fatal(err)
		}
	}

	rec := e.do(t, "GET", userPath(bob, "/counts"), nil)
	wantStatus(t, rec, 200, "")
	if n := decode[struct{ Prints int }](t, rec).Prints; n != 2 {
		t.Fatalf("prints %d", n)
	}
	wantStatus(t, e.do(t, "GET", userPath(999999, "/counts"), nil), 404, "not_found")

	rec = e.do(t, "DELETE", userPath(owner, ""), nil)
	wantStatus(t, rec, 409, "conflict")
	if m := decode[errorBody](t, rec).Error.Message; m != "The owner can't be deleted" {
		t.Fatalf("message %q", m)
	}
	rec = e.doAs(t, second, "DELETE", userPath(secondID, ""), nil)
	wantStatus(t, rec, 409, "conflict")
	if m := decode[errorBody](t, rec).Error.Message; m != "You can't delete your own account" {
		t.Fatalf("message %q", m)
	}
	wantStatus(t, e.do(t, "DELETE", userPath(999999, ""), nil), 404, "not_found")

	wantStatus(t, e.do(t, "DELETE", userPath(bob, ""), nil), 204, "")
	for _, q := range []string{`select count(*) from prints where user_id = $1`, `select count(*) from sessions where user_id = $1`} {
		var n int
		if err := e.pool.QueryRow(ctx, q, bob).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d %v", q, n, err)
		}
	}
	wantStatus(t, e.doAs(t, bobCookie, "GET", "/api/session", nil), 200, "")
	if u := decode[sessionResp](t, e.doAs(t, bobCookie, "GET", "/api/session", nil)).User; u != nil {
		t.Fatalf("deleted user still logged in: %+v", u)
	}
	wantStatus(t, e.do(t, "DELETE", userPath(bob, ""), nil), 404, "not_found")
}
