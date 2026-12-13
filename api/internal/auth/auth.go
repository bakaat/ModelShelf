// Package auth is the authorisation seam. v1 has no accounts: every request
// is the seeded "Local" user and every action is allowed. v2 replaces Current
// with session lookup and Can with real checks.
package auth

import "net/http"

// User is the caller of a request.
type User struct {
	ID       int64
	Username string
	IsAdmin  bool
}

// Action names a mutation that Can authorises.
type Action string

// Actions checked by mutating handlers.
const (
	SettingsWrite Action = "settings.write"
	LibraryWrite  Action = "library.write"
	ScanStart     Action = "scan.start"
	ModelWrite    Action = "model.write"
	TagsWrite     Action = "tags.write"
	PrintedWrite  Action = "printed.write"
	MissingWrite  Action = "missing.write"
)

// Local is the user seeded by the first migration (users.id 1).
var Local = User{ID: 1, Username: "Local", IsAdmin: true}

// Current returns the user making r. v1: always Local.
func Current(r *http.Request) User { return Local }

// Can reports whether u may perform a on resource. v1: always true. It is a
// variable so tests can swap in a denying implementation.
var Can = func(u User, a Action, resource any) bool { return true }
