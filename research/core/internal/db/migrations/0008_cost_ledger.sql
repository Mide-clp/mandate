-- The cost ledger: one row per provider response, the provider's own usage
-- object split into exclusive buckets and priced once at call time with the
-- price table version on the row. runs.cost_usd and run_bundles.cost_usd
-- become caches of the ledger sum.

create table cost_ledger (
  id bigserial primary key,
  run_id uuid references runs (id), bundle_id uuid, subject_id uuid, job_id uuid,
  kind text not null check (kind in ('gate','scout','project','social','narrative','onchain','contrarian','synthesis','other')),
  provider text not null check (provider in ('anthropic','deepseek','google')),
  model text not null, called_at timestamptz not null, turn int not null default 1, request_id text,
  day_utc date generated always as ((called_at at time zone 'UTC')::date) stored,
  usage_raw jsonb not null,
  uncached_input bigint, cache_write_5m bigint, cache_write_1h bigint, cache_read bigint, output bigint, thoughts bigint, web_searches int,
  rate_tier text, price_table_version text,
  cost_uncached_input numeric(14,8), cost_cache_write numeric(14,8), cost_cache_read numeric(14,8), cost_output numeric(14,8), cost_tools numeric(14,8),
  cost_usd numeric(14,8),
  unpriced_reason text check (unpriced_reason in ('no_usage','no_price_row','unknown_provider','sdk_estimate_only')),
  check ((cost_usd is null) = (unpriced_reason is not null))
);
create index cost_ledger_day on cost_ledger (day_utc, provider, model);
create index cost_ledger_run on cost_ledger (run_id);
create table provider_reports (
  id bigserial primary key, provider text not null, day_utc date not null, model text,
  reported numeric(14,8) not null, currency text not null default 'USD',
  method text not null check (method in ('cost_report','balance_drift','manual')),
  as_of timestamptz not null, source jsonb not null default '{}', unique (provider, day_utc, model, method)
);
create table provider_balance_samples (
  id bigserial primary key, provider text not null, sampled_at timestamptz not null,
  currency text not null, total_balance numeric(14,8) not null, granted numeric(14,8), topped_up numeric(14,8)
);

-- The caches keep the ledger's precision and may be null when nothing is priced.
alter table runs alter column cost_usd type numeric(14,8);
alter table run_bundles alter column cost_usd drop not null;
alter table run_bundles alter column cost_usd drop default;
alter table run_bundles alter column cost_usd type numeric(14,8);

-- Backfill: the core prices these rows on first start after the migration
-- (ledger.Backfill), because pricing is Go code, not SQL. The marker row
-- says whether it has run.
insert into settings (key, value) values ('ledger_backfill', '"pending"'::jsonb) on conflict (key) do nothing;
