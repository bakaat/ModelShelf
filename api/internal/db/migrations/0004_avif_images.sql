-- +goose Up
-- .avif files become images. Incremental scans skip unchanged models, so
-- existing rows are re-classified here.
update files set kind = 'image'
    where kind = 'other' and lower(rel_path) like '%.avif';
-- Models that had no cover get the automatic choice the scanner would make:
-- the first image (by path) whose name contains "cover" or "main", else the
-- first image.
update models m set cover_file_id = (
    select f.id from files f
    where f.model_id = m.id and f.kind = 'image'
    order by (lower(regexp_replace(f.rel_path, '^.*/', '')) ~ '(cover|main)') desc,
        f.rel_path collate "C"
    limit 1)
where m.cover_file_id is null and not m.cover_pinned;

-- +goose Down
update models set cover_file_id = null, cover_pinned = false
    where cover_file_id in (select id from files where kind = 'image' and lower(rel_path) like '%.avif');
update files set kind = 'other'
    where kind = 'image' and lower(rel_path) like '%.avif';
