-- The thesis engine's tables: one queue for its four job kinds (fact_pack,
-- thesis_build, predicate_check, book_review), the newest fact pack of each
-- coin and every build of it, the theses with their conditions and events,
-- and the book reviews. The worker reaches them only through the core's
-- internal routes.

create table if not exists mandate.thesis_job (
    id          bigint generated always as identity primary key,
    kind        text not null check (kind in ('fact_pack', 'thesis_build', 'predicate_check', 'book_review')),
    mint        text not null default '',
    note_id     bigint references mandate.analyst_note (id) on delete set null,
    subject     jsonb not null default '{}',
    status      text not null default 'queued' check (status in ('queued', 'running', 'done', 'failed')),
    attempts    int not null default 0,
    not_before  timestamptz not null default now(),
    claimed_at  timestamptz,
    finished_at timestamptz,
    result      jsonb,
    error       text not null default '',
    created_at  timestamptz not null default now()
);
create index if not exists thesis_job_queue on mandate.thesis_job (status, not_before, id);
create unique index if not exists thesis_job_one_open on mandate.thesis_job (kind, mint) where status in ('queued', 'running') and mint <> '';

create table if not exists mandate.subject_facts (
    mint          text primary key,
    coin_id       text not null default '',
    fact_pack     jsonb not null,
    fact_hash     text not null default '',
    trigger_hash  text not null default '',
    built_at      timestamptz not null default now(),
    build_seconds numeric,
    coverage      jsonb not null default '{}',
    failures      jsonb not null default '[]',
    fact_ids      jsonb not null default '{}'
);

create table if not exists mandate.fact_pack_runs (
    id           bigint generated always as identity primary key,
    mint         text not null,
    job_id       bigint references mandate.thesis_job (id) on delete set null,
    fact_hash    text not null default '',
    trigger_hash text not null default '',
    changed      boolean not null,
    diff         jsonb not null default '{}',
    created_at   timestamptz not null default now()
);
create index if not exists fact_pack_runs_mint on mandate.fact_pack_runs (mint, created_at desc);

create table if not exists mandate.thesis (
    id               bigint generated always as identity primary key,
    mint             text not null,
    note_id          bigint references mandate.analyst_note (id) on delete set null,
    version          int not null,
    status           text not null default 'active' check (status in ('proposed', 'active', 'superseded', 'broken', 'closed')),
    stance           text not null default '',
    conviction       int,
    horizon_months   int,
    headline         text not null default '',
    body             text not null default '',
    entry_context    text not null default '',
    case_for         text not null default '',
    case_against     text not null default '',
    call             jsonb,
    confidence       text not null default '',
    valuation        jsonb,
    research_brief   text not null default '',
    sources          jsonb not null default '[]',
    models           jsonb not null default '{}',
    fact_hash        text not null default '',
    trigger_hash     text not null default '',
    created_at       timestamptz not null default now(),
    superseded_at    timestamptz,
    supersede_reason text not null default '',
    unique (mint, version)
);
create index if not exists thesis_mint on mandate.thesis (mint, version desc);

create table if not exists mandate.thesis_predicate (
    id              bigint generated always as identity primary key,
    thesis_id       bigint not null references mandate.thesis (id) on delete cascade,
    predicate_id    text not null,
    kind            text not null check (kind in ('hard', 'soft')),
    claim           text not null default '',
    spec            jsonb not null,
    severity        text not null check (severity in ('fatal', 'structural', 'watch')),
    state           text not null default 'holding' check (state in ('holding', 'tripping', 'breached', 'unevaluable')),
    trip_count      int not null default 0,
    last_value      numeric,
    last_checked_at timestamptz,
    breached_at     timestamptz,
    condition_id    bigint references mandate.analyst_condition (id) on delete set null,
    unique (thesis_id, predicate_id)
);

create table if not exists mandate.thesis_event (
    id           bigint generated always as identity primary key,
    thesis_id    bigint not null references mandate.thesis (id) on delete cascade,
    predicate_id text,
    kind         text not null,
    detail       jsonb not null default '{}',
    created_at   timestamptz not null default now()
);
create index if not exists thesis_event_thesis on mandate.thesis_event (thesis_id, created_at desc);

create table if not exists mandate.book_review (
    id         bigint generated always as identity primary key,
    job_id     bigint references mandate.thesis_job (id) on delete set null,
    review     jsonb not null,
    created_at timestamptz not null default now()
);

-- A note's facts now come from the fact pack, whose sources are wider than
-- CoinGecko and the Solana RPC.
alter table mandate.analyst_fact drop constraint if exists analyst_fact_source_check;
alter table mandate.analyst_fact add constraint analyst_fact_source_check
    check (source in ('coingecko', 'solana_rpc', 'derived', 'defillama', 'alternative_me', 'github', 'news'));

-- A note's conditions are now the thesis's hard conditions, which may also
-- compare a change from a starting value.
alter table mandate.analyst_condition drop constraint if exists analyst_condition_op_check;
alter table mandate.analyst_condition add constraint analyst_condition_op_check
    check (op in ('lt', 'lte', 'gt', 'gte', 'eq', 'ne', 'pct_change_lt', 'pct_change_gt'));
