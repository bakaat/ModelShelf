package config

import (
	"net/url"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadBootstrapDefaults(t *testing.T) {
	b, err := LoadBootstrap(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := "postgres://modelshelf:@postgres:5432/modelshelf?sslmode=disable"
	if b.DatabaseURL != want {
		t.Errorf("DatabaseURL = %q, want %q", b.DatabaseURL, want)
	}
	if b.MountBase != "/libraries" || b.DataPath != "/data" || b.ListenAddr != ":8080" || b.LogLevel != "info" {
		t.Errorf("string defaults wrong: %+v", b)
	}
	if b.PUID != 99 || b.PGID != 100 || b.Umask != 0o022 {
		t.Errorf("numeric defaults wrong: %+v", b)
	}
	if b.DBHost != "postgres" || b.DBName != "modelshelf" {
		t.Errorf("DBHost/DBName = %q/%q", b.DBHost, b.DBName)
	}
}

func TestLoadBootstrapDatabaseURLWins(t *testing.T) {
	b, err := LoadBootstrap(env(map[string]string{"DATABASE_URL": "postgres://a:b@h:1/d", "DB_HOST": "x"}))
	if err != nil {
		t.Fatal(err)
	}
	if b.DatabaseURL != "postgres://a:b@h:1/d" || b.DBHost != "h" || b.DBName != "d" {
		t.Errorf("got %+v", b)
	}
}

func TestLoadBootstrapEscapesPassword(t *testing.T) {
	const pw = "p@ss:/w#rd"
	b, err := LoadBootstrap(env(map[string]string{"DB_PASSWORD": pw}))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(b.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := u.User.Password()
	if got != pw {
		t.Errorf("password = %q, want %q", got, pw)
	}
}

func TestLoadBootstrapInvalid(t *testing.T) {
	for _, c := range []struct{ k, v string }{{"PUID", "abc"}, {"PGID", "x"}, {"UMASK", "999"}, {"DB_PORT", "abc"}, {"DB_PORT", "70000"}} {
		_, err := LoadBootstrap(env(map[string]string{c.k: c.v}))
		if err == nil || !strings.Contains(err.Error(), c.k) {
			t.Errorf("%s=%s: err = %v, want error naming %s", c.k, c.v, err, c.k)
		}
	}
}

func TestLoadBootstrapErrorRedactsPassword(t *testing.T) {
	const secret = "SuperSecretPW99"
	_, err := LoadBootstrap(env(map[string]string{
		"DATABASE_URL": "postgres://user:" + secret + "@host:bad port/db",
	}))
	if err == nil {
		t.Fatal("expected error for malformed DATABASE_URL")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked password: %v", err)
	}
}
