package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"modelshelf/api/internal/db/testdb"
)

// closedPort reserves an unused loopback port and closes it immediately so
// Postgres connections fail fast instead of hanging.
func closedPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func waitListenAddr(t *testing.T, r io.Reader) string {
	t.Helper()
	ch := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			if addr, ok := strings.CutPrefix(sc.Text(), "listening on "); ok {
				ch <- addr
				return
			}
		}
		close(ch)
	}()
	select {
	case addr, ok := <-ch:
		if !ok || addr == "" {
			t.Fatal("stdout closed before listening line")
		}
		return addr
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for listening address")
		return ""
	}
}

func TestRunServesHealthBeforeDB(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pr, pw := io.Pipe()
	defer pr.Close()
	env := map[string]string{
		"DATABASE_URL": "postgres://modelshelf:modelshelf@" + closedPort(t) + "/modelshelf?sslmode=disable",
		"LISTEN_ADDR":  "127.0.0.1:0",
		"MOUNT_BASE":   t.TempDir(),
		"DATA_PATH":    t.TempDir(),
		"LOG_LEVEL":    "error",
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, func(k string) string { return env[k] }, pw)
		_ = pw.Close()
	}()

	addr := waitListenAddr(t, pr)
	resp, err := http.Get("http://" + addr + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		Status string `json:"status"`
		DB     bool   `json:"db"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if body.Status != "db_unavailable" || body.DB {
		t.Fatalf("health = %+v, want db_unavailable", body)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run did not exit within 2s after cancel")
	}
}

func isolatedDSN(t *testing.T, baseDSN string) string {
	t.Helper()
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	schema := "test_main_" + hex.EncodeToString(b[:])
	testdb.EnsureCitext(t, baseDSN)
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, baseDSN)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "create schema "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "drop schema if exists "+schema+" cascade")
		admin.Close()
	})
	u, err := url.Parse(baseDSN)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema+",public")
	u.RawQuery = q.Encode()
	return u.String()
}

func TestRunConnectsDBAndBecomesReady(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	dsn = isolatedDSN(t, dsn)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pr, pw := io.Pipe()
	defer pr.Close()
	dataDir := t.TempDir()
	env := map[string]string{
		"DATABASE_URL":  dsn,
		"LISTEN_ADDR":   "127.0.0.1:0",
		"MOUNT_BASE":    t.TempDir(),
		"DATA_PATH":     dataDir,
		"LOG_LEVEL":     "error",
		"SCAN_ON_START": "false",
		"SCAN_INTERVAL": "0",
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, func(k string) string { return env[k] }, pw)
		_ = pw.Close()
	}()

	addr := waitListenAddr(t, pr)
	deadline := time.Now().Add(5 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/api/health")
		if err == nil {
			var body struct {
				Status string `json:"status"`
				DB     bool   `json:"db"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&body)
			_ = resp.Body.Close()
			if body.Status == "ok" && body.DB {
				ready = true
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatal("health never became db=true")
	}
	if _, err := os.Stat(dataDir + "/thumbs"); err != nil {
		t.Fatalf("thumbs dir not created: %v", err)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not exit within 3s after cancel")
	}
}

// isolatedDSN must leave citext in public before the migrations run;
// otherwise 0001 creates it inside the throwaway schema, racing testdb in
// other packages and vanishing with the schema's drop cascade.
func TestIsolatedDSNPutsCitextInPublic(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	isolatedDSN(t, dsn)
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	var schema string
	err = conn.QueryRow(context.Background(),
		`select n.nspname from pg_extension e join pg_namespace n on n.oid = e.extnamespace where e.extname = 'citext'`).Scan(&schema)
	if err != nil || schema != "public" {
		t.Fatalf("citext schema %q, err %v; want public", schema, err)
	}
}
