// Package auth is the authorisation seam: Current returns the user a request
// is made by (set by the session middleware) and Can maps each Action to a
// role.
package auth

import (
	"context"
	"net/http"
)

// User is the caller of a request. The zero User is anonymous. It is a
// separate type from store.User so auth does not import store.
type User struct {
	ID       int64
	Username string
	Name     string
	IsAdmin  bool
	IsOwner  bool
}

// LoggedIn reports whether u is a real account rather than anonymous.
func (u User) LoggedIn() bool { return u.ID != 0 }

// Action names an operation that Can authorises.
type Action string

// Actions checked by handlers.
const (
	SettingsWrite Action = "settings.write"
	SettingsRead  Action = "settings.read"
	LibraryWrite  Action = "library.write"
	ScanStart     Action = "scan.start"
	ModelWrite    Action = "model.write"
	TagsWrite     Action = "tags.write"
	PrintedWrite  Action = "printed.write"
	MissingWrite  Action = "missing.write"
	UsersRead     Action = "users.read"
	UsersWrite    Action = "users.write"
	SelfWrite     Action = "self.write"
)

// Level is the role an Action needs.
type Level int

// Levels, weakest first.
const (
	Anyone Level = iota
	LoggedIn
	Admin
)

// Required returns the level a needs. Unknown actions need Admin.
func Required(a Action) Level {
	switch a {
	case PrintedWrite, TagsWrite, SelfWrite:
		return LoggedIn
	default:
		return Admin
	}
}

type ctxKey struct{}

// WithUser returns ctx carrying u.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// Current returns the user making r; the zero User when anonymous.
func Current(r *http.Request) User {
	u, _ := r.Context().Value(ctxKey{}).(User)
	return u
}

// Can reports whether u may perform a on resource. It is a variable so tests
// can swap in a denying implementation.
var Can = func(u User, a Action, resource any) bool {
	switch Required(a) {
	case Anyone:
		return true
	case LoggedIn:
		return u.LoggedIn()
	default:
		return u.LoggedIn() && u.IsAdmin
	}
}
