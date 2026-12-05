-- Richer CoinMarketCap data as AI context for research and thesis building.
--
-- Written by the core (package cmc), read by the worker (the fact pack, the
-- metric registry, the asset card and the asset_profile tool):
--
--   cmc_asset_info        one row per CoinMarketCap id, refreshed weekly from
--                         /v2/cryptocurrency/info: the description (cut to 600
--                         characters), tags with their groups, category, urls,
--                         contracts on every chain, dates, the notice and the
--                         self reported fields
--   cmc_quote_daily       one row per id and UTC day: the 00:30 UTC snapshot of
--                         /v3/cryptocurrency/quotes/latest (source 'latest'), or
--                         a day of /v3/cryptocurrency/quotes/historical from the
--                         one year backfill (source 'historical'). Supply that
--                         CoinMarketCap has not verified comes back as 0; it is
--                         kept as null, with the reason in supply_note.
--                         Volumes are the adjusted ones only (never *_reported).
--   cmc_regime_daily      one row per UTC day: CoinMarketCap's own fear and
--                         greed index (not alternative.me's), BTC and ETH
--                         dominance, total, stablecoin and DeFi market cap and
--                         derivatives volume (CoinMarketCap publishes no
--                         derivatives market cap)
--   cmc_category_daily    one row per category and UTC day, from
--                         /v1/cryptocurrency/categories, written only when the
--                         probe found the endpoint on this plan
--   cmc_endpoint_access   what the probe learned: one call per endpoint whose
--                         Basic plan access the documentation does not state.
--                         allowed true (HTTP 200), false (refused as not on the
--                         plan, which costs nothing) or null (not known yet)
--   cmc_backfill          the one year backfill's progress per id
--   cmc_credit_jobs       credits spent per UTC day and job, for Settings
--
-- The social.reddit_* metrics are retired (CoinGecko reports no Reddit
-- figures for any tracked coin, so they never read). An open lock's
-- condition on one is handed back to the core's fault check
-- (fault_checked_at null), which marks it faulty with the reason; nothing
-- else about it changes. No budget, cap or schedule changes.
--
-- Re-runnable. Rollback:
--   drop table if exists cmc_asset_info, cmc_quote_daily, cmc_regime_daily, cmc_category_daily,
--     cmc_endpoint_access, cmc_backfill, cmc_credit_jobs;
--   the reddit conditions the core marked: the 0046 rollback over
--     trade_condition_faults where reason like '%no longer read%'

create table if not exists cmc_asset_info (
    cmc_id                            integer primary key,
    slug                              text,
    name                              text,
    symbol                            text,
    description                       text check (description is null or length(description) <= 600),
    tags                              jsonb not null default '[]'::jsonb,
    category                          text,
    urls                              jsonb not null default '{}'::jsonb,
    contracts                         jsonb not null default '[]'::jsonb,
    date_added                        timestamptz,
    date_launched                     timestamptz,
    notice                            text,
    self_reported_circulating_supply  numeric,
    self_reported_market_cap          numeric,
    self_reported_tags                jsonb not null default '[]'::jsonb,
    infinite_supply                   boolean,
    fetched_at                        timestamptz not null default now()
);

create table if not exists cmc_quote_daily (
    cmc_id                       integer not null,
    day                          date not null,
    source                       text not null default 'latest' check (source in ('latest', 'historical')),
    price                        numeric,
    market_cap                   numeric,
    circulating_supply           numeric,
    total_supply                 numeric,
    max_supply                   numeric,
    supply_note                  text,
    unlocked_circulating_supply  numeric,
    unlocked_market_cap          numeric,
    fully_diluted_market_cap     numeric,
    market_cap_dominance         numeric,
    percent_change_1h            numeric,
    percent_change_24h           numeric,
    percent_change_7d            numeric,
    percent_change_30d           numeric,
    percent_change_60d           numeric,
    percent_change_90d           numeric,
    volume_24h                   numeric,
    volume_7d                    numeric,
    volume_30d                   numeric,
    cex_volume_24h               numeric,
    dex_volume_24h               numeric,
    tvl_ratio                    numeric,
    num_market_pairs             integer,
    cmc_rank                     integer,
    quoted_at                    timestamptz,
    fetched_at                   timestamptz not null default now(),
    primary key (cmc_id, day)
);
create index if not exists cmc_quote_daily_day on cmc_quote_daily (day);

create table if not exists cmc_regime_daily (
    day                     date primary key,
    fear_greed              integer check (fear_greed is null or fear_greed between 0 and 100),
    fear_greed_label        text,
    fear_greed_at           timestamptz,
    btc_dominance           numeric,
    eth_dominance           numeric,
    total_market_cap        numeric,
    stablecoin_market_cap   numeric,
    defi_market_cap         numeric,
    derivatives_volume_24h  numeric,
    fetched_at              timestamptz not null default now()
);

create table if not exists cmc_category_daily (
    day                date not null,
    category_id        text not null,
    name               text not null,
    title              text,
    num_tokens         integer,
    market_cap         numeric,
    market_cap_change  numeric,
    volume             numeric,
    volume_change      numeric,
    avg_price_change   numeric,
    fetched_at         timestamptz not null default now(),
    primary key (day, category_id)
);
create index if not exists cmc_category_daily_name on cmc_category_daily (lower(name), day);

create table if not exists cmc_endpoint_access (
    endpoint     text primary key,
    path         text not null,
    allowed      boolean,
    http_status  integer,
    error_code   integer,
    detail       text,
    credits      integer not null default 0,
    probed_at    timestamptz not null default now()
);

create table if not exists cmc_backfill (
    cmc_id      integer primary key,
    rows        integer not null default 0,
    credits     integer not null default 0,
    note        text,
    done_at     timestamptz,
    tried_at    timestamptz not null default now()
);

create table if not exists cmc_credit_jobs (
    day         date not null,
    job         text not null,
    credits     integer not null default 0,
    calls       integer not null default 0,
    updated_at  timestamptz not null default now(),
    primary key (day, job)
);

-- the retired reddit metrics: an open lock's condition on one goes back to
-- the core's fault check, which marks it faulty with the reason
update trade_thesis_predicates p set fault_checked_at = null
from trade_theses l
where l.id = p.lock_id and l.released_at is null and p.kind = 'hard'
  and p.spec->>'metric' like 'social.reddit\_%' and p.state <> 'faulty' and p.fault_checked_at is not null;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on cmc_asset_info, cmc_quote_daily, cmc_regime_daily, cmc_category_daily,
            cmc_endpoint_access, cmc_backfill, cmc_credit_jobs to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on cmc_asset_info, cmc_quote_daily, cmc_regime_daily, cmc_category_daily,
            cmc_endpoint_access to research_worker;
    end if;
end
$$;
