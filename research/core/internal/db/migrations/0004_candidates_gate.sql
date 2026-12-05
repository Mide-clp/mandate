-- Candidates become the discovery inbox; sightings and feed
-- status record where each came from; the gate stores its verdict here.
alter table candidates drop constraint if exists candidates_feed_chain_identifier_key;
alter table candidates
    add column if not exists kind        text,
    add column if not exists symbol      text,
    add column if not exists url         text,
    add column if not exists feeds       text[] not null default '{}',
    add column if not exists seen_count  int not null default 1,
    add column if not exists last_seen   timestamptz not null default now(),
    add column if not exists signals     jsonb not null default '{}',
    add column if not exists links       jsonb not null default '{}',
    add column if not exists subject_id  uuid references subjects (id),
    add column if not exists gate_version text,
    add column if not exists gate_passed  boolean,
    add column if not exists gate_result  jsonb,
    add column if not exists gate_run_id  uuid references runs (id),
    add column if not exists gate_at      timestamptz,
    add column if not exists priority     smallint,
    add column if not exists scout        jsonb,
    add column if not exists scouted_at   timestamptz,
    add column if not exists picked_at    timestamptz;
-- status: new, gated, dropped, scouted, picked, promoted
create unique index if not exists candidates_identity on candidates (coalesce(chain, ''), lower(identifier));
create index if not exists candidates_status on candidates (status, last_seen desc);

create table if not exists candidate_sightings (
    id           bigserial primary key,
    candidate_id uuid not null references candidates (id) on delete cascade,
    feed         text not null,
    seen_at      timestamptz not null default now(),
    source_url   text,
    raw          jsonb
);
create index if not exists sightings_candidate on candidate_sightings (candidate_id, seen_at desc);

create table if not exists feed_status (
    feed         text primary key,
    last_run     timestamptz,
    last_ok      timestamptz,
    last_error   text,
    events_total bigint not null default 0,
    calls_total  bigint not null default 0
);

alter table evidence alter column run_id drop not null;
