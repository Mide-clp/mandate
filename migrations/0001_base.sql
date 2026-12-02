-- Base tables the platform's own Go code reads, created on an empty database.
-- Apps apply this folder (migrations.Folder) before their own folder.
--
--   settings          key/value settings; the kill_switch row go/controls reads
--   loop_runs         heartbeat of each scheduled loop (go/loops)
--   api_calls         calls per host per UTC day, a shared quota count
--   console_sessions  signed-in console sessions (go/auth)
--
-- Re-runnable: every statement is "if not exists" or "on conflict do nothing".

create table if not exists settings (
    key        text primary key,
    value      jsonb not null,
    updated_at timestamptz not null default now()
);
insert into settings (key, value) values ('kill_switch', 'false') on conflict (key) do nothing;

create table if not exists loop_runs (
    name          text primary key,
    last_started  timestamptz,
    last_finished timestamptz,
    last_ok       boolean,
    last_error    text,
    runs          bigint not null default 0,
    updated_at    timestamptz not null default now()
);

create table if not exists api_calls (
    day        date not null,
    host       text not null,
    calls      int not null default 0,
    updated_at timestamptz not null default now(),
    primary key (day, host)
);

create table if not exists console_sessions (
    id_hash      bytea primary key,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null,
    last_used_at timestamptz not null default now(),
    user_agent   text not null default ''
);
create index if not exists console_sessions_expires on console_sessions (expires_at);
