package store

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// PrintedBy is one person's printed record of a model.
type PrintedBy struct {
	UserID    int64
	Username  string
	PrintedAt time.Time
}

// ModelSummary is a model as shown in lists.
type ModelSummary struct {
	ID           int64
	Name         string // display_name, else dir_name
	DirName      string
	Folder       string // folder path relative to the library, "" at the root
	LibraryID    int64
	LibraryLabel string
	Status       string // present|missing
	Tags         []string
	PrintedBy    []PrintedBy
	CoverFileID  *int64
	FileCount    int
	TotalSize    int64
	HasZip       bool // the model has at least one archive file
	CreatedAt    time.Time
}

// FileInfo is one file of a model; RelPath is relative to the model dir.
type FileInfo struct {
	ID      int64
	RelPath string
	Kind    string
	Size    int64
	ModTime time.Time
}

// ModelDetail is a model with its on-disk path and files.
type ModelDetail struct {
	ModelSummary
	AbsPath     string
	LibraryPath string // the library root
	RelPath     string // the model dir relative to LibraryPath, slash-separated
	DisplayName *string
	Files       []FileInfo
}

// ListQuery filters, sorts and pages ListModels.
type ListQuery struct {
	Q         string // case-insensitive substring of name, dir name or a tag name
	LibraryID int64  // 0 = all
	Folder    string // the folder and its subfolders
	Tags      []string
	Printed   *bool  // printed by anyone / by no one (or by PrintedBy, when set)
	PrintedBy int64  // user id Printed is about; 0 = anyone
	Status    string // present|missing; "" = present
	Sort      string // name|-name|added|-added|size|-size; default -added
	Page      int    // default 1
	PerPage   int    // default 48, max 200
}

// Page is one page of a list.
type Page[T any] struct {
	Items         []T
	Total         int
	Page, PerPage int
}

const (
	defaultPerPage = 48
	maxPerPage     = 200
)

// visibleModels joins models to their active library; removed libraries are
// never shown.
const visibleModels = `
from models m
join library_roots r on r.id = m.root_id and r.state = 'active'
left join folders fo on fo.id = m.folder_id`

const summaryCols = `select m.id, coalesce(m.display_name, m.dir_name), m.dir_name,
	coalesce(fo.path, ''), m.root_id, coalesce(r.label, ''), m.status, m.cover_file_id,
	(select count(*) from files f where f.model_id = m.id), m.total_size,
	exists (select 1 from files f where f.model_id = m.id and f.kind = 'archive'),
	m.created_at`

var sortOrders = map[string]string{
	"name":   `lower(coalesce(m.display_name, m.dir_name)), m.id`,
	"-name":  `lower(coalesce(m.display_name, m.dir_name)) desc, m.id desc`,
	"added":  `m.created_at, m.id`,
	"-added": `m.created_at desc, m.id desc`,
	"size":   `m.total_size, m.id`,
	"-size":  `m.total_size desc, m.id desc`,
}

// sqlArgs collects positional query arguments.
type sqlArgs []any

func (a *sqlArgs) add(v any) string {
	*a = append(*a, v)
	return "$" + strconv.Itoa(len(*a))
}

