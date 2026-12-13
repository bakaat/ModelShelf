package store

import (
	"context"
	"time"
)

// MarkPrinted records that userID printed the model at at. Marking again
// overwrites the date. It returns ErrNotFound for a model that is not visible.
func (s *Store) MarkPrinted(ctx context.Context, modelID, userID int64, at time.Time) error {
	tag, err := s.Pool.Exec(ctx, `insert into prints (model_id, user_id, printed_at)
		select m.id, $2, $3 from models m
		join library_roots r on r.id = m.root_id and r.state = 'active'
		where m.id = $1
		on conflict (model_id, user_id) do update set printed_at = excluded.printed_at`,
		modelID, userID, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UnmarkPrinted removes userID's printed record for a visible model; a no-op
// when there is none or the model belongs to a removed library.
func (s *Store) UnmarkPrinted(ctx context.Context, modelID, userID int64) error {
	_, err := s.Pool.Exec(ctx, `delete from prints p
		using models m join library_roots r on r.id = m.root_id and r.state = 'active'
		where p.model_id = m.id and p.model_id = $1 and p.user_id = $2`, modelID, userID)
	return err
}

// loadPrints appends each model's printed records, earliest first.
func loadPrints(ctx context.Context, q queryer, ids []int64, idx map[int64]*ModelSummary) error {
	rows, err := q.Query(ctx, `select p.model_id, u.id, u.username, p.printed_at
		from prints p join users u on u.id = p.user_id
		where p.model_id = any($1) order by p.printed_at, u.id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var pb PrintedBy
		if err := rows.Scan(&id, &pb.UserID, &pb.Username, &pb.PrintedAt); err != nil {
			return err
		}
		idx[id].PrintedBy = append(idx[id].PrintedBy, pb)
	}
	return rows.Err()
}
