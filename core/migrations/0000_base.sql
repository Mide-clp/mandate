-- Base tables the platform packages read (PLATFORM-CHANGES D1, D2; pick H13).
-- Column definitions copied from the harness research migrations 0001, 0017, 0028.
create table if not exists public.settings (
    key        text primary key,
    value      jsonb not null,
    updated_at timestamptz not null default now()
);
insert into public.settings (key, value) values
    ('kill_switch', 'false'),
    ('pause_watch', 'false'),
    ('pause_investigate', 'false'),
    ('pause_propose', 'false'),
    ('approval_usd', '1.50')
on conflict (key) do nothing;

create table if not exists public.console_sessions (
    id_hash      bytea primary key,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null,
    last_used_at timestamptz not null default now(),
    user_agent   text not null default ''
);
create index if not exists console_sessions_expires on public.console_sessions (expires_at);

create table if not exists public.loop_runs (
    name          text primary key,
    last_started  timestamptz,
    last_finished timestamptz,
    last_ok       boolean,
    last_error    text,
    runs          bigint not null default 0,
    updated_at    timestamptz not null default now()
);
