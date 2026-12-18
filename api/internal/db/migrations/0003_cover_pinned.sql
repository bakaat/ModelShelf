-- +goose Up
-- true when the user chose the cover; scans then keep it while the file exists.
alter table models add column cover_pinned boolean not null default false;

-- +goose Down
alter table models drop column cover_pinned;
