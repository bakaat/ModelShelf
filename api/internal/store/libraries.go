package store

import (
	"context"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"

	"modelshelf/api/internal/fsafe"
)

// Library is a library root with scan summary data.
type Library struct {
	ID         int64
	Path       string
	Label      string
	State      string // active|removed
	LastStatus string // ok|unreachable|never
	LastScanAt *time.Time
	ModelCount int
	TotalSize  int64 // bytes, present models only
	CreatedAt  time.Time
	RemovedAt  *time.Time
}

// DeleteCounts is what deleting a library's data removes.
type DeleteCounts struct{ Models, TagLinks, Prints int }

const libraryCols = `
select r.id, r.path, coalesce(r.label, ''), r.state, r.last_status,
       coalesce(s.finished_at, s.started_at),
       (select count(*) from models m where m.root_id = r.id and m.status = 'present'),
       (select coalesce(sum(m.total_size), 0)::bigint from models m where m.root_id = r.id and m.status = 'present'),
       r.created_at, r.removed_at
from library_roots r
left join scans s on s.id = r.last_scan_id`

// queryer is satisfied by both the pool and a transaction.
type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func queryLibraries(ctx context.Context, q queryer, where string, args ...any) ([]Library, error) {
	rows, err := q.Query(ctx, libraryCols+where+` order by r.path`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Library{}
	for rows.Next() {
		var l Library
		if err := rows.Scan(&l.ID, &l.Path, &l.Label, &l.State, &l.LastStatus,
			&l.LastScanAt, &l.ModelCount, &l.TotalSize, &l.CreatedAt, &l.RemovedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ListLibraries returns all libraries, removed ones included.
func (s *Store) ListLibraries(ctx context.Context) ([]Library, error) {
	return queryLibraries(ctx, s.Pool, "")
}

// ActiveLibraries returns libraries with state active.
func (s *Store) ActiveLibraries(ctx context.Context) ([]Library, error) {
	return queryLibraries(ctx, s.Pool, ` where r.state = 'active'`)
}

// AddLibrary registers absPath as a library. A removed library with the same
// path is re-activated (same ID, data intact). Any other overlap, removed
// libraries included, returns ErrOverlap.
func (s *Store) AddLibrary(ctx context.Context, absPath, label string) (Library, error) {
	path := filepath.Clean(absPath)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Library{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// The row lock below cannot guard an empty table, so serialise adds too.
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(7302)`); err != nil {
		return Library{}, err
	}
	rows, err := tx.Query(ctx, `select id, path, state from library_roots for update`)
	if err != nil {
		return Library{}, err
	}
	var sameID int64
	overlap := false
	for rows.Next() {
		var id int64
		var p, state string
		if err := rows.Scan(&id, &p, &state); err != nil {
			rows.Close()
			return Library{}, err
		}
		switch {
		case p == path && state == "removed":
			sameID = id
		case fsafe.Overlaps(p, path):
			overlap = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Library{}, err
	}
	if overlap {
		return Library{}, ErrOverlap
	}

	var id int64
	if sameID != 0 {
		err = tx.QueryRow(ctx, `update library_roots
			set state = 'active', removed_at = null, label = nullif($2, '')
			where id = $1 returning id`, sameID, label).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `insert into library_roots (path, label)
			values ($1, nullif($2, '')) returning id`, path, label).Scan(&id)
	}
	if err != nil {
		return Library{}, err
	}
	libs, err := queryLibraries(ctx, tx, ` where r.id = $1`, id)
	if err != nil {
		return Library{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Library{}, err
	}
	return libs[0], nil
}

// RenameLibrary sets the label.
func (s *Store) RenameLibrary(ctx context.Context, id int64, label string) error {
	tag, err := s.Pool.Exec(ctx, `update library_roots set label = nullif($2, '') where id = $1`, id, label)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RemoveLibrary marks the library removed and keeps all its rows.
func (s *Store) RemoveLibrary(ctx context.Context, id int64) error {
	tag, err := s.Pool.Exec(ctx, `update library_roots
		set state = 'removed', removed_at = coalesce(removed_at, now()) where id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func deleteCounts(ctx context.Context, q queryer, id int64) (DeleteCounts, error) {
	var exists bool
	if err := q.QueryRow(ctx, `select exists (select 1 from library_roots where id = $1)`, id).Scan(&exists); err != nil {
		return DeleteCounts{}, err
	}
	if !exists {
		return DeleteCounts{}, ErrNotFound
	}
	var c DeleteCounts
	err := q.QueryRow(ctx, `select
		(select count(*) from models where root_id = $1),
		(select count(*) from model_tags mt join models m on m.id = mt.model_id where m.root_id = $1),
		(select count(*) from prints p join models m on m.id = p.model_id where m.root_id = $1)`,
		id).Scan(&c.Models, &c.TagLinks, &c.Prints)
	return c, err
}

// DeleteLibraryCounts reports what DeleteLibraryData would remove.
func (s *Store) DeleteLibraryCounts(ctx context.Context, id int64) (DeleteCounts, error) {
	return deleteCounts(ctx, s.Pool, id)
}

// DeleteLibraryData deletes the library row; models, files, folders, tag
// links and prints cascade. Global tag rows remain.
func (s *Store) DeleteLibraryData(ctx context.Context, id int64) (DeleteCounts, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return DeleteCounts{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	c, err := deleteCounts(ctx, tx, id)
	if err != nil {
		return DeleteCounts{}, err
	}
	if _, err := tx.Exec(ctx, `delete from library_roots where id = $1`, id); err != nil {
		return DeleteCounts{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeleteCounts{}, err
	}
	return c, nil
}