// querySummaries runs summaryCols plus extra columns over visibleModels and
// fills tags and printers. scanExtra returns the destinations of the extra
// columns for row i (nil when there are none).
func querySummaries(ctx context.Context, q queryer, extraCols, tail string, args []any,
	scanExtra func(i int) []any) ([]ModelSummary, error) {
	rows, err := q.Query(ctx, summaryCols+extraCols+visibleModels+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModelSummary{}
	for rows.Next() {
		var m ModelSummary
		dest := []any{&m.ID, &m.Name, &m.DirName, &m.Folder, &m.LibraryID, &m.LibraryLabel,
			&m.Status, &m.CoverFileID, &m.FileCount, &m.TotalSize, &m.HasZip, &m.CreatedAt}
		if scanExtra != nil {
			dest = append(dest, scanExtra(len(out))...)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		m.Tags, m.PrintedBy = []string{}, []PrintedBy{}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, fillUserData(ctx, q, out)
}

// fillUserData loads tags and printed records for ms.
func fillUserData(ctx context.Context, q queryer, ms []ModelSummary) error {
	if len(ms) == 0 {
		return nil
	}
	idx := make(map[int64]*ModelSummary, len(ms))
	ids := make([]int64, len(ms))
	for i := range ms {
		idx[ms[i].ID], ids[i] = &ms[i], ms[i].ID
	}
	if err := loadTags(ctx, q, ids, idx); err != nil {
		return err
	}
	return loadPrints(ctx, q, ids, idx)
}

// ListModels returns one page of visible models matching q.
func (s *Store) ListModels(ctx context.Context, q ListQuery) (Page[ModelSummary], error) {
	page := Page[ModelSummary]{Page: max(q.Page, 1), PerPage: q.PerPage}
	if page.PerPage <= 0 {
		page.PerPage = defaultPerPage
	}
	page.PerPage = min(page.PerPage, maxPerPage)

	var args sqlArgs
	where := listWhere(q, &args)
	if err := s.Pool.QueryRow(ctx, `select count(*)`+visibleModels+where, args...).Scan(&page.Total); err != nil {
		return page, err
	}
	order, ok := sortOrders[q.Sort]
	if !ok {
		order = sortOrders["-added"]
	}
	tail := where + ` order by ` + order +
		` limit ` + args.add(page.PerPage) + ` offset ` + args.add((page.Page-1)*page.PerPage)
	items, err := querySummaries(ctx, s.Pool, "", tail, args, nil)
	page.Items = items
	return page, err
}

func listWhere(q ListQuery, args *sqlArgs) string {
	status := "present"
	if q.Status == "missing" {
		status = "missing"
	}
	conds := []string{`m.status = ` + args.add(status)}
	if q.LibraryID != 0 {
		conds = append(conds, `m.root_id = `+args.add(q.LibraryID))
	}
	if f := strings.Trim(q.Folder, "/"); f != "" {
		p := args.add(f)
		conds = append(conds, `(fo.path = `+p+` or starts_with(fo.path, `+p+` || '/'))`)
	}
	if tags := normTags(q.Tags); len(tags) > 0 {
		conds = append(conds, `(select count(*) from model_tags mt join tags t on t.id = mt.tag_id
			where mt.model_id = m.id and t.owner_id is null and lower(t.name::text) = any(`+
			args.add(tags)+`::text[])) = `+args.add(len(tags)))
	}
	if q.Printed != nil {
		if q.PrintedBy != 0 {
			conds = append(conds, `exists (select 1 from prints p where p.model_id = m.id and p.user_id = `+
				args.add(q.PrintedBy)+`) = `+args.add(*q.Printed))
		} else {
			conds = append(conds, `exists (select 1 from prints p where p.model_id = m.id) = `+args.add(*q.Printed))
		}
	}
	if s := strings.TrimSpace(q.Q); s != "" {
		p := `lower(` + args.add(s) + `::text)`
		conds = append(conds, `(strpos(lower(coalesce(m.display_name, m.dir_name)), `+p+`) > 0
			or strpos(lower(m.dir_name), `+p+`) > 0
			or exists (select 1 from model_tags mt join tags t on t.id = mt.tag_id
				where mt.model_id = m.id and strpos(lower(t.name::text), `+p+`) > 0))`)
	}
	return ` where ` + strings.Join(conds, ` and `)
}

// normTags trims, lower-cases and dedupes tag filter names.
func normTags(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// GetModel returns a visible model (present or missing) with its files.
func (s *Store) GetModel(ctx context.Context, id int64) (ModelDetail, error) {
	var d ModelDetail
	ms, err := querySummaries(ctx, s.Pool, `, r.path, m.rel_path, m.display_name`,
		` where m.id = $1`, []any{id}, func(int) []any { return []any{&d.LibraryPath, &d.RelPath, &d.DisplayName} })
	if err != nil {
		return d, err
	}
	if len(ms) == 0 {
		return d, ErrNotFound
	}
	d.ModelSummary = ms[0]
	d.AbsPath = filepath.Join(d.LibraryPath, filepath.FromSlash(d.RelPath))

	rows, err := s.Pool.Query(ctx, `select id, rel_path, kind, size, mtime from files
		where model_id = $1 order by rel_path`, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	d.Files = []FileInfo{}
	for rows.Next() {
		var f FileInfo
		if err := rows.Scan(&f.ID, &f.RelPath, &f.Kind, &f.Size, &f.ModTime); err != nil {
			return d, err
		}
		d.Files = append(d.Files, f)
	}
	return d, rows.Err()
}

// GetFile returns a file of a visible model with its library root path and
// the model's path relative to that root.
func (s *Store) GetFile(ctx context.Context, id int64) (FileInfo, string, string, error) {
	var f FileInfo
	var root, rel string
	err := s.Pool.QueryRow(ctx, `select f.id, f.rel_path, f.kind, f.size, f.mtime, r.path, m.rel_path
		from files f join models m on m.id = f.model_id
		join library_roots r on r.id = m.root_id and r.state = 'active'
		where f.id = $1`, id).Scan(&f.ID, &f.RelPath, &f.Kind, &f.Size, &f.ModTime, &root, &rel)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, "", "", ErrNotFound
	}
	return f, root, rel, err
}

// FileThumbKey returns the thumbnail key of a file of a visible model, ""
// when it has none.
func (s *Store) FileThumbKey(ctx context.Context, id int64) (string, error) {
	var key string
	err := s.Pool.QueryRow(ctx, `select coalesce(f.thumb_key, '')
		from files f join models m on m.id = f.model_id
		join library_roots r on r.id = m.root_id and r.state = 'active'
		where f.id = $1`, id).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return key, err
}

// SetCover pins fileID as the model's cover; scans keep it while the file
// exists. ErrNotFound for an unknown or hidden model, ErrNotCoverImage when
// fileID is not an image of that model.
func (s *Store) SetCover(ctx context.Context, modelID, fileID int64) error {
	var exists, ok bool
	err := s.Pool.QueryRow(ctx, `select true,
		exists (select 1 from files f where f.id = $2 and f.model_id = m.id and f.kind = 'image')
		from models m join library_roots r on r.id = m.root_id and r.state = 'active'
		where m.id = $1`, modelID, fileID).Scan(&exists, &ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotCoverImage
	}
	_, err = s.Pool.Exec(ctx, `update models set cover_file_id = $2, cover_pinned = true where id = $1`, modelID, fileID)
	return err
}

// SetDisplayName sets the display name; nil or blank resets to the dir name.
func (s *Store) SetDisplayName(ctx context.Context, id int64, name *string) error {
	var v *string
	if name != nil {
		if t := strings.TrimSpace(*name); t != "" {
			v = &t
		}
	}
	tag, err := s.Pool.Exec(ctx, `update models m set display_name = $2
		from library_roots r where r.id = m.root_id and r.state = 'active' and m.id = $1`, id, v)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// FolderNode is a folder with the number of present models at or below it.
// Each library is a root node with Path "".
type FolderNode struct {
	LibraryID int64
	Path      string
	Count     int
	Children  []FolderNode
}

// FolderTree returns one root node per active library, ordered by library
// path. Folders and libraries without present models at or below them are
// left out.
func (s *Store) FolderTree(ctx context.Context) ([]FolderNode, error) {
	rows, err := s.Pool.Query(ctx, `select m.root_id, coalesce(fo.path, ''), count(*)`+visibleModels+`
		where m.status = 'present' group by m.root_id, r.path, fo.path order by r.path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roots []int64
	counts := map[int64]map[string]int{} // root -> folder path -> count incl. descendants
	for rows.Next() {
		var root int64
		var p string
		var n int
		if err := rows.Scan(&root, &p, &n); err != nil {
			return nil, err
		}
		if counts[root] == nil {
			counts[root] = map[string]int{}
			roots = append(roots, root)
		}
		for q := p; ; q = parentOf(q) {
			counts[root][q] += n
			if q == "" {
				break
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []FolderNode{}
	for _, root := range roots {
		children := map[string][]string{}
		for p := range counts[root] {
			if p != "" {
				children[parentOf(p)] = append(children[parentOf(p)], p)
			}
		}
		out = append(out, buildFolder(root, "", counts[root], children))
	}
	return out, nil
}

func buildFolder(root int64, p string, counts map[string]int, children map[string][]string) FolderNode {
	n := FolderNode{LibraryID: root, Path: p, Count: counts[p], Children: []FolderNode{}}
	kids := children[p]
	sort.Strings(kids) // siblings share a parent, so this is name order
	for _, k := range kids {
		n.Children = append(n.Children, buildFolder(root, k, counts, children))
	}
	return n
}
