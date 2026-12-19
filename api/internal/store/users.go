package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// User is an account. The PIN hash is never part of it.
type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	IsAdmin  bool   `json:"is_admin"`
	IsOwner  bool   `json:"is_owner"`
}

// UserPatch holds the fields UpdateUser changes; nil fields are kept.
// An empty Name clears the name.
type UserPatch struct {
	Username, Name, PINHash *string
	IsAdmin                 *bool
}

const userCols = `id, username::text, coalesce(name, ''), is_admin, is_owner`

func scanUser(row pgx.Row, extra ...any) (User, error) {
	var u User
	dest := append([]any{&u.ID, &u.Username, &u.Name, &u.IsAdmin, &u.IsOwner}, extra...)
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// ErrOwnerExists means an owner already exists (the users_one_owner index).
var ErrOwnerExists = errors.New("an owner already exists")

// mapUserErr turns the username and one-owner unique violations into
// ErrUsernameTaken and ErrOwnerExists.
func mapUserErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		switch pe.ConstraintName {
		case "users_username_key":
			return ErrUsernameTaken
		case "users_one_owner":
			return ErrOwnerExists
		}
	}
	return err
}

// CreateUser inserts a non-owner user.
func (s *Store) CreateUser(ctx context.Context, username, name, pinHash string, isAdmin bool) (User, error) {
	u, err := scanUser(s.Pool.QueryRow(ctx,
		`insert into users (username, name, password_hash, is_admin) values ($1, nullif($2, ''), $3, $4)
		returning `+userCols, username, name, pinHash, isAdmin))
	return u, mapUserErr(err)
}

// UserByUsername finds a user by username in any case.
func (s *Store) UserByUsername(ctx context.Context, username string) (u User, pinHash string, err error) {
	var h *string
	u, err = scanUser(s.Pool.QueryRow(ctx,
		`select `+userCols+`, password_hash from users where username = $1`, username), &h)
	if h != nil {
		pinHash = *h
	}
	return u, pinHash, err
}

// UserByID returns the user with that id.
func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `select `+userCols+` from users where id = $1`, id))
}

// ListUsers returns all users, owner first, then by username.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.Pool.Query(ctx,
		`select `+userCols+` from users order by is_owner desc, lower(username), id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.Name, &u.IsAdmin, &u.IsOwner); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateUser applies the non-nil fields of p.
func (s *Store) UpdateUser(ctx context.Context, id int64, p UserPatch) (User, error) {
	u, err := scanUser(s.Pool.QueryRow(ctx,
		`update users set
			username = coalesce($2::text, username::text)::citext,
			name = case when $3::text is null then name else nullif($3::text, '') end,
			password_hash = coalesce($4::text, password_hash),
			is_admin = coalesce($5::boolean, is_admin)
		where id = $1 returning `+userCols, id, p.Username, p.Name, p.PINHash, p.IsAdmin))
	return u, mapUserErr(err)
}

// DeleteUser removes the user; prints and sessions cascade.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	tag, err := s.Pool.Exec(ctx, `delete from users where id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UserPrintCount returns how many models the user has marked printed.
func (s *Store) UserPrintCount(ctx context.Context, id int64) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `select count(*) from prints where user_id = $1`, id).Scan(&n)
	return n, err
}

// Owner returns the owner, or ErrNotFound when there is none.
func (s *Store) Owner(ctx context.Context) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `select `+userCols+` from users where is_owner`))
}

// OwnerExists reports whether an owner has been claimed.
func (s *Store) OwnerExists(ctx context.Context) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `select exists (select 1 from users where is_owner)`).Scan(&ok)
	return ok, err
}

// ClaimOwner makes the owner inside tx. It reuses row 1 (the pre-accounts
// "Local" user, keeping its prints) and inserts a new row when that is gone.
// It never overwrites an existing owner: ErrOwnerExists instead, even when
// two claims race (the second one's update re-checks "not is_owner").
func (s *Store) ClaimOwner(ctx context.Context, tx pgx.Tx, username, name, pinHash string) (User, error) {
	u, err := scanUser(tx.QueryRow(ctx,
		`update users set username = $1, name = nullif($2, ''), password_hash = $3,
			is_admin = true, is_owner = true
		where id = 1 and not is_owner returning `+userCols, username, name, pinHash))
	if errors.Is(err, ErrNotFound) {
		u, err = scanUser(tx.QueryRow(ctx,
			`insert into users (username, name, password_hash, is_admin, is_owner)
			values ($1, nullif($2, ''), $3, true, true) returning `+userCols, username, name, pinHash))
	}
	return u, mapUserErr(err)
}

// CreateSession stores a session for the hashed token.
func (s *Store) CreateSession(ctx context.Context, userID int64, tokenHash []byte) error {
	_, err := s.Pool.Exec(ctx, `insert into sessions (token_hash, user_id) values ($1, $2)`, tokenHash, userID)
	return err
}

// SessionUser returns the session's user and when the session was last seen.
func (s *Store) SessionUser(ctx context.Context, tokenHash []byte) (u User, lastSeen time.Time, err error) {
	u, err = scanUser(s.Pool.QueryRow(ctx,
		`select u.id, u.username::text, coalesce(u.name, ''), u.is_admin, u.is_owner, s.last_seen_at
		from sessions s join users u on u.id = s.user_id where s.token_hash = $1`, tokenHash), &lastSeen)
	return u, lastSeen, err
}

// TouchSession sets last_seen_at to now.
func (s *Store) TouchSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.Pool.Exec(ctx, `update sessions set last_seen_at = now() where token_hash = $1`, tokenHash)
	return err
}

// DeleteSession removes a session; a missing one is not an error.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.Pool.Exec(ctx, `delete from sessions where token_hash = $1`, tokenHash)
	return err
}

// PruneSessions deletes sessions last seen before the given time.
func (s *Store) PruneSessions(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `delete from sessions where last_seen_at < $1`, before)
	return tag.RowsAffected(), err
}
