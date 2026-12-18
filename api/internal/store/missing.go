package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"modelshelf/api/internal/scan/detect"
	"modelshelf/api/internal/scan/match"
)

// ErrNotMissing means the model exists but its status is not missing.
var ErrNotMissing = errors.New("model is not missing")

// SuggestionInfo is a likely rename target of a missing model. Matched and
// Total are the fingerprint overlap sum(min) and union sum(max).
type SuggestionInfo struct {
	Model          ModelSummary
	Score          float64
	Matched, Total int
}

// MissingItem is a missing model with its best open rename suggestion.
type MissingItem struct {
	Model        ModelSummary
	MissingSince time.Time
	Suggestion   *SuggestionInfo
}

// ListMissing returns the missing models of active libraries, most recently
// missing first, each with its best non-dismissed suggestion whose candidate
// is still present.
func (s *Store) ListMissing(ctx context.Context) ([]MissingItem, error) {
	var since []time.Time
	// A missing row should always have missing_since; fall back to
	// updated_at so one bad row can't fail the whole list.
	models, err := querySummaries(ctx, s.Pool, `, coalesce(m.missing_since, m.updated_at)`,
		` where m.status = 'missing' order by m.missing_since desc nulls last, m.id desc`, nil,
		func(int) []any {
			since = append(since, time.Time{})
			return []any{&since[len(since)-1]}
		})
	if err != nil {
		return nil, err
	}
	out := make([]MissingItem, len(models))
	ids := make([]int64, len(models))
	for i, m := range models {
		out[i] = MissingItem{Model: m, MissingSince: since[i]}
		ids[i] = m.ID
	}
	if len(ids) == 0 {
		return out, nil
	}

	sugg, err := s.openSuggestions(ctx, ids)
	if err != nil || len(sugg) == 0 {
		return out, err
	}
	candIDs := make([]int64, 0, len(sugg))
	for _, sg := range sugg {
		candIDs = append(candIDs, sg.CandidateID)
	}
	cands, err := querySummaries(ctx, s.Pool, "", ` where m.id = any($1)`, []any{candIDs}, nil)
	if err != nil {
		return nil, err
	}
	byID := map[int64]ModelSummary{}
	for _, c := range cands {
		byID[c.ID] = c
	}
	fps, err := s.fingerprintsOf(ctx, append(candIDs, ids...))
	if err != nil {
		return nil, err
	}
	for i := range out {
		sg, ok := sugg[out[i].Model.ID]
		cand, found := byID[sg.CandidateID]
		if !ok || !found {
			continue
		}
		matched, total := match.Overlap(fps[sg.MissingID], fps[sg.CandidateID])
		out[i].Suggestion = &SuggestionInfo{Model: cand, Score: sg.Score, Matched: matched, Total: total}
	}
	return out, nil
}

// openSuggestions returns, per missing model, the best-scoring non-dismissed
// suggestion whose candidate is present in an active library.
func (s *Store) openSuggestions(ctx context.Context, missingIDs []int64) (map[int64]match.Suggestion, error) {
	rows, err := s.Pool.Query(ctx, `select rs.missing_model_id, rs.candidate_model_id, rs.score
		from rename_suggestions rs
		join models c on c.id = rs.candidate_model_id and c.status = 'present'
		join library_roots r on r.id = c.root_id and r.state = 'active'
		where not rs.dismissed and rs.missing_model_id = any($1)
		order by rs.score desc, rs.candidate_model_id`, missingIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]match.Suggestion{}
	for rows.Next() {
		var sg match.Suggestion
		if err := rows.Scan(&sg.MissingID, &sg.CandidateID, &sg.Score); err != nil {
			return nil, err
		}
		if _, ok := out[sg.MissingID]; !ok {
			out[sg.MissingID] = sg
		}
	}
	return out, rows.Err()
}

