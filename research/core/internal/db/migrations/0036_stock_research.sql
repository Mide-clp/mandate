-- Stock research: a deep dive and a thesis for a stock on any watchlist, as
-- for a coin.
--
-- Identity. A stock stays one
-- subjects row of kind 'stock' with:
--
--   chain       the ISO 10383 MIC of its listing (XNAS, XNYS, XASE, BATS,
--               OTCM); empty until the identity resolver has run
--   identifier  the ticker, upper case
--   meta        the resolver's block, merged into the existing jsonb (the
--               least invasive place: the asset identity code already reads
--               meta.cik and meta.exchange, and no new column is needed):
--                 cik            "320193" style, no leading zeros
--                 exchange       the exchange as people say it (Nasdaq, NYSE)
--                 sic, sic_description   SEC's industry code and words
--                 sector, industry       FMP's profile words
--                 fiscal_year_end        MMDD from EDGAR
--                 identity_at, identity_source   when and from what
--
-- The core resolves it (core/internal/equity) from SEC EDGAR
-- company_tickers_exchange.json and submissions, then one FMP profile call,
-- when a stock is added to a list and once at every core start for stocks
-- already watched or held whose meta has no cik. Nothing here moves a row:
-- the backfill runs in the core, at deploy.
--
-- Shared data quotas. FMP's free key allows 250 calls a day for the whole
-- key, and the core's price loop, the core's identity resolver and the
-- worker's research tools now all spend it. api_calls counts calls per host
-- per UTC day in one place, so the three share one allowance: each caller
-- increments the row only while it is under its own ceiling (the price loop
-- stops lower, so research always has calls left). SEC needs no count (no
-- key, a rate limit only), so it has no row.
--
-- Ledger kinds. The four equity researchers (business, fundamentals,
-- ownership, news) bill their model calls under their own names, like the
-- crypto ones; the equity Contrarian and Synthesis bill as contrarian and
-- synthesis.
--
-- Re-runnable. Rollback: drop table api_calls; put the cost_ledger kind check
-- back to the 0008 list (after deleting or relabelling rows of the four new
-- kinds); clear the identity keys with update subjects set meta = meta - 'cik'
-- - 'sic' - 'sic_description' - 'sector' - 'industry' - 'fiscal_year_end' -
-- 'identity_at' - 'identity_source', chain = null where kind = 'stock'.

create table if not exists api_calls (
    day         date not null,
    host        text not null,
    calls       int not null default 0,
    updated_at  timestamptz not null default now(),
    primary key (day, host)
);

alter table cost_ledger drop constraint if exists cost_ledger_kind_check;
alter table cost_ledger add constraint cost_ledger_kind_check
    check (kind in ('gate', 'scout', 'project', 'social', 'narrative', 'onchain', 'contrarian', 'synthesis', 'other',
                    'business', 'fundamentals', 'ownership', 'news'));

-- A stock is found by its ticker whatever its exchange (the add bar sends a
-- ticker; the resolver fills the exchange later).
create index if not exists subjects_stock_ticker on subjects (upper(identifier)) where kind = 'stock';

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on api_calls to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select, insert, update on api_calls to research_worker;
    end if;
end
$$;
