package store

import (
	"context"
	"errors"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"modelshelf/api/internal/scan/detect"
)

// SyncResult counts what SyncLibrary did. NewIDs and ChangedIDs list the
// models whose file rows were written (for thumbnailing).
type SyncResult struct {
	Found, New, Changed, Reappeared int
	NewIDs, ChangedIDs              []int64
}

type fileSig struct {
	size  int64
	micro int64 // mtime in µs, the precision Postgres stores
}

type existingModel struct {
	id      int64
	missing bool
	files   map[string]fileSig
}

// SyncLibrary upserts the folders, models and files of one library root as
// found by scan scanID. Models whose (path, size, mtime) file set is unchanged
// only get last_seen_scan_id updated; missing models that are found again are
// marked present. It does not mark anything missing (see MarkMissing).
// It returns ErrNotFound, writing nothing, when the root no longer exists or
// is not active.
func (s *Store) SyncLibrary(ctx context.Context, scanID, rootID int64, models []detect.ModelDir) (SyncResult, error) {
	var res SyncResult
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// The share lock keeps the root from being removed or deleted until commit.
	var state string
	err = tx.QueryRow(ctx, `select state from library_roots where id = $1 for share`, rootID).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && state != "active") {
		return res, ErrNotFound
	}
	if err != nil {
		return res, err
	}

	folders, err := syncFolders(ctx, tx, rootID, models)
	if err != nil {
		return res, err
	}
	existing, err := loadExisting(ctx, tx, rootID)
	if err != nil {
		return res, err
	}

	var touched []int64 // unchanged models: only last_seen (and un-missing)
	for _, m := range models {
		res.Found++
		var folderID *int64
		if id, ok := folders[m.Folder]; ok {
			folderID = &id
		}
		old, ok := existing[m.RelPath]
		if !ok {
			var id int64
			if err := tx.QueryRow(ctx, `insert into models
				(root_id, rel_path, dir_name, folder_id, first_seen_scan_id, last_seen_scan_id)
				values ($1, $2, $3, $4, $5, $5) returning id`,
				rootID, m.RelPath, m.DirName, folderID, scanID).Scan(&id); err != nil {
				return res, err
			}
			if err := writeFiles(ctx, tx, id, m.Files); err != nil {
				return res, err
			}
			res.New++
			res.NewIDs = append(res.NewIDs, id)
			continue
		}
		if old.missing {
			res.Reappeared++
		}
		if sameFiles(old.files, m.Files) {
			touched = append(touched, old.id)
			continue
		}
		if _, err := tx.Exec(ctx, `update models set last_seen_scan_id = $2, folder_id = $3,
			status = 'present', missing_since = null, updated_at = now() where id = $1`,
			old.id, scanID, folderID); err != nil {
			return res, err
		}
		if err := writeFiles(ctx, tx, old.id, m.Files); err != nil {
			return res, err
		}
		res.Changed++
		res.ChangedIDs = append(res.ChangedIDs, old.id)
	}
	if len(touched) > 0 {
		if _, err := tx.Exec(ctx, `update models set last_seen_scan_id = $1,
			status = 'present', missing_since = null where id = any($2)`, scanID, touched); err != nil {
			return res, err
		}
	}
	return res, tx.Commit(ctx)
}

