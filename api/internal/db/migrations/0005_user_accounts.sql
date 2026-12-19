-- +goose Up
-- password_hash now holds the bcrypt hash of the 4-digit PIN.
alter table users alter column username type citext;
alter table users add column name text check (name is null or char_length(name) <= 64);
alter table users add column is_owner boolean not null default false;
create unique index users_one_owner on users (is_owner) where is_owner;

create table sessions (
    token_hash   bytea primary key,
    user_id      bigint not null references users(id) on delete cascade,
    created_at   timestamptz not null default now(),
    last_seen_at timestamptz not null default now()
);
create index sessions_user_id_idx on sessions (user_id);

-- +goose Down
drop table sessions;
drop index users_one_owner;
alter table users drop column is_owner;
alter table users drop column name;
alter table users alter column username type text;
