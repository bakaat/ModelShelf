// Package store holds the Postgres-backed data access for Model Shelf.
package store

import (
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store wraps the connection pool.
type Store struct{ Pool *pgxpool.Pool }

var (
	// ErrOverlap means a library path equals, contains or sits inside another library.
	ErrOverlap = errors.New("library overlaps an existing library")
	// ErrNotFound means the requested row does not exist.
	ErrNotFound = errors.New("not found")
	// ErrNotCoverImage means the file is not an image of that model.
	ErrNotCoverImage = errors.New("file is not an image of this model")
	// ErrUsernameTaken means another user already has that username (any case).
	ErrUsernameTaken = errors.New("username taken")
)
