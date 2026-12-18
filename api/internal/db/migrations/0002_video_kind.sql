-- +goose Up
alter table files drop constraint files_kind_check;
alter table files add constraint files_kind_check
    check (kind in ('model','archive','image','video','other'));
-- Incremental scans skip unchanged models, so existing rows are re-classified here.
update files set kind = 'video'
    where kind = 'other' and lower(rel_path) ~ '\.(mp4|m4v|webm|mov)$';

-- +goose Down
update files set kind = 'other' where kind = 'video';
alter table files drop constraint files_kind_check;
alter table files add constraint files_kind_check
    check (kind in ('model','archive','image','other'));