// syncFolders inserts every ancestor folder of the models that is not stored
// yet and returns path -> id for all folders of the root. The root level ""
// is not a folder.
func syncFolders(ctx context.Context, tx pgx.Tx, rootID int64, models []detect.ModelDir) (map[string]int64, error) {
	ids := map[string]int64{}
	rows, err := tx.Query(ctx, `select path, id from folders where root_id = $1`, rootID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p string
		var id int64
		if err := rows.Scan(&p, &id); err != nil {
			rows.Close()
			return nil, err
		}
		ids[p] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	need := map[string]bool{}
	for _, m := range models {
		for p := m.Folder; p != "" && p != "."; p = parentOf(p) {
			if _, ok := ids[p]; !ok {
				need[p] = true
			}
		}
	}
	paths := make([]string, 0, len(need))
	for p := range need {
		paths = append(paths, p)
	}
	// Parents before children: fewer separators first.
	sort.Slice(paths, func(i, j int) bool {
		di, dj := strings.Count(paths[i], "/"), strings.Count(paths[j], "/")
		if di != dj {
			return di < dj
		}
		return paths[i] < paths[j]
	})
	for _, p := range paths {
		var parent *int64
		if pp := parentOf(p); pp != "" {
			id := ids[pp]
			parent = &id
		}
		var id int64
		if err := tx.QueryRow(ctx, `insert into folders (root_id, path, parent_id)
			values ($1, $2, $3) returning id`, rootID, p, parent).Scan(&id); err != nil {
			return nil, err
		}
		ids[p] = id
	}
	return ids, nil
}

func parentOf(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}

func loadExisting(ctx context.Context, tx pgx.Tx, rootID int64) (map[string]*existingModel, error) {
	rows, err := tx.Query(ctx, `select m.id, m.rel_path, m.status, f.rel_path, f.size, f.mtime
		from models m left join files f on f.model_id = m.id
		where m.root_id = $1`, rootID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*existingModel{}
	for rows.Next() {
		var id int64
		var rel, status string
		var frel *string
		var size *int64
		var mtime *time.Time
		if err := rows.Scan(&id, &rel, &status, &frel, &size, &mtime); err != nil {
			return nil, err
		}
		em := out[rel]
		if em == nil {
			em = &existingModel{id: id, missing: status == "missing", files: map[string]fileSig{}}
			out[rel] = em
		}
		if frel != nil {
			em.files[*frel] = fileSig{*size, mtime.UnixMicro()}
		}
	}
	return out, rows.Err()
}

func sameFiles(old map[string]fileSig, files []detect.FileEntry) bool {
	if len(old) != len(files) {
		return false
	}
	for _, f := range files {
		if old[f.RelPath] != (fileSig{f.Size, f.ModTime.UnixMicro()}) {
			return false
		}
	}
	return true
}

// coverOf picks the first image whose basename contains "cover" or "main"
// (case-insensitive), else the first image; files are sorted by RelPath.
func coverOf(files []detect.FileEntry) string {
	first := ""
	for _, f := range files {
		if f.Kind != detect.KindImage {
			continue
		}
		base := strings.ToLower(path.Base(f.RelPath))
		if strings.Contains(base, "cover") || strings.Contains(base, "main") {
			return f.RelPath
		}
		if first == "" {
			first = f.RelPath
		}
	}
	return first
}

// writeFiles makes the model's file rows equal files, then sets total_size
// and cover_file_id. A file whose size or mtime changed loses its thumb_key.
func writeFiles(ctx context.Context, tx pgx.Tx, modelID int64, files []detect.FileEntry) error {
	n := len(files)
	rels, kinds := make([]string, n), make([]string, n)
	sizes, mtimes := make([]int64, n), make([]time.Time, n)
	var total int64
	for i, f := range files {
		rels[i], kinds[i], sizes[i] = f.RelPath, string(f.Kind), f.Size
		mtimes[i] = f.ModTime.Truncate(time.Microsecond)
		total += f.Size
	}
	if _, err := tx.Exec(ctx, `delete from files where model_id = $1 and not (rel_path = any($2))`,
		modelID, rels); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into files (model_id, rel_path, kind, size, mtime)
		select $1, r, k, s, m from unnest($2::text[], $3::text[], $4::bigint[], $5::timestamptz[]) as t(r, k, s, m)
		on conflict (model_id, rel_path) do update set kind = excluded.kind, size = excluded.size,
			mtime = excluded.mtime,
			thumb_key = case when files.size = excluded.size and files.mtime = excluded.mtime
				then files.thumb_key end`,
		modelID, rels, kinds, sizes, mtimes); err != nil {
		return err
	}
	// A cover the user pinned stays while its file row exists; a deleted file
	// already nulled cover_file_id (FK), so the automatic choice returns.
	_, err := tx.Exec(ctx, `update models set total_size = $2,
		cover_pinned = cover_pinned and cover_file_id is not null,
		cover_file_id = case when cover_pinned and cover_file_id is not null then cover_file_id
			else (select id from files where model_id = $1 and rel_path = $3) end
		where id = $1`, modelID, total, coverOf(files))
	return err
}

// MarkMissing marks the root's present models that scan scanID did not see as
// missing and returns how many it marked. It marks nothing when the root is
// not active.
func (s *Store) MarkMissing(ctx context.Context, scanID, rootID int64) (int, error) {
	tag, err := s.Pool.Exec(ctx, `update models set status = 'missing', missing_since = now()
		where root_id = $1 and status = 'present' and last_seen_scan_id is distinct from $2
			and exists (select 1 from library_roots where id = $1 and state = 'active')`,
		rootID, scanID)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// ImageFile is an image row of a model, for thumbnailing.
type ImageFile struct {
	ID    int64
	Root  string // library root path
	Rel   string // path relative to Root: model rel_path joined with file rel_path
	Size  int64
	MTime time.Time
	// ThumbKey is the stored key, "" when none.
	ThumbKey string
}

// ImagesForThumbs returns all images of present models of a library, ordered
// by file ID.
func (s *Store) ImagesForThumbs(ctx context.Context, rootID int64) ([]ImageFile, error) {
	rows, err := s.Pool.Query(ctx, `select f.id, r.path, m.rel_path, f.rel_path, f.size, f.mtime, coalesce(f.thumb_key, '')
		from files f join models m on m.id = f.model_id join library_roots r on r.id = m.root_id
		where m.root_id = $1 and m.status = 'present' and f.kind = 'image'
			and lower(f.rel_path) not like '%.avif' -- Go cannot decode AVIF
		order by f.id`, rootID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ImageFile
	for rows.Next() {
		var f ImageFile
		var modelRel, fileRel string
		if err := rows.Scan(&f.ID, &f.Root, &modelRel, &fileRel, &f.Size, &f.MTime, &f.ThumbKey); err != nil {
			return nil, err
		}
		f.Rel = path.Join(modelRel, fileRel)
		out = append(out, f)
	}
	return out, rows.Err()
}

// SetThumbKey stores the thumbnail key of a file.
func (s *Store) SetThumbKey(ctx context.Context, fileID int64, key string) error {
	_, err := s.Pool.Exec(ctx, `update files set thumb_key = nullif($2, '') where id = $1`, fileID, key)
	return err
}
