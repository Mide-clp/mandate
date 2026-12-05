-- Watchlist and portfolio as standing subjects. The operator's
-- manual book (quantity first, append only log, average cost cache), the
-- watchlists (one Mandate list, any number of user lists), the price history
-- every held or watched subject accumulates, the fact packs the worker
-- builds, and the legacy map that makes the SQLite migration reproducible.
-- Every statement is idempotent so the file can be applied by hand with psql
-- before the core restarts and then recorded in schema_migrations.
--
-- The trading service (0011) owns `positions` for the paper and live book it
-- manages; the operator's portfolio cache is `portfolio_positions` so the two
-- never share a table.

-- subjects grow the fields the portfolio needs. kind gains the values fx and
-- cash (kind has no check constraint, this comment is the enum).
alter table subjects add column if not exists invalidated boolean not null default false;
alter table subjects add column if not exists meta jsonb not null default '{}';
alter table subjects add column if not exists symbol text;
create index if not exists subjects_symbol on subjects (upper(symbol)) where symbol is not null;

create table if not exists watchlists (
    id          uuid primary key default gen_random_uuid(),
    owner       text not null check (owner in ('user', 'mandate')),
    name        text not null,
    created_at  timestamptz not null default now(),
    legacy_id   int
);
-- One Mandate list, seeded here, undeletable (the API refuses).
create unique index if not exists watchlists_one_mandate on watchlists (owner) where owner = 'mandate';
insert into watchlists (owner, name) values ('mandate', 'Mandate picks') on conflict do nothing;

create table if not exists watchlist_items (
    id              uuid primary key default gen_random_uuid(),
    watchlist_id    uuid not null references watchlists (id) on delete cascade,
    subject_id      uuid not null references subjects (id),
    entry_price     numeric,
    entry_price_at  timestamptz,
    added_at        timestamptz not null default now(),
    added_by        text not null default 'user',
    note            text,
    promoted_at     timestamptz,
    legacy_id       int,
    unique (watchlist_id, subject_id)
);
create index if not exists watchlist_items_subject on watchlist_items (subject_id);

create table if not exists portfolios (
    id          uuid primary key default gen_random_uuid(),
    name        text not null,
    description text,
    created_at  timestamptz not null default now(),
    legacy_id   int
);

-- The source of truth. Append only, except the legacy delete-with-shift which
-- the API keeps as an explicit endpoint.
create table if not exists position_log (
    id                  bigserial primary key,
    portfolio_id        uuid not null references portfolios (id),
    subject_id          uuid not null references subjects (id),
    qty_total           numeric not null,
    qty_delta           numeric not null,
    price_used          numeric,
    value_delta         numeric,
    source              text not null default 'manual' check (source in ('manual', 'migrated', 'policy', 'exit')),
    note                text,
    ts                  timestamptz not null default now(),
    policy_decision_id  uuid,
    legacy_id           int
);
create index if not exists position_log_pst on position_log (portfolio_id, subject_id, ts);

-- A cache of the ledger replay (average cost accounting), written in the same
-- transaction as each log row by core/internal/portfolio and rebuildable.
create table if not exists portfolio_positions (
    portfolio_id  uuid not null references portfolios (id),
    subject_id    uuid not null references subjects (id),
    qty           numeric not null default 0,
    avg_cost      numeric,
    invested      numeric not null default 0,
    realized      numeric not null default 0,
    status        text not null default 'open' check (status in ('open', 'closed')),
    opened_at     timestamptz,
    closed_at     timestamptz,
    last_change   timestamptz,
    primary key (portfolio_id, subject_id)
);
create index if not exists portfolio_positions_open on portfolio_positions (status) where status = 'open';

create table if not exists position_note (
    portfolio_id  uuid not null references portfolios (id),
    subject_id    uuid not null references subjects (id),
    note          text not null,
    updated_at    timestamptz not null default now(),
    primary key (portfolio_id, subject_id)
);

-- Every mark the price loop takes. FX rates are subjects of kind fx priced as
-- USD per unit (the portfolio_fx.py convention); cash is USD at 1.
create table if not exists price_history (
    id             bigserial primary key,
    subject_id     uuid not null references subjects (id),
    price_usd      double precision not null,
    liquidity_usd  double precision,
    source         text not null,
    ts             timestamptz not null default now()
);
create index if not exists price_history_subject_ts on price_history (subject_id, ts desc);

create table if not exists portfolio_value_history (
    id              bigserial primary key,
    portfolio_id    uuid not null references portfolios (id),
    total_value     double precision not null,
    total_invested  double precision not null,
    ts              timestamptz not null default now()
);
create index if not exists portfolio_value_history_pt on portfolio_value_history (portfolio_id, ts);

-- The worker's fact pack per subject, with the exact hash the thesis keeps and
-- the trigger hash that decides whether the world moved.
create table if not exists subject_facts (
    subject_id     uuid primary key references subjects (id),
    fact_pack      jsonb not null,
    fact_hash      text not null,
    trigger_hash   text not null,
    built_at       timestamptz not null default now(),
    build_seconds  double precision,
    coverage       jsonb,
    failures       jsonb
);
create table if not exists fact_pack_runs (
    id            bigserial primary key,
    subject_id    uuid not null references subjects (id),
    run_id        uuid references runs (id),
    fact_hash     text not null,
    trigger_hash  text not null,
    built_at      timestamptz not null default now(),
    changed       boolean not null default false,
    diff          jsonb
);
create index if not exists fact_pack_runs_subject on fact_pack_runs (subject_id, built_at desc);

-- Which SQLite row became which Postgres row, so the migration is idempotent
-- and the diff check can be re-run. legacy_key is the stringified legacy key
-- (an id, a ticker, or a composite); legacy_id is set when the key is an int.
create table if not exists legacy_map (
    legacy_db     text not null,
    legacy_table  text not null,
    legacy_key    text not null,
    legacy_id     bigint,
    target_table  text not null,
    target_id     text not null,
    note          text,
    created_at    timestamptz not null default now(),
    primary key (legacy_db, legacy_table, legacy_key)
);
create index if not exists legacy_map_target on legacy_map (target_table, target_id);

insert into settings (key, value) values ('fact_pack_daily_cap', '40') on conflict (key) do nothing;
insert into settings (key, value) values ('rerearch_min_gap_hours', '72') on conflict (key) do nothing;
-- The re-research trigger enqueues paid research runs; it ships off until the
-- trigger hash has been calibrated on the migrated packs.
insert into settings (key, value) values ('rerearch_enabled', 'false') on conflict (key) do nothing;
insert into settings (key, value) values ('pick_threshold', '70') on conflict (key) do nothing;
