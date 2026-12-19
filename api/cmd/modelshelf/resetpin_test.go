package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/db"
	"modelshelf/api/internal/store"
)

type pinEnv struct {
	st  *store.Store
	env func(string) string
}

// newPinEnv migrates an isolated schema and returns a store on it plus the
// getenv that points resetPIN at the same schema.
func newPinEnv(t *testing.T) pinEnv {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	dsn := isolatedDSN(t, base)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"DATABASE_URL": dsn, "MOUNT_BASE": t.TempDir(), "DATA_PATH": t.TempDir()}
	return pinEnv{st: &store.Store{Pool: pool}, env: func(k string) string { return env[k] }}
}

func (e pinEnv) owner(t *testing.T, username, pin string) store.User {
	t.Helper()
	ctx := context.Background()
	h, err := auth.HashPIN(pin)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := e.st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	u, err := e.st.ClaimOwner(ctx, tx, username, "", h)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return u
}

func (e pinEnv) pinOK(t *testing.T, username, pin string) bool {
	t.Helper()
	_, h, err := e.st.UserByUsername(context.Background(), username)
	if err != nil {
		t.Fatal(err)
	}
	return auth.CheckPIN(h, pin)
}

func runReset(e pinEnv, stdin string, args ...string) (code int, out, errOut string) {
	var o, er bytes.Buffer
	code = resetPIN(context.Background(), args, e.env, strings.NewReader(stdin), &o, &er)
	return code, o.String(), er.String()
}

func TestResetPINOwnerDefault(t *testing.T) {
	e := newPinEnv(t)
	e.owner(t, "Alice", "1111")
	code, out, errOut := runReset(e, "", "2222")
	if code != 0 || out != "PIN reset for Alice.\n" || errOut != "" {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if !e.pinOK(t, "alice", "2222") || e.pinOK(t, "alice", "1111") {
		t.Fatal("pin not replaced")
	}
}

func TestResetPINUserAnyCase(t *testing.T) {
	e := newPinEnv(t)
	e.owner(t, "Alice", "1111")
	h, _ := auth.HashPIN("3333")
	if _, err := e.st.CreateUser(context.Background(), "Bob", "", h, false); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runReset(e, "", "--user", "bOB", "4444")
	if code != 0 || out != "PIN reset for Bob.\n" || errOut != "" {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if !e.pinOK(t, "Bob", "4444") || !e.pinOK(t, "Alice", "1111") {
		t.Fatal("wrong user changed")
	}
}

func TestResetPINFromStdinTwice(t *testing.T) {
	e := newPinEnv(t)
	e.owner(t, "Alice", "1111")
	code, out, errOut := runReset(e, "5555\n5555\n")
	if code != 0 || !strings.HasSuffix(out, "PIN reset for Alice.\n") || !strings.Contains(out, "New PIN: ") || !strings.Contains(out, "Repeat PIN: ") || errOut != "" {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if strings.Contains(out, "5555") {
		t.Fatal("pin echoed")
	}
	if !e.pinOK(t, "Alice", "5555") {
		t.Fatal("pin not set")
	}
}

func TestResetPINMismatch(t *testing.T) {
	e := newPinEnv(t)
	e.owner(t, "Alice", "1111")
	code, _, errOut := runReset(e, "5555\n6666\n")
	if code != 1 || errOut != "PINs do not match\n" {
		t.Fatalf("code %d err %q", code, errOut)
	}
	if !e.pinOK(t, "Alice", "1111") {
		t.Fatal("pin changed")
	}
}

func TestResetPINInvalid(t *testing.T) {
	e := newPinEnv(t)
	e.owner(t, "Alice", "1111")
	code, _, errOut := runReset(e, "", "12ab")
	if code != 1 || errOut != "PIN must be exactly 4 digits\n" {
		t.Fatalf("code %d err %q", code, errOut)
	}
}

func TestResetPINUnknownUser(t *testing.T) {
	e := newPinEnv(t)
	e.owner(t, "Alice", "1111")
	code, _, errOut := runReset(e, "", "--user", "nobody", "2222")
	if code != 1 || errOut != "unknown user nobody\n" {
		t.Fatalf("code %d err %q", code, errOut)
	}
}

func TestResetPINNoOwner(t *testing.T) {
	e := newPinEnv(t)
	code, _, errOut := runReset(e, "", "2222")
	if code != 1 || errOut != "no owner yet: finish setup first\n" {
		t.Fatalf("code %d err %q", code, errOut)
	}
}

func TestResetPINUnreachableDB(t *testing.T) {
	env := map[string]string{
		"DATABASE_URL": "postgres://x:y@127.0.0.1:" + closedPort(t) + "/z?sslmode=disable",
		"MOUNT_BASE":   t.TempDir(), "DATA_PATH": t.TempDir(),
	}
	var o, er bytes.Buffer
	code := resetPIN(context.Background(), []string{"2222"}, func(k string) string { return env[k] }, strings.NewReader(""), &o, &er)
	if code != 1 || er.Len() == 0 || strings.Contains(er.String(), "y@") {
		t.Fatalf("code %d err %q", code, er.String())
	}
}

func TestResetPINKeepsSessions(t *testing.T) {
	e := newPinEnv(t)
	u := e.owner(t, "Alice", "1111")
	_, hash, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := e.st.CreateSession(ctx, u.ID, hash); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runReset(e, "", "2222"); code != 0 {
		t.Fatalf("code %d err %q", code, errOut)
	}
	got, _, err := e.st.SessionUser(ctx, hash)
	if err != nil || got.ID != u.ID {
		t.Fatalf("session lost: %v %+v", err, got)
	}
}
