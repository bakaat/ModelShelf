package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/config"
	"modelshelf/api/internal/db"
	"modelshelf/api/internal/store"
)

const resetPINUsage = "usage: modelshelf reset-pin [--user <username>] [<pin>]"

// resetPIN replaces a user's PIN straight in the database, for an owner who
// forgot theirs. It never migrates, listens or touches files, and keeps
// existing sessions. It returns the process exit code.
func resetPIN(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	fail := func(msg string) int {
		_, _ = fmt.Fprintln(stderr, msg)
		return 1
	}

	fs := flag.NewFlagSet("reset-pin", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	username := fs.String("user", "", "username to reset (default: the owner)")
	if err := fs.Parse(args); err != nil || fs.NArg() > 1 {
		return fail(resetPINUsage)
	}

	var pin string
	if fs.NArg() == 1 {
		pin = fs.Arg(0)
	} else {
		var err error
		if pin, err = promptPIN(stdin, stdout); err != nil {
			return fail(err.Error())
		}
	}
	if !auth.ValidPIN(pin) {
		return fail("PIN must be exactly 4 digits")
	}
	hash, err := auth.HashPIN(pin)
	if err != nil {
		return fail("hash PIN: " + err.Error())
	}

	boot, err := config.LoadBootstrap(getenv)
	if err != nil {
		return fail(err.Error())
	}
	dbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := db.Open(dbCtx, boot.DatabaseURL, db.RetryPolicy{Initial: 500 * time.Millisecond, Max: 2 * time.Second},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		return fail("cannot reach the database")
	}
	defer pool.Close()
	st := &store.Store{Pool: pool}

	var u store.User
	if *username == "" {
		u, err = st.Owner(dbCtx)
		if errors.Is(err, store.ErrNotFound) {
			return fail("no owner yet: finish setup first")
		}
	} else {
		u, _, err = st.UserByUsername(dbCtx, *username)
		if errors.Is(err, store.ErrNotFound) {
			return fail("unknown user " + *username)
		}
	}
	if err != nil {
		return fail("database error: " + err.Error())
	}
	if _, err := st.UpdateUser(dbCtx, u.ID, store.UserPatch{PINHash: &hash}); err != nil {
		return fail("database error: " + err.Error())
	}
	_, _ = fmt.Fprintf(stdout, "PIN reset for %s.\n", u.Username)
	return 0
}

// promptPIN asks twice, without echo when stdin is a terminal.
func promptPIN(stdin io.Reader, stdout io.Writer) (string, error) {
	var read func() (string, error)
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		read = func() (string, error) {
			b, err := term.ReadPassword(int(f.Fd()))
			_, _ = fmt.Fprintln(stdout)
			return string(b), err
		}
	} else {
		br := bufio.NewReader(stdin)
		read = func() (string, error) {
			line, err := br.ReadString('\n')
			if err != nil && line == "" {
				return "", err
			}
			return strings.TrimRight(line, "\r\n"), nil
		}
	}
	ask := func(label string) (string, error) {
		_, _ = fmt.Fprint(stdout, label)
		return read()
	}
	first, err := ask("New PIN: ")
	if err != nil {
		return "", fmt.Errorf("read PIN: %w", err)
	}
	second, err := ask("Repeat PIN: ")
	if err != nil {
		return "", fmt.Errorf("read PIN: %w", err)
	}
	if first != second {
		return "", errors.New("PINs do not match")
	}
	return first, nil
}
