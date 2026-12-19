package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"modelshelf/api/internal/db/testdb"
)

func TestCreateUserCaseInsensitiveUnique(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if _, err := s.CreateUser(ctx, "bob", "", "h", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, "Bob", "", "h", false); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("got %v", err)
	}
}

func TestUserByUsernameAnyCase(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if _, err := s.CreateUser(ctx, "bob", "Bob B", "hash1", false); err != nil {
		t.Fatal(err)
	}
	u, h, err := s.UserByUsername(ctx, "BOB")
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != "bob" || u.Name != "Bob B" || h != "hash1" {
		t.Fatalf("got %+v %q", u, h)
	}
	if _, _, err := s.UserByUsername(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestUpdateUserOwnCaseChange(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	u, _ := s.CreateUser(ctx, "bob", "", "h", false)
	n := "Bob"
	got, err := s.UpdateUser(ctx, u.ID, UserPatch{Username: &n})
	if err != nil || got.Username != "Bob" {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestUpdateUserTaken(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	s.CreateUser(ctx, "ann", "", "h", false)
	u, _ := s.CreateUser(ctx, "bob", "", "h", false)
	n := "ANN"
	if _, err := s.UpdateUser(ctx, u.ID, UserPatch{Username: &n}); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("got %v", err)
	}
}

func TestUpdateUserPartial(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	u, _ := s.CreateUser(ctx, "bob", "Bob", "h", false)
	empty, admin, ph := "", true, "h2"
	got, err := s.UpdateUser(ctx, u.ID, UserPatch{Name: &empty, IsAdmin: &admin, PINHash: &ph})
	if err != nil || got.Name != "" || !got.IsAdmin || got.Username != "bob" {
		t.Fatalf("got %+v %v", got, err)
	}
	if _, h, _ := s.UserByUsername(ctx, "bob"); h != "h2" {
		t.Fatalf("hash %q", h)
	}
}

func TestDeleteUserCascades(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	rootID := seedRoot(t, s)
	modelID := seedModel(t, s, rootID, "m1")
	u, _ := s.CreateUser(ctx, "bob", "", "h", false)
	if _, err := s.Pool.Exec(ctx, `insert into prints (model_id, user_id) values ($1,$2)`, modelID, u.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSession(ctx, u.ID, []byte("tok")); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.UserPrintCount(ctx, u.ID); n != 1 {
		t.Fatalf("print count %d", n)
	}
	if err := s.DeleteUser(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `select count(*) from prints where user_id = $1`, u.ID); n != 0 {
		t.Fatalf("prints left %d", n)
	}
	if n := count(t, s, `select count(*) from sessions where user_id = $1`, u.ID); n != 0 {
		t.Fatalf("sessions left %d", n)
	}
	if err := s.DeleteUser(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestClaimOwnerReusesRow1(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	seedModel(t, s, seedRoot(t, s), "m1")
	if ok, _ := s.OwnerExists(ctx); ok {
		t.Fatal("owner before claim")
	}
	if _, err := s.Owner(ctx); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.ClaimOwner(ctx, tx, "Ann", "Ann A", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if u.ID != 1 || !u.IsOwner || !u.IsAdmin || u.Username != "Ann" || u.Name != "Ann A" {
		t.Fatalf("got %+v", u)
	}
	if n, _ := s.UserPrintCount(ctx, 1); n != 1 {
		t.Fatalf("prints %d", n)
	}
	if o, err := s.Owner(ctx); err != nil || o.ID != 1 {
		t.Fatalf("owner %+v %v", o, err)
	}
	if ok, _ := s.OwnerExists(ctx); !ok {
		t.Fatal("no owner after claim")
	}
}

func TestClaimOwnerInsertsWhenRow1Gone(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if _, err := s.Pool.Exec(ctx, `delete from users where id = 1`); err != nil {
		t.Fatal(err)
	}
	tx, _ := s.Pool.Begin(ctx)
	u, err := s.ClaimOwner(ctx, tx, "Ann", "", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if u.ID == 1 || !u.IsOwner || !u.IsAdmin {
		t.Fatalf("got %+v", u)
	}
}

func claim(t *testing.T, s *Store, username, hash string) error {
	t.Helper()
	ctx := context.Background()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := s.ClaimOwner(ctx, tx, username, "", hash); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func TestClaimOwnerTwiceRefused(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if err := claim(t, s, "Ann", "h1"); err != nil {
		t.Fatal(err)
	}
	if err := claim(t, s, "Bob", "h2"); !errors.Is(err, ErrOwnerExists) {
		t.Fatalf("second claim: %v", err)
	}
	u, hash, err := s.UserByUsername(ctx, "Ann")
	if err != nil || u.ID != 1 || hash != "h1" || !u.IsOwner {
		t.Fatalf("row 1 changed: %+v %q %v", u, hash, err)
	}
	if _, _, err := s.UserByUsername(ctx, "Bob"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Bob exists: %v", err)
	}
}

func TestClaimOwnerRefusedWhenAnotherRowIsOwner(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if _, err := s.Pool.Exec(ctx, `insert into users (username, password_hash, is_admin, is_owner) values ('boss', 'h', true, true)`); err != nil {
		t.Fatal(err)
	}
	if err := claim(t, s, "Ann", "h2"); !errors.Is(err, ErrOwnerExists) {
		t.Fatalf("claim: %v", err)
	}
	if u, _, err := s.UserByUsername(ctx, "Local"); err != nil || u.IsOwner {
		t.Fatalf("row 1 changed: %+v %v", u, err)
	}
}

func TestListUsersOwnerFirst(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	s.CreateUser(ctx, "zed", "", "h", false)
	s.CreateUser(ctx, "Amy", "", "h", false)
	tx, _ := s.Pool.Begin(ctx)
	s.ClaimOwner(ctx, tx, "Owner", "", "h")
	tx.Commit(ctx)
	us, err := s.ListUsers(ctx)
	if err != nil || len(us) != 3 || us[0].Username != "Owner" || us[1].Username != "Amy" || us[2].Username != "zed" {
		t.Fatalf("got %+v %v", us, err)
	}
}

func TestSessionRoundTrip(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	tok := []byte("tokenhash")
	if err := s.CreateSession(ctx, testdb.LocalUserID, tok); err != nil {
		t.Fatal(err)
	}
	u, seen, err := s.SessionUser(ctx, tok)
	if err != nil || u.ID != testdb.LocalUserID || seen.IsZero() {
		t.Fatalf("got %+v %v %v", u, seen, err)
	}
	if err := s.TouchSession(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SessionUser(ctx, tok); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestPruneSessions(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	s.CreateSession(ctx, testdb.LocalUserID, []byte("old"))
	s.CreateSession(ctx, testdb.LocalUserID, []byte("new"))
	if _, err := s.Pool.Exec(ctx, `update sessions set last_seen_at = now() - interval '2 days' where token_hash = 'old'`); err != nil {
		t.Fatal(err)
	}
	n, err := s.PruneSessions(ctx, time.Now().Add(-24*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("pruned %d %v", n, err)
	}
	if _, _, err := s.SessionUser(ctx, []byte("new")); err != nil {
		t.Fatal(err)
	}
}

func seedRoot(t *testing.T, s *Store) int64 {
	t.Helper()
	lib, err := s.AddLibrary(context.Background(), "/lib", "lib")
	if err != nil {
		t.Fatal(err)
	}
	return lib.ID
}
