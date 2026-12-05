-- CoinMarketCap as a price and identity fallback, and a link to the asset
-- there, as for CoinGecko and DexScreener; the main source when those find
-- no pair.
--
-- Off until the keys folder holds coinmarketcap_api_key. With no key nothing
-- here is written to, and nothing
-- reads it but the identity block (a null slug gives no link).
--
--   subject_tokens.cmc_id          the CoinMarketCap id the asset is quoted by
--   subject_tokens.cmc_slug        its slug, for https://coinmarketcap.com/currencies/{slug}/
--   subject_tokens.cmc_source      how it was matched: 'map' (the daily id map,
--                                  matched by the core) or 'operator' (chosen by
--                                  hand; the match never overwrites it)
--   subject_tokens.cmc_note        the match in words, or why there is none
--   subject_tokens.cmc_checked_at  when the match last ran; null is due
--   subject_tokens.price_misses    scheduled price checks in a row the usual
--                                  sources (CoinGecko, DexScreener) gave no price
--   subject_tokens.cmc_main_since  set when CoinMarketCap became the asset's
--                                  first price source (core/internal/prices,
--                                  MainAfter misses and CoinMarketCap answered)
--   subject_tokens.cmc_probe_at    when the usual sources were last tried again
--                                  for an asset CoinMarketCap prices first
--   cmc_map                        the id map (/v1/cryptocurrency/map, active
--                                  coins with their platform), read at most once
--                                  a day and matched locally
--   cmc_key_usage                  the key's own usage as /v1/key/info reports it
--                                  (that call costs no credits), one row
--
-- Credits are counted per UTC day in api_calls (host pro-api.coinmarketcap.com),
-- the table the FMP day already uses; the guard in core/internal/cmc reads it.
--
-- Re-runnable. Rollback:
--   drop table if exists cmc_key_usage, cmc_map;
--   alter table subject_tokens drop column if exists cmc_id, drop column if exists cmc_slug,
--     drop column if exists cmc_source, drop column if exists cmc_note, drop column if exists cmc_checked_at,
--     drop column if exists price_misses, drop column if exists cmc_main_since, drop column if exists cmc_probe_at;
--   delete from api_calls where host = 'pro-api.coinmarketcap.com';
--   delete from connection_status where name = 'coinmarketcap';
--   delete from price_history where source in ('coinmarketcap', 'coinmarketcap_dex');  -- only if the marks must go too

alter table subject_tokens add column if not exists cmc_id integer;
alter table subject_tokens add column if not exists cmc_slug text;
alter table subject_tokens add column if not exists cmc_source text;
alter table subject_tokens add column if not exists cmc_note text;
alter table subject_tokens add column if not exists cmc_checked_at timestamptz;
alter table subject_tokens add column if not exists price_misses integer not null default 0;
alter table subject_tokens add column if not exists cmc_main_since timestamptz;
alter table subject_tokens add column if not exists cmc_probe_at timestamptz;

alter table subject_tokens drop constraint if exists subject_tokens_cmc_source_check;
alter table subject_tokens add constraint subject_tokens_cmc_source_check
    check (cmc_source is null or cmc_source in ('map', 'operator'));
alter table subject_tokens drop constraint if exists subject_tokens_cmc_slug_check;
alter table subject_tokens add constraint subject_tokens_cmc_slug_check
    check (cmc_slug is null or cmc_slug ~ '^[a-z0-9][a-z0-9-]*$');

create table if not exists cmc_map (
    id             integer primary key,
    name           text not null,
    symbol         text not null,
    slug           text not null,
    rank           integer,
    platform_slug  text,
    token_address  text,
    fetched_at     timestamptz not null default now()
);
create index if not exists cmc_map_symbol on cmc_map (lower(symbol));
create index if not exists cmc_map_slug on cmc_map (slug);
create index if not exists cmc_map_token on cmc_map (lower(token_address)) where token_address is not null;

create table if not exists cmc_key_usage (
    one            boolean primary key default true check (one),
    day_used       integer,
    month_used     integer,
    month_limit    integer,
    minute_limit   integer,
    read_at        timestamptz not null default now()
);

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on cmc_map, cmc_key_usage to research_core;
    end if;
end
$$;
