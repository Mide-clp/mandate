-- A research run is a bundle of role runs; evidence carries its
-- role and a stable claim id; the Contrarian's attacks are rows; eval tables.
create table if not exists run_bundles (
    id          uuid primary key default gen_random_uuid(),
    subject_id  uuid references subjects (id),
    job_id      uuid references jobs (id),
    status      text not null default 'running',   -- running, done, failed, waiting
    budget_usd  numeric(10, 4),
    cost_usd    numeric(10, 4) not null default 0,
    started_at  timestamptz not null default now(),
    finished_at timestamptz,
    error       text,
    versions    jsonb not null default '{}'
);
alter table runs add column if not exists bundle_id uuid references run_bundles (id);
alter table runs add column if not exists role text;
alter table runs add column if not exists provider text;
alter table runs add column if not exists loop text;
alter table runs add column if not exists agent_version text;
create index if not exists runs_bundle on runs (bundle_id);

alter table evidence add column if not exists role text;
alter table evidence add column if not exists claim_id text;
create index if not exists evidence_claim on evidence (run_id, claim_id);

create table if not exists contrarian_attacks (
    id                bigserial primary key,
    bundle_id         uuid not null references run_bundles (id),
    run_id            uuid references runs (id),
    target_claim_id   text not null,
    attack            text not null,
    verdict           text not null,     -- refuted, weakened, unverifiable
    resolving_fact    text,
    evidence_claim_id text,
    created_at        timestamptz not null default now()
);
alter table reports add column if not exists bundle_id uuid references run_bundles (id);
alter table reports add column if not exists direction text;
alter table reports add column if not exists horizon_days int;
alter table reports add column if not exists valuation jsonb;
alter table reports add column if not exists claim_ids text[];

create table if not exists eval_cases (
    id         uuid primary key default gen_random_uuid(),
    slug       text unique not null,
    subject    jsonb not null,
    as_of      date,
    outcome    jsonb,
    expected   jsonb,
    created_at timestamptz not null default now()
);
create table if not exists eval_runs (
    id          uuid primary key default gen_random_uuid(),
    case_id     uuid not null references eval_cases (id),
    bundle_id   uuid references run_bundles (id),
    prompt_hash text,
    metrics     jsonb,
    created_at  timestamptz not null default now()
);
