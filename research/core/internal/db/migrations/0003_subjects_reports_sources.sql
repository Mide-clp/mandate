-- Subjects as the unit of research, reports as the scored
-- output, snapshots so every cited source survives its deletion.
create table if not exists subjects (
    id          uuid primary key default gen_random_uuid(),
    kind        text not null,                      -- project, token, coin, stock, memecoin, selftest
    chain       text,
    identifier  text,                               -- mint, contract, coingecko id or ticker
    name        text,
    url         text,
    status      text not null default 'candidate',  -- candidate, scouted, researched, watchlist, promoted, position, exited, dropped
    created_at  timestamptz not null default now(),
    updated_at  timestamptz not null default now()
);
create unique index if not exists subjects_identity on subjects (kind, coalesce(chain, ''), coalesce(identifier, ''), coalesce(name, ''));

alter table jobs     add column if not exists subject_id uuid references subjects (id);
alter table runs     add column if not exists subject_id uuid references subjects (id);
alter table evidence add column if not exists subject_id uuid references subjects (id);
alter table evidence add column if not exists component text;       -- which score component the claim informs
alter table evidence add column if not exists snapshot_hash text;   -- sha256 of the fetched body, see snapshots
create index if not exists evidence_subject on evidence (subject_id, created_at);

create table if not exists snapshots (
    hash        text primary key,                   -- sha256 of the body
    url         text not null,
    run_id      uuid references runs (id),
    fetched_at  timestamptz not null default now(),
    bytes       int not null,
    path        text not null                       -- file in the workspace volume
);
create index if not exists snapshots_url on snapshots (url);

create table if not exists reports (
    id               uuid primary key default gen_random_uuid(),
    subject_id       uuid not null references subjects (id),
    run_id           uuid not null references runs (id),
    created_at       timestamptz not null default now(),
    summary          text,
    thesis           text,
    counter_thesis   text,
    confidence       numeric(4, 3),
    unknowns         jsonb,
    risks            jsonb,
    blocked_fetches  jsonb,
    score_total      numeric(5, 1),                 -- null until the scorer has run
    score_components jsonb,
    score_version    text,
    scored_at        timestamptz
);
create index if not exists reports_subject on reports (subject_id, created_at desc);
create index if not exists reports_unscored on reports (created_at) where score_total is null;
