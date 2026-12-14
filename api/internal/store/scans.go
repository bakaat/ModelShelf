package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"modelshelf/api/internal/scan/detect"
	"modelshelf/api/internal/scan/match"
)

// ScanStatus is one row of the scans table.
type ScanStatus struct {
	ID         int64
	Status     string // running|ok|failed
	StartedAt  time.Time
	FinishedAt *time.Time
	// ModelsMissing counts models newly marked missing by this scan.
	ModelsFound, ModelsNew, ModelsMissing int
	Error                                 string
}

// BeginScan inserts a running scan and returns its ID.
func (s *Store) BeginScan(ctx context.Context) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into scans default values returning id`).Scan(&id)
	return id, err
}

// FinishScan records the outcome of scan id and sets finished_at.
func (s *Store) FinishScan(ctx context.Context, id int64, st ScanStatus) error {
	tag, err := s.Pool.Exec(ctx, `update scans set finished_at = now(), status = $2,
		models_found = $3, models_new = $4, models_missing = $5, error = nullif($6, '')
		where id = $1`, id, st.Status, st.ModelsFound, st.ModelsNew, st.ModelsMissing, st.Error)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// FailRunningScans marks every running scan failed with reason. Call it
// only while holding the scan lock, so no live scan is affected.
func (s *Store) FailRunningScans(ctx context.Context, reason string) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `update scans set status = 'failed', finished_at = now(), error = $1
		where status = 'running'`, reason)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// LatestScan returns the most recent scan, or nil when there is none.
func (s *Store) LatestScan(ctx context.Context) (*ScanStatus, error) {
	var st ScanStatus
	err := s.Pool.QueryRow(ctx, `select id, status, started_at, finished_at,
		models_found, models_new, models_missing, coalesce(error, '')
		from scans order by id desc limit 1`).Scan(&st.ID, &st.Status, &st.StartedAt, &st.FinishedAt,
		&st.ModelsFound, &st.ModelsNew, &st.ModelsMissing, &st.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// SetLibraryStatus sets last_status (ok|unreachable|never) and, when scanID
// is non-nil, last_scan_id.
func (s *Store) SetLibraryStatus(ctx context.Context, rootID int64, status string, scanID *int64) error {
	tag, err := s.Pool.Exec(ctx, `update library_roots
		set last_status = $2, last_scan_id = coalesce($3, last_scan_id) where id = $1`, rootID, status, scanID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Fingerprints returns a candidate per model with the given status
// (present|missing) in active libraries, built from its model and archive
// file rows. Sorted by model ID.
func (s *Store) Fingerprints(ctx context.Context, status string) ([]match.Candidate, error) {
	rows, err := s.Pool.Query(ctx, `select m.id, f.rel_path, f.size, f.kind
		from models m
		join library_roots r on r.id = m.root_id and r.state = 'active'
		left join files f on f.model_id = m.id and f.kind in ('model', 'archive')
		where m.status = $1
		order by m.id`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []match.Candidate
	var files []detect.FileEntry
	var cur int64
	flush := func() {
		if cur != 0 {
			out = append(out, match.Candidate{ModelID: cur, FP: match.FingerprintOf(files)})
		}
		files = files[:0]
	}
	for rows.Next() {
		var id int64
		var rel, kind *string
		var size *int64
		if err := rows.Scan(&id, &rel, &size, &kind); err != nil {
			return nil, err
		}
		if id != cur {
			flush()
			cur = id
		}
		if rel != nil {
			files = append(files, detect.FileEntry{RelPath: *rel, Size: *size, Kind: detect.Kind(*kind)})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	flush()
	return out, nil
}

// DismissedPairs returns the dismissed (missing, candidate) suggestion pairs.
func (s *Store) DismissedPairs(ctx context.Context) (map[[2]int64]bool, error) {
	rows, err := s.Pool.Query(ctx, `select missing_model_id, candidate_model_id
		from rename_suggestions where dismissed`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[[2]int64]bool{}
	for rows.Next() {
		var m, c int64
		if err := rows.Scan(&m, &c); err != nil {
			return nil, err
		}
		out[[2]int64{m, c}] = true
	}
	return out, rows.Err()
}

// ReplaceSuggestions replaces all non-dismissed suggestions with sugg.
// Dismissed pairs are kept and stay dismissed even if sugg contains them.
func (s *Store) ReplaceSuggestions(ctx context.Context, sugg []match.Suggestion) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `delete from rename_suggestions where not dismissed`); err != nil {
		return err
	}
	for _, sg := range sugg {
		if _, err := tx.Exec(ctx, `insert into rename_suggestions (missing_model_id, candidate_model_id, score)
			values ($1, $2, $3) on conflict do nothing`, sg.MissingID, sg.CandidateID, sg.Score); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
