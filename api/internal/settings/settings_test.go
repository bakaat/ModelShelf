package settings

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"modelshelf/api/internal/db/testdb"
)

func noEnv(string) string { return "" }

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func TestDefaults(t *testing.T) {
	want := Values{
		ScanInterval:        time.Hour,
		ScanOnStart:         true,
		ScanWorkers:         2,
		PreviewMaxMB:        150,
		ModelSubdirNames:    []string{"files", "stl", "stls", "obj", "parts", "supported", "unsupported", "presupported", "models"},
		ModelSubdirContains: []string{},
		CORSOrigins:         []string{},
	}
	if got := Defaults(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
	s := NewStore(testdb.New(t), noEnv)
	eff, err := s.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(eff.Values, want) || len(eff.Locked) != 0 {
		t.Fatalf("Get on empty db: %+v", eff)
	}
}

func TestDBOverridesDefaults(t *testing.T) {
	ctx := context.Background()
	s := NewStore(testdb.New(t), noEnv)
	eff, err := s.Update(ctx, map[string]json.RawMessage{
		"scan_workers":          raw(`4`),
		"scan_interval":         raw(`"30m"`),
		"model_subdir_names":    raw(`[" Files ","STL"]`),
		"model_subdir_contains": raw(`[" Support ", "", "PRE_SUP"]`),
		"cors_origins":          raw(`["http://localhost:5173"]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if eff.Values.ScanWorkers != 4 {
		t.Fatalf("update result: %+v", eff.Values)
	}
	got, err := s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	v := got.Values
	if v.ScanWorkers != 4 || v.ScanInterval != 30*time.Minute || v.PreviewMaxMB != 150 ||
		!reflect.DeepEqual(v.ModelSubdirNames, []string{"files", "stl"}) ||
		!reflect.DeepEqual(v.ModelSubdirContains, []string{"support", "pre_sup"}) ||
		!reflect.DeepEqual(v.CORSOrigins, []string{"http://localhost:5173"}) {
		t.Fatalf("got %+v", v)
	}
}

func TestContainsMayBeEmpty(t *testing.T) {
	ctx := context.Background()
	s := NewStore(testdb.New(t), noEnv)
	for _, in := range []string{`[]`, `["", "  "]`} {
		eff, err := s.Update(ctx, map[string]json.RawMessage{"model_subdir_contains": raw(in)})
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if v := eff.Values.ModelSubdirContains; v == nil || len(v) != 0 {
			t.Fatalf("%s: got %#v", in, v)
		}
	}

	env := NewStore(testdb.New(t), envMap(map[string]string{"MODEL_SUBDIR_CONTAINS": " , "}))
	got, err := env.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v := got.Values.ModelSubdirContains; v == nil || len(v) != 0 || !got.Locked["model_subdir_contains"] {
		t.Fatalf("env: %#v locked %v", v, got.Locked)
	}

	b, err := json.Marshal(Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"model_subdir_contains":[]`) {
		t.Fatalf("json: %s", b)
	}
}

func TestScanIntervalDisabled(t *testing.T) {
	ctx := context.Background()
	s := NewStore(testdb.New(t), noEnv)
	for _, in := range []string{`"0"`, `"0s"`} {
		if _, err := s.Update(ctx, map[string]json.RawMessage{"scan_interval": raw(in)}); err != nil {
			t.Fatal(err)
		}
		got, _ := s.Get(ctx)
		if got.Values.ScanInterval != 0 {
			t.Fatalf("%s: got %v", in, got.Values.ScanInterval)
		}
	}
}

func TestValuesJSON(t *testing.T) {
	b, err := json.Marshal(Values{ScanInterval: 90 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["scan_interval"] != "1h30m0s" {
		t.Fatalf("scan_interval json: %v", m["scan_interval"])
	}
}

func TestEnvWinsAndLocks(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	if _, err := NewStore(pool, noEnv).Update(ctx, map[string]json.RawMessage{"scan_workers": raw(`4`)}); err != nil {
		t.Fatal(err)
	}
	s := NewStore(pool, envMap(map[string]string{"SCAN_WORKERS": "3"}))
	got, err := s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Values.ScanWorkers != 3 || !got.Locked["scan_workers"] || got.Locked["preview_max_mb"] {
		t.Fatalf("got %+v", got)
	}
	_, err = s.Update(ctx, map[string]json.RawMessage{"scan_workers": raw(`5`)})
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("want ErrLocked, got %v", err)
	}
	// A locked key rejects the whole patch: the unlocked key is not written.
	_, err = s.Update(ctx, map[string]json.RawMessage{"scan_workers": raw(`5`), "preview_max_mb": raw(`10`)})
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("want ErrLocked, got %v", err)
	}
	got, _ = NewStore(pool, noEnv).Get(ctx)
	if got.Values.PreviewMaxMB != 150 || got.Values.ScanWorkers != 4 {
		t.Fatalf("partial write: %+v", got.Values)
	}
}

func TestEnvParsing(t *testing.T) {
	s := NewStore(testdb.New(t), envMap(map[string]string{
		"SCAN_INTERVAL":         "0",
		"SCAN_ON_START":         "false",
		"PREVIEW_MAX_MB":        "20",
		"MODEL_SUBDIR_NAMES":    " A, b ,,",
		"MODEL_SUBDIR_CONTAINS": " Sup, ,X ",
		"CORS_ORIGINS":          "http://a.test, https://b.test",
	}))
	got, err := s.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	v := got.Values
	if v.ScanInterval != 0 || v.ScanOnStart || v.PreviewMaxMB != 20 || v.ScanWorkers != 2 ||
		!reflect.DeepEqual(v.ModelSubdirNames, []string{"a", "b"}) ||
		!reflect.DeepEqual(v.ModelSubdirContains, []string{"sup", "x"}) ||
		!reflect.DeepEqual(v.CORSOrigins, []string{"http://a.test", "https://b.test"}) {
		t.Fatalf("got %+v", v)
	}
	if len(got.Locked) != 6 {
		t.Fatalf("locked: %v", got.Locked)
	}
}

func TestEnvInvalid(t *testing.T) {
	for env, val := range map[string]string{
		"SCAN_WORKERS": "99", "SCAN_ON_START": "maybe", "SCAN_INTERVAL": "x",
		"PREVIEW_MAX_MB": "0", "CORS_ORIGINS": "not a url", "MODEL_SUBDIR_NAMES": " , ",
	} {
		s := NewStore(testdb.New(t), envMap(map[string]string{env: val}))
		_, err := s.Get(context.Background())
		var ve *ValidationError
		if !errors.As(err, &ve) || !strings.Contains(ve.Msg, env) {
			t.Errorf("%s=%q: got %v", env, val, err)
		}
	}
}

func TestValidation(t *testing.T) {
	ctx := context.Background()
	s := NewStore(testdb.New(t), noEnv)
	cases := map[string]map[string]json.RawMessage{
		"scan_workers":          {"scan_workers": raw(`0`)},
		"preview_max_mb":        {"preview_max_mb": raw(`-1`)},
		"scan_interval":         {"scan_interval": raw(`"abc"`)},
		"bogus":                 {"bogus": raw(`1`)},
		"setup_completed":       {"setup_completed": raw(`true`)},
		"scan_on_start":         {"scan_on_start": raw(`"yes"`)},
		"model_subdir_names":    {"model_subdir_names": raw(`[]`)},
		"model_subdir_contains": {"model_subdir_contains": raw(`"support"`)},
		"cors_origins":          {"cors_origins": raw(`["http://x.test/path"]`)},
	}
	for field, patch := range cases {
		_, err := s.Update(ctx, patch)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != field {
			t.Errorf("%s: got %v", field, err)
		}
	}
	// A bad key rejects the whole patch.
	_, err := s.Update(ctx, map[string]json.RawMessage{"scan_workers": raw(`8`), "preview_max_mb": raw(`0`)})
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("got %v", err)
	}
	got, _ := s.Get(ctx)
	if got.Values.ScanWorkers != 2 {
		t.Fatalf("partial write: %+v", got.Values)
	}
}

func TestSetupCompleted(t *testing.T) {
	ctx := context.Background()
	s := NewStore(testdb.New(t), noEnv)
	ok, err := s.SetupCompleted(ctx)
	if err != nil || ok {
		t.Fatalf("initial: %v %v", ok, err)
	}
	if err := s.MarkSetupCompleted(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkSetupCompleted(ctx); err != nil {
		t.Fatal(err)
	}
	ok, err = s.SetupCompleted(ctx)
	if err != nil || !ok {
		t.Fatalf("after: %v %v", ok, err)
	}
}

func TestValidateDoesNotWrite(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	s := NewStore(pool, envMap(map[string]string{"SCAN_WORKERS": "3"}))
	if err := s.Validate(map[string]json.RawMessage{"preview_max_mb": raw(`10`)}); err != nil {
		t.Fatalf("valid patch: %v", err)
	}
	if got, _ := s.Get(ctx); got.Values.PreviewMaxMB != 150 {
		t.Fatalf("Validate wrote: %+v", got.Values)
	}
	var ve *ValidationError
	if err := s.Validate(map[string]json.RawMessage{"preview_max_mb": raw(`0`)}); !errors.As(err, &ve) || ve.Field != "preview_max_mb" {
		t.Fatalf("want ValidationError for preview_max_mb, got %v", err)
	}
	if err := s.Validate(map[string]json.RawMessage{"nope": raw(`1`)}); !errors.As(err, &ve) || ve.Field != "nope" {
		t.Fatalf("want ValidationError for unknown key, got %v", err)
	}
	if err := s.Validate(map[string]json.RawMessage{"scan_workers": raw(`4`)}); !errors.Is(err, ErrLocked) {
		t.Fatalf("want ErrLocked, got %v", err)
	}
}

func TestCanonOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://x.lan:443":   "https://x.lan",
		"HTTP://X.LAN:80":     "http://x.lan",
		"http://x.lan:8080":   "http://x.lan:8080",
		"https://x.lan:80":    "https://x.lan:80",
		" https://[::1]:443 ": "https://[::1]",
		"null":                "null",
		"https://Models.Lan":  "https://models.lan",
	} {
		if got := CanonOrigin(in); got != want {
			t.Errorf("CanonOrigin(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFallbackKeepsEnvValues(t *testing.T) {
	env := map[string]string{"SCAN_INTERVAL": "0", "SCAN_ON_START": "false", "PREVIEW_MAX_MB": "42"}
	s := NewStore(nil, func(k string) string { return env[k] })
	eff := s.Fallback()
	if eff.Values.ScanInterval != 0 || eff.Values.ScanOnStart || eff.Values.PreviewMaxMB != 42 {
		t.Fatalf("fallback ignored env: %+v", eff.Values)
	}
	if d := Defaults(); eff.Values.ScanWorkers != d.ScanWorkers {
		t.Fatalf("unset value not defaulted: %+v", eff.Values)
	}
	bad := NewStore(nil, func(k string) string {
		if k == "SCAN_WORKERS" {
			return "nope"
		}
		return ""
	})
	if got := bad.Fallback().Values; got.ScanWorkers != Defaults().ScanWorkers {
		t.Fatalf("invalid env: %+v", got)
	}
}

func TestAllowSignup(t *testing.T) {
	ctx := context.Background()
	s := NewStore(testdb.New(t), noEnv)
	got, err := s.Get(ctx)
	if err != nil || got.Values.AllowSignup {
		t.Fatalf("default: %+v %v", got.Values, err)
	}
	eff, err := s.Update(ctx, map[string]json.RawMessage{"allow_signup": raw(`true`)})
	if err != nil || !eff.Values.AllowSignup {
		t.Fatalf("update: %+v %v", eff.Values, err)
	}
	if _, err := s.Update(ctx, map[string]json.RawMessage{"allow_signup": raw(`"yes"`)}); err == nil {
		t.Fatal("non-bool accepted")
	}
	locked := NewStore(testdb.New(t), envMap(map[string]string{"ALLOW_SIGNUP": "true"}))
	got, err = locked.Get(ctx)
	if err != nil || !got.Values.AllowSignup || !got.Locked["allow_signup"] {
		t.Fatalf("env: %+v %v", got, err)
	}
}
