-- +goose Up
create extension if not exists citext;

create table scans (
    id            bigserial primary key,
    started_at    timestamptz not null default now(),
    finished_at   timestamptz,
    status        text not null default 'running' check (status in ('running','ok','failed')),
    models_found  integer not null default 0,
    models_new    integer not null default 0,
    models_missing integer not null default 0,
    error         text
);

create table library_roots (
    id           bigserial primary key,
    path         text not null unique,
    label        text,
    state        text not null default 'active' check (state in ('active','removed')),
    last_status  text not null default 'never' check (last_status in ('ok','unreachable','never')),
    last_scan_id bigint references scans(id) on delete set null,
    created_at   timestamptz not null default now(),
    removed_at   timestamptz
);

create table folders (
    id        bigserial primary key,
    root_id   bigint not null references library_roots(id) on delete cascade,
    path      text not null,
    parent_id bigint references folders(id) on delete cascade,
    unique (root_id, path)
);

create table models (
    id                 bigserial primary key,
    root_id            bigint not null references library_roots(id) on delete cascade,
    rel_path           text not null,
    dir_name           text not null,
    display_name       text,
    folder_id          bigint references folders(id) on delete set null,
    status             text not null default 'present' check (status in ('present','missing')),
    first_seen_scan_id bigint references scans(id) on delete set null,
    last_seen_scan_id  bigint references scans(id) on delete set null,
    missing_since      timestamptz,
    cover_file_id      bigint,
    total_size         bigint not null default 0,
    created_at         timestamptz not null default now(),
    updated_at         timestamptz not null default now(),
    unique (root_id, rel_path)
);
create index models_root_status_idx on models (root_id, status);
create index models_folder_idx on models (folder_id);

create table files (
    id        bigserial primary key,
    model_id  bigint not null references models(id) on delete cascade,
    rel_path  text not null,
    kind      text not null check (kind in ('model','archive','image','other')),
    size      bigint not null,
    mtime     timestamptz not null,
    thumb_key text,
    unique (model_id, rel_path)
);
create index files_model_idx on files (model_id);

alter table models add constraint models_cover_file_fk
    foreign key (cover_file_id) references files(id) on delete set null;

create table users (
    id            bigserial primary key,
    username      text not null unique,
    password_hash text,
    is_admin      boolean not null default false,
    created_at    timestamptz not null default now()
);
insert into users (id, username, password_hash, is_admin) values (1, 'Local', NULL, true);
select setval(pg_get_serial_sequence('users', 'id'), 1);

create table prints (
    model_id   bigint not null references models(id) on delete cascade,
    user_id    bigint not null references users(id) on delete cascade,
    printed_at timestamptz not null default now(),
    primary key (model_id, user_id)
);

create table tags (
    id       bigserial primary key,
    name     citext not null,
    owner_id bigint references users(id) on delete cascade
);
create unique index tags_name_owner_idx on tags (name, coalesce(owner_id, 0));

create table model_tags (
    model_id bigint not null references models(id) on delete cascade,
    tag_id   bigint not null references tags(id) on delete cascade,
    primary key (model_id, tag_id)
);

create table settings (
    key        text primary key,
    value      jsonb not null,
    updated_at timestamptz not null default now()
);

create table rename_suggestions (
    missing_model_id   bigint not null references models(id) on delete cascade,
    candidate_model_id bigint not null references models(id) on delete cascade,
    score              double precision not null,
    dismissed          boolean not null default false,
    primary key (missing_model_id, candidate_model_id)
);

-- +goose Down
drop table rename_suggestions, settings, model_tags, tags, prints, users, files, models, folders, library_roots, scans;
