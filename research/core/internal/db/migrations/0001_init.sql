-- The research schema: jobs, runs, audit and evidence.
create extension if not exists pgcrypto;

create table if not exists settings (
    key   text primary key,
    value jsonb not null,
    updated_at timestamptz not null default now()
);
insert into settings (key, value) values ('kill_switch', 'false') on conflict (key) do nothing;

create table if not exists candidates (
    id          uuid primary key default gen_random_uuid(),
    chain       text,
    identifier  text,
    name        text,
    feed        text not null,
    first_seen  timestamptz not null default now(),
    raw         jsonb,
    status      text not null default 'new',  -- new, scouted, queued, researched, watchlist, dropped
    unique (feed, chain, identifier)
);

create table if not exists jobs (
    id          uuid primary key default gen_random_uuid(),
    kind        text not null default 'research',
    subject     jsonb not null,
    priority    int not null default 1,
    status      text not null default 'queued', -- queued, running, done, failed
    created_at  timestamptz not null default now(),
    started_at  timestamptz,
    finished_at timestamptz,
    worker      text,
    run_id      uuid,
    error       text
);
create index if not exists jobs_queue on jobs (status, priority desc, created_at);

create table if not exists runs (
    id             uuid primary key,
    job_id         uuid not null references jobs (id),
    status         text not null,                -- running, done, failed
    model          text not null,
    prompt_version text not null,
    started_at     timestamptz not null default now(),
    finished_at    timestamptz,
    cost_usd       numeric(10, 4),
    turns          int,
    report         jsonb,
    error          text
);

create table if not exists tool_calls (
    id      bigserial primary key,
    run_id  uuid not null references runs (id),
    ts      timestamptz not null default now(),
    tool    text not null,
    input   jsonb
);
create index if not exists tool_calls_run on tool_calls (run_id, ts);

create table if not exists evidence (
    id           bigserial primary key,
    run_id       uuid not null references runs (id),
    subject      jsonb not null,
    source_type  text not null,
    source_url   text,
    retrieved_at text,
    published_at text,
    author       text,
    claim        text not null,
    excerpt      text,
    content_hash text,
    reliability  text,
    supports     boolean not null default true,
    created_at   timestamptz not null default now()
);
create index if not exists evidence_run on evidence (run_id);
