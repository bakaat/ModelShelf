// Package settings stores app settings in the database, with environment
// variables taking precedence and locking the field.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Values are the user-editable app settings.
type Values struct {
	ScanInterval        time.Duration `json:"scan_interval"` // Go duration string in JSON; "0" disables
	ScanOnStart         bool          `json:"scan_on_start"`
	ScanWorkers         int           `json:"scan_workers"`   // 1..16
	PreviewMaxMB        int           `json:"preview_max_mb"` // 1..10000
	ModelSubdirNames    []string      `json:"model_subdir_names"`
	ModelSubdirContains []string      `json:"model_subdir_contains"` // may be empty
	CORSOrigins         []string      `json:"cors_origins"`
	AllowSignup         bool          `json:"allow_signup"`
}

// MarshalJSON renders scan_interval as a Go duration string.
func (v Values) MarshalJSON() ([]byte, error) {
	type alias Values
	return json.Marshal(struct {
		ScanInterval string `json:"scan_interval"`
		alias
	}{ScanInterval: v.ScanInterval.String(), alias: alias(v)})
}

// Defaults returns the built-in settings.
func Defaults() Values {
	return Values{
		ScanInterval:        time.Hour,
		ScanOnStart:         true,
		ScanWorkers:         2,
		PreviewMaxMB:        150,
		ModelSubdirNames:    []string{"files", "stl", "stls", "obj", "parts", "supported", "unsupported", "presupported", "models"},
		ModelSubdirContains: []string{},
		CORSOrigins:         []string{},
	}
}

// Effective is the resolved settings plus the keys fixed by environment.
type Effective struct {
	Values Values          `json:"values"`
	Locked map[string]bool `json:"locked"`
}

// ErrLocked is returned by Update when a patched key is set by environment.
var ErrLocked = errors.New("setting is set by environment")

// ValidationError names the invalid field.
type ValidationError struct{ Field, Msg string }

func (e ValidationError) Error() string { return e.Field + ": " + e.Msg }

const setupKey = "setup_completed"

type field struct {
	key, env string
	// kind selects env parsing: "duration", "bool", "int" or "list".
	kind string
	// apply validates raw JSON and, on success, stores it into v.
	apply func(v *Values, raw json.RawMessage) error
}

func bad(msg string, args ...any) error { return fmt.Errorf(msg, args...) }

func intField(key, env string, min, max int, dst func(*Values) *int) field {
	return field{key, env, "int", func(v *Values, raw json.RawMessage) error {
		var n int
		if err := json.Unmarshal(raw, &n); err != nil {
			return bad("must be an integer")
		}
		if n < min || n > max {
			return bad("must be between %d and %d", min, max)
		}
		*dst(v) = n
		return nil
	}}
}

func listField(key, env string, dst func(*Values) *[]string, norm func([]string) ([]string, error)) field {
	return field{key, env, "list", func(v *Values, raw json.RawMessage) error {
		var l []string
		if err := json.Unmarshal(raw, &l); err != nil {
			return bad("must be a list of strings")
		}
		l, err := norm(l)
		if err != nil {
			return err
		}
		*dst(v) = l
		return nil
	}}
}

func normSubdirs(l []string) ([]string, error) {
	out := []string{}
	for _, s := range l {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, bad("must not be empty")
	}
	return out, nil
}

// normContains is normSubdirs without the non-empty rule: the contains list
// may be empty.
func normContains(l []string) ([]string, error) {
	out := []string{}
	for _, s := range l {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

// CanonOrigin lowercases an http(s) origin and drops its default port, so
// "HTTPS://X:443" matches the browser's "https://x". Anything else is only
// lowercased.
func CanonOrigin(o string) string {
	o = strings.ToLower(strings.TrimSpace(o))
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		return o
	}
	host := u.Host
	if (u.Scheme == "http" && u.Port() == "80") || (u.Scheme == "https" && u.Port() == "443") {
		host = strings.TrimSuffix(host, ":"+u.Port())
	}
	return u.Scheme + "://" + host
}

func normOrigins(l []string) ([]string, error) {
	out := []string{}
	for _, s := range l {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return nil, bad("%q is not an http(s) origin", s)
		}
		out = append(out, CanonOrigin(u.Scheme+"://"+u.Host))
	}
	return out, nil
}

var fields = []field{
	{"scan_interval", "SCAN_INTERVAL", "duration", func(v *Values, raw json.RawMessage) error {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return bad("must be a duration string such as \"1h\"")
		}
		d, err := time.ParseDuration(strings.TrimSpace(s))
		if err != nil || d < 0 {
			return bad("must be a non-negative duration such as \"1h\" or \"0\"")
		}
		v.ScanInterval = d
		return nil
	}},
	{"scan_on_start", "SCAN_ON_START", "bool", func(v *Values, raw json.RawMessage) error {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return bad("must be true or false")
		}
		v.ScanOnStart = b
		return nil
	}},
	{"allow_signup", "ALLOW_SIGNUP", "bool", func(v *Values, raw json.RawMessage) error {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return bad("must be true or false")
		}
		v.AllowSignup = b
		return nil
	}},
	intField("scan_workers", "SCAN_WORKERS", 1, 16, func(v *Values) *int { return &v.ScanWorkers }),
	intField("preview_max_mb", "PREVIEW_MAX_MB", 1, 10000, func(v *Values) *int { return &v.PreviewMaxMB }),
	listField("model_subdir_names", "MODEL_SUBDIR_NAMES", func(v *Values) *[]string { return &v.ModelSubdirNames }, normSubdirs),
	listField("model_subdir_contains", "MODEL_SUBDIR_CONTAINS", func(v *Values) *[]string { return &v.ModelSubdirContains }, normContains),
	listField("cors_origins", "CORS_ORIGINS", func(v *Values) *[]string { return &v.CORSOrigins }, normOrigins),
}