// fingerprintsOf builds the fingerprints of the given models from their file
// rows, like Fingerprints does.
func (s *Store) fingerprintsOf(ctx context.Context, ids []int64) (map[int64]match.Fingerprint, error) {
	rows, err := s.Pool.Query(ctx, `select model_id, rel_path, size, kind from files
		where model_id = any($1) and kind in ('model', 'archive')`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := map[int64][]detect.FileEntry{}
	for rows.Next() {
		var id int64
		var f detect.FileEntry
		var kind string
		if err := rows.Scan(&id, &f.RelPath, &f.Size, &kind); err != nil {
			return nil, err
		}
		f.Kind = detect.Kind(kind)
		files[id] = append(files[id], f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make(map[int64]match.Fingerprint, len(files))
	for id, fs := range files {
		out[id] = match.FingerprintOf(fs)
	}
	return out, nil
}

// modelStatus row-locks a model of an active library and returns its status,
// or ErrNotFound.
func modelStatus(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `select m.status from models m
		join library_roots r on r.id = m.root_id and r.state = 'active'
		where m.id = $1 for update of m`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return status, err
}

// Migrate moves the user data of missing model missingID onto present model
// targetID and deletes the missing record, in one transaction: tags are
// unioned, prints are copied keeping each person's earliest date, and the
// display name is copied only when the target has none. It returns
// ErrNotMissing when the source is not missing and ErrNotFound when either
// model is not visible or the target is not present.
func (s *Store) Migrate(ctx context.Context, missingID, targetID int64) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	st, err := modelStatus(ctx, tx, missingID)
	if err != nil {
		return err
	}
	if st != "missing" {
		return ErrNotMissing
	}
	if st, err := modelStatus(ctx, tx, targetID); err != nil {
		return err
	} else if st != "present" {
		return ErrNotFound
	}
	for _, q := range []string{
		`insert into model_tags (model_id, tag_id)
			select $2, tag_id from model_tags where model_id = $1 on conflict do nothing`,
		`insert into prints (model_id, user_id, printed_at)
			select $2, user_id, printed_at from prints where model_id = $1
			on conflict (model_id, user_id) do update
				set printed_at = least(prints.printed_at, excluded.printed_at)`,
		`update models t set display_name = src.display_name
			from models src where src.id = $1 and t.id = $2
				and t.display_name is null and src.display_name is not null`,
		// A pinned cover moves to the target's file with the same rel_path.
		`update models t set cover_file_id = tf.id, cover_pinned = true
			from models src join files sf on sf.id = src.cover_file_id
			join files tf on tf.model_id = $2 and tf.rel_path = sf.rel_path and tf.kind = 'image'
			where src.id = $1 and src.cover_pinned and t.id = $2 and not t.cover_pinned`,
	} {
		if _, err := tx.Exec(ctx, q, missingID, targetID); err != nil {
			return err
		}
	}
	// Cascades to the source's files, tags, prints and suggestions.
	if _, err := tx.Exec(ctx, `delete from models where id = $1`, missingID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DismissSuggestion marks the (missing, candidate) suggestion as not the same
// model; later scans keep it dismissed. ErrNotFound when there is no such pair
// on a visible active-library model.
func (s *Store) DismissSuggestion(ctx context.Context, missingID, candidateID int64) error {
	tag, err := s.Pool.Exec(ctx, `update rename_suggestions rs set dismissed = true
		from models m join library_roots r on r.id = m.root_id and r.state = 'active'
		where rs.missing_model_id = m.id and rs.missing_model_id = $1 and rs.candidate_model_id = $2`,
		missingID, candidateID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteMissing deletes a missing model record with its tags and prints.
// It returns ErrNotMissing for a model that is not missing.
func (s *Store) DeleteMissing(ctx context.Context, id int64) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	st, err := modelStatus(ctx, tx, id)
	if err != nil {
		return err
	}
	if st != "missing" {
		return ErrNotMissing
	}
	if _, err := tx.Exec(ctx, `delete from models where id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
