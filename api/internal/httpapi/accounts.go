package httpapi

import (
	"errors"
	"net/http"
	"time"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/store"
)

const (
	msgBadLogin     = "Unknown username or PIN"
	msgUsernameBad  = "Username must be 1–32 letters or digits"
	msgNameBad      = "Name must be at most 64 characters"
	msgPINBad       = "PIN must be exactly 4 digits"
	msgUsernameTake = "Username is taken"
)

// registerAccounts adds login, logout, sign-up and own-account routes.
func registerAccounts(mux *http.ServeMux, s *server) {
	mux.HandleFunc("GET /api/session", s.needDB(s.getSession))
	mux.HandleFunc("POST /api/session", s.needDB(s.login))
	mux.HandleFunc("DELETE /api/session", s.needDB(s.logout))
	mux.HandleFunc("POST /api/signup", s.needDB(s.signup))
	mux.HandleFunc("PATCH /api/me", s.needDB(s.patchMe))
	mux.HandleFunc("GET /api/users", s.needDB(s.listUsers))
	mux.HandleFunc("POST /api/users", s.needDB(s.createUser))
	mux.HandleFunc("PATCH /api/users/{id}", s.needDB(s.patchUser))
	mux.HandleFunc("GET /api/users/{id}/counts", s.needDB(s.userCounts))
	mux.HandleFunc("DELETE /api/users/{id}", s.needDB(s.deleteUser))
}

// validateAccount checks the non-nil fields and writes a 400 for the first
// bad one. A valid name is replaced by its trimmed form.
func (s *server) validateAccount(w http.ResponseWriter, username, name, pin *string) bool {
	if username != nil && !auth.ValidUsername(*username) {
		writeError(w, http.StatusBadRequest, codeBadRequest, msgUsernameBad)
		return false
	}
	if name != nil {
		clean, ok := auth.CleanName(*name)
		if !ok {
			writeError(w, http.StatusBadRequest, codeBadRequest, msgNameBad)
			return false
		}
		*name = clean
	}
	if pin != nil && !auth.ValidPIN(*pin) {
		writeError(w, http.StatusBadRequest, codeBadRequest, msgPINBad)
		return false
	}
	return true
}

// startSession creates a session row for u and sets the cookie.
func (s *server) startSession(w http.ResponseWriter, r *http.Request, u store.User) error {
	raw, hash, err := auth.NewToken()
	if err != nil {
		return err
	}
	if err := s.Store.CreateSession(r.Context(), u.ID, hash); err != nil {
		return err
	}
	setSessionCookie(w, r, raw)
	return nil
}

func (s *server) getSession(w http.ResponseWriter, r *http.Request) {
	eff, err := s.Settings.Get(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	var user *store.User
	if u := auth.Current(r); u.LoggedIn() {
		user = &store.User{ID: u.ID, Username: u.Username, Name: u.Name, IsAdmin: u.IsAdmin, IsOwner: u.IsOwner}
	} else if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		clearSessionCookie(w, r) // stale or foreign cookie
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "allow_signup": eff.Values.AllowSignup})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var body struct{ Username, PIN string }
	if !readJSON(w, r, &body) {
		return
	}
	u, hash, err := s.Store.UserByUsername(r.Context(), body.Username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internalError(w, r, err)
		return
	}
	if err != nil || !auth.CheckPIN(hash, body.PIN) {
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, msgBadLogin)
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		s.internalError(w, r, err)
		return
	}
	if _, err := s.Store.PruneSessions(r.Context(), time.Now().AddDate(-1, 0, 0)); err != nil {
		s.Log.Warn("prune sessions", "err", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if err := s.Store.DeleteSession(r.Context(), auth.HashToken(c.Value)); err != nil {
			s.internalError(w, r, err)
			return
		}
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) signup(w http.ResponseWriter, r *http.Request) {
	var body struct{ Username, Name, PIN string }
	if !readJSON(w, r, &body) {
		return
	}
	ctx := r.Context()
	eff, err := s.Settings.Get(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !eff.Values.AllowSignup {
		writeError(w, http.StatusForbidden, codeForbidden, "Sign-up is turned off")
		return
	}
	needed, err := s.setupNeeded(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if needed {
		writeError(w, http.StatusConflict, codeConflict, "Finish setup first")
		return
	}
	if !s.validateAccount(w, &body.Username, &body.Name, &body.PIN) {
		return
	}
	hash, err := auth.HashPIN(body.PIN)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	u, err := s.Store.CreateUser(ctx, body.Username, body.Name, hash, false)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, codeConflict, msgUsernameTake)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (s *server) patchMe(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.SelfWrite, nil) {
		return
	}
	var body struct{ Name, Username, PIN *string }
	if !readJSON(w, r, &body) {
		return
	}
	if !s.validateAccount(w, body.Username, body.Name, body.PIN) {
		return
	}
	patch := store.UserPatch{Username: body.Username, Name: body.Name}
	if body.PIN != nil {
		hash, err := auth.HashPIN(*body.PIN)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		patch.PINHash = &hash
	}
	u, err := s.Store.UpdateUser(r.Context(), auth.Current(r).ID, patch)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, codeConflict, msgUsernameTake)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.UsersRead, nil) {
		return
	}
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.UsersWrite, nil) {
		return
	}
	var body struct {
		Username, Name, PIN string
		IsAdmin             bool `json:"is_admin"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !s.validateAccount(w, &body.Username, &body.Name, &body.PIN) {
		return
	}
	hash, err := auth.HashPIN(body.PIN)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	u, err := s.Store.CreateUser(r.Context(), body.Username, body.Name, hash, body.IsAdmin)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, codeConflict, msgUsernameTake)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

// userOr404 loads the {id} user; on failure it writes the response.
func (s *server) userOr404(w http.ResponseWriter, r *http.Request, id int64) (store.User, bool) {
	u, err := s.Store.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "User not found")
		return u, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return u, false
	}
	return u, true
}

func (s *server) patchUser(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.UsersWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		IsAdmin *bool `json:"is_admin"`
		PIN     *string
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !s.validateAccount(w, nil, nil, body.PIN) {
		return
	}
	target, ok := s.userOr404(w, r, id)
	if !ok {
		return
	}
	if target.IsOwner && body.IsAdmin != nil && !*body.IsAdmin {
		writeError(w, http.StatusConflict, codeConflict, "The owner is always an admin")
		return
	}
	patch := store.UserPatch{IsAdmin: body.IsAdmin}
	if body.PIN != nil {
		hash, err := auth.HashPIN(*body.PIN)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		patch.PINHash = &hash
	}
	u, err := s.Store.UpdateUser(r.Context(), id, patch)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "User not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *server) userCounts(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.UsersRead, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, ok := s.userOr404(w, r, id); !ok {
		return
	}
	n, err := s.Store.UserPrintCount(r.Context(), id)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prints": n})
}

func (s *server) deleteUser(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.UsersWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	target, ok := s.userOr404(w, r, id)
	if !ok {
		return
	}
	if target.IsOwner {
		writeError(w, http.StatusConflict, codeConflict, "The owner can't be deleted")
		return
	}
	if auth.Current(r).ID == id {
		writeError(w, http.StatusConflict, codeConflict, "You can't delete your own account")
		return
	}
	if err := s.Store.DeleteUser(r.Context(), id); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