func fieldByKey(key string) *field {
	for i := range fields {
		if fields[i].key == key {
			return &fields[i]
		}
	}
	return nil
}

// envRaw converts an env string to the JSON form that field.apply expects.
func (f field) envRaw(s string) (json.RawMessage, error) {
	var val any
	switch f.kind {
	case "duration":
		val = strings.TrimSpace(s)
	case "bool":
		b, err := strconv.ParseBool(strings.TrimSpace(s))
		if err != nil {
			return nil, bad("must be true or false")
		}
		val = b
	case "int":
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return nil, bad("must be an integer")
		}
		val = n
	default:
		l := []string{}
		for _, p := range strings.Split(s, ",") {
			if p = strings.TrimSpace(p); p != "" {
				l = append(l, p)
			}
		}
		val = l
	}
	return json.Marshal(val)
}

// Store reads and writes settings.
type Store struct {
	pool   *pgxpool.Pool
	getenv func(string) string
}

// NewStore builds a Store. getenv is usually os.Getenv.
func NewStore(pool *pgxpool.Pool, getenv func(string) string) *Store {
	return &Store{pool: pool, getenv: getenv}
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func load(ctx context.Context, q queryer) (map[string]json.RawMessage, error) {
	rows, err := q.Query(ctx, `select key, value from settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]json.RawMessage{}
	for rows.Next() {
		var k string
		var v []byte
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) resolve(stored map[string]json.RawMessage) (Effective, error) {
	eff := Effective{Values: Defaults(), Locked: map[string]bool{}}
	for _, f := range fields {
		if e := strings.TrimSpace(s.getenv(f.env)); e != "" {
			raw, err := f.envRaw(e)
			if err == nil {
				err = f.apply(&eff.Values, raw)
			}
			if err != nil {
				return Effective{}, &ValidationError{Field: f.key, Msg: f.env + ": " + err.Error()}
			}
			eff.Locked[f.key] = true
			continue
		}
		if raw, ok := stored[f.key]; ok {
			if err := f.apply(&eff.Values, raw); err != nil {
				return Effective{}, fmt.Errorf("stored setting %s: %w", f.key, err)
			}
		}
	}
	return eff, nil
}

// Fallback returns defaults overlaid with environment values, for when the
// database cannot be read: env-set values (e.g. SCAN_INTERVAL=0) still
// hold. If an env value is invalid, it returns plain defaults.
func (s *Store) Fallback() Effective {
	eff, err := s.resolve(nil)
	if err != nil {
		return Effective{Values: Defaults(), Locked: map[string]bool{}}
	}
	return eff
}

// Get returns settings with precedence defaults < database < environment.
func (s *Store) Get(ctx context.Context) (Effective, error) {
	stored, err := load(ctx, s.pool)
	if err != nil {
		return Effective{}, err
	}
	return s.resolve(stored)
}

// Validate checks patch as Update would, without writing: it returns a
// *ValidationError for an unknown key or invalid value, else ErrLocked when
// any key is set by environment.
func (s *Store) Validate(patch map[string]json.RawMessage) error {
	var scratch Values
	for key, raw := range patch {
		f := fieldByKey(key)
		if f == nil {
			return &ValidationError{Field: key, Msg: "unknown setting"}
		}
		if err := f.apply(&scratch, raw); err != nil {
			return &ValidationError{Field: key, Msg: err.Error()}
		}
	}
	for key := range patch {
		if strings.TrimSpace(s.getenv(fieldByKey(key).env)) != "" {
			return fmt.Errorf("%w: %s", ErrLocked, key)
		}
	}
	return nil
}

// Update validates the whole patch, then writes it atomically. It returns
// ErrLocked when any key is set by environment.
func (s *Store) Update(ctx context.Context, patch map[string]json.RawMessage) (Effective, error) {
	if err := s.Validate(patch); err != nil {
		return Effective{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Effective{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for key, raw := range patch {
		if _, err := tx.Exec(ctx, `insert into settings (key, value) values ($1, $2)
			on conflict (key) do update set value = excluded.value, updated_at = now()`, key, []byte(raw)); err != nil {
			return Effective{}, err
		}
	}
	stored, err := load(ctx, tx)
	if err != nil {
		return Effective{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Effective{}, err
	}
	return s.resolve(stored)
}

// SetupCompleted reports whether first-run setup has finished.
func (s *Store) SetupCompleted(ctx context.Context) (bool, error) {
	var done bool
	err := s.pool.QueryRow(ctx, `select coalesce((select (value = 'true'::jsonb) from settings where key = $1), false)`, setupKey).Scan(&done)
	return done, err
}

// MarkSetupCompleted records that first-run setup has finished.
func (s *Store) MarkSetupCompleted(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, markSetupSQL, setupKey)
	return err
}

// MarkSetupCompletedTx is MarkSetupCompleted inside tx.
func (s *Store) MarkSetupCompletedTx(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, markSetupSQL, setupKey)
	return err
}

const markSetupSQL = `insert into settings (key, value) values ($1, 'true'::jsonb)
	on conflict (key) do update set value = excluded.value, updated_at = now()`
