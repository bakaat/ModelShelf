package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// TagCount is a global tag with the number of visible present models using it.
type TagCount struct {
	Name  string
	Count int
}

// SetTags replaces the model's tags with names: trimmed, blanks dropped,
// deduped case-insensitively, keeping the first spelling. Missing global tags
// are created; an existing tag keeps its stored spelling. Tags left unused
// are not deleted. It returns the final names in the given order.
func (s *Store) SetTags(ctx context.Context, modelID int64, names []string) ([]string, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := lockVisibleModel(ctx, tx, modelID); err != nil {
		return nil, err
	}

	out := []string{}
	ids := []int64{}
	seenName, seenID := map[string]bool{}, map[int64]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		key := strings.ToLower(n)
		if n == "" || seenName[key] {
			continue
		}
		seenName[key] = true
		var id int64
		var stored string
		// The no-op update makes returning yield the existing row on conflict.
		if err := tx.QueryRow(ctx, `insert into tags (name) values ($1::text)
			on conflict (name, coalesce(owner_id, 0)) do update set name = tags.name
			returning id, name::text`, n).Scan(&id, &stored); err != nil {
			return nil, err
		}
		if seenID[id] { // equal under citext but not under strings.ToLower
			continue
		}
		seenID[id] = true
		ids = append(ids, id)
		out = append(out, stored)
	}
	if _, err := tx.Exec(ctx, `delete from model_tags where model_id = $1 and not (tag_id = any($2))`,
		modelID, ids); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into model_tags (model_id, tag_id)
		select $1, unnest($2::bigint[]) on conflict do nothing`, modelID, ids); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

// lockVisibleModel row-locks a model of an active library, or returns
// ErrNotFound.
func lockVisibleModel(ctx context.Context, tx pgx.Tx, id int64) error {
	var one int
	err := tx.QueryRow(ctx, `select 1 from models m
		join library_roots r on r.id = m.root_id and r.state = 'active'
		where m.id = $1 for update of m`, id).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ListTags returns all global tags ordered by name (case-insensitive), each
// with the number of present models in active libraries using it.
func (s *Store) ListTags(ctx context.Context) ([]TagCount, error) {
	rows, err := s.Pool.Query(ctx, `select t.name::text,
		(select count(*) from model_tags mt join models m on m.id = mt.model_id
			join library_roots r on r.id = m.root_id and r.state = 'active'
			where mt.tag_id = t.id and m.status = 'present')
		from tags t where t.owner_id is null order by t.name, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Name, &tc.Count); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// loadTags appends each model's tag names, ordered case-insensitively.
func loadTags(ctx context.Context, q queryer, ids []int64, idx map[int64]*ModelSummary) error {
	rows, err := q.Query(ctx, `select mt.model_id, t.name::text from model_tags mt
		join tags t on t.id = mt.tag_id where mt.model_id = any($1) order by t.name, t.id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		idx[id].Tags = append(idx[id].Tags, name)
	}
	return rows.Err()
}
