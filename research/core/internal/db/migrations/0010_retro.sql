-- Retro grading.

-- One market row per subject per UTC day, sampled by the core from
-- DexScreener (tokens with a pair) or CoinGecko (coins with an id). This is
-- the only liquidity history there will be, so it starts the day a subject
-- reaches researched. pool_address remembers the pair so GeckoTerminal can
-- fill price gaps later. liquidity_usd is null for coins.
create table if not exists market_snapshots (
    id             bigserial primary key,
    subject_id     uuid not null references subjects (id) on delete cascade,
    day            date not null,
    price_usd      double precision,
    liquidity_usd  double precision,
    fdv_usd        double precision,
    volume_24h_usd double precision,
    source         text not null,                  -- dexscreener, coingecko
    pool_address   text,
    sampled_at     timestamptz not null default now(),
    unique (subject_id, day)
);
create index if not exists market_snapshots_day on market_snapshots (day);

-- Source survival: every cited evidence URL is re-fetched once a day and the
-- body hash compared with the hash stored at research time. A transient
-- failure shows as gone for that day; the next day's check corrects it, and
-- grading reads the latest row per evidence.
create table if not exists source_checks (
    id          bigserial primary key,
    evidence_id bigint not null references evidence (id) on delete cascade,
    checked_at  timestamptz not null default now(),
    status      text not null check (status in ('alive', 'changed', 'gone')),
    hash        text,
    http_status int
);
create index if not exists source_checks_evidence on source_checks (evidence_id, checked_at desc);
create index if not exists source_checks_day on source_checks (checked_at);

-- Outcomes at 7, 30 and 90 days after a report, one row per report and
-- horizon, written once the horizon has passed and prices exist.
-- risks_materialised stays null until the single-shot risk grader (a later
-- piece of work) reads the report's risks against the market rows and writes
-- it; risks_total is the count of risks the report listed, filled now.
create table if not exists retro_outcomes (
    id                   bigserial primary key,
    report_id            uuid not null references reports (id) on delete cascade,
    horizon_days         int not null check (horizon_days in (7, 30, 90)),
    benchmark            text,                     -- BTC, ETH, SOL, BNB
    price_start_usd      double precision,
    price_end_usd        double precision,
    return_pct           double precision,
    benchmark_return_pct double precision,
    excess_return_pct    double precision,
    max_drawdown_pct     double precision,         -- 0 or negative, from daily closes
    liquidity_change_pct double precision,
    volume_change_pct    double precision,
    sources_alive        int not null default 0,
    sources_changed      int not null default 0,
    sources_gone         int not null default 0,
    risks_materialised   int,                      -- null until the risk grader runs
    risks_total          int not null default 0,
    direction_correct    boolean,                  -- null when the report had no direction or no prices
    brier                double precision,         -- (confidence - correct)^2, null with direction_correct
    cost_usd             double precision,
    price_days           int not null default 0,   -- how many daily closes the drawdown saw
    graded_at            timestamptz not null default now(),
    unique (report_id, horizon_days)
);
create index if not exists retro_outcomes_horizon on retro_outcomes (horizon_days, graded_at desc);

-- Eval tables exist since 0005 (eval_cases, eval_runs). Extend them with
-- what eval sets need instead of creating eval_sets and eval_items: a case
-- belongs to a set frozen at a release tag, is split train or heldout by
-- subject hash, and points at the report and 30-day outcome it was built
-- from; a run records its kind, verdict and cost against a primary metric.
alter table eval_cases
    add column if not exists set_tag     text,
    add column if not exists split       text check (split in ('train', 'heldout')),
    add column if not exists subject_id  uuid references subjects (id),
    add column if not exists report_id   uuid references reports (id),
    add column if not exists outcome_id  bigint references retro_outcomes (id),
    add column if not exists frozen_at   timestamptz;
create index if not exists eval_cases_set on eval_cases (set_tag, split);

alter table eval_runs
    add column if not exists set_tag        text,
    add column if not exists kind           text,          -- rescore, replay
    add column if not exists proposal_id    uuid,
    add column if not exists primary_metric text,
    add column if not exists expected_delta double precision,
    add column if not exists actual_delta   double precision,
    add column if not exists verdict        text,          -- pass, eval-failed, too-few-items
    add column if not exists cost_usd       double precision,
    add column if not exists items          int,
    add column if not exists finished_at    timestamptz;
alter table eval_runs alter column case_id drop not null;
create index if not exists eval_runs_set on eval_runs (set_tag, created_at desc);
