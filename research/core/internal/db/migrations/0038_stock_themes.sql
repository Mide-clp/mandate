-- Stock themes: the themes layer of 0037 extended to US stocks.
--
-- A stock theme is the same themes row with market 'stocks' and benchmark
-- 'SPY'. Its category is one of a curated list of about 30 sector and
-- thematic ETFs ('etf:URA'); its members are the ETF's holdings as stock
-- keys ('us:CCJ') in the same theme_members and theme_member_daily tables
-- (daily close and dollar volume from Yahoo's chart history, market cap from
-- SEC shares outstanding times the close). New here:
--
--   theme_etf_holdings   one row per ETF: its largest holdings from the
--                        latest N-PORT-P filing on SEC EDGAR matched to
--                        tickers by name, or the curated list when EDGAR
--                        could not be read, with the source, the filing date
--                        and what failed
--   theme_signals.kind   gains etf_breakout (an ETF ahead of SPY on rising
--                        volume) and earnings_cluster (several holdings of
--                        one ETF beat estimates and jumped against SPY)
--
-- The stage, its switch (themes_enabled), its $0.05 daily budget and the
-- drafting cap (themes_daily_ai_cap, shared by both markets) are 0037's; no
-- budget moves here.
--
-- Re-runnable. Rollback: delete from theme_signals where kind in
-- ('etf_breakout', 'earnings_cluster'); put theme_signals_kind_check back to
-- its 0037 list; drop table theme_etf_holdings; stock themes are themes rows
-- with market = 'stocks' (delete them as 0037's rollback deletes themes).

create table if not exists theme_etf_holdings (
    etf         text primary key,
    source      text not null check (source in ('nport', 'curated')),
    filed       date,
    url         text,
    holdings    jsonb not null default '[]',
    unmatched   int not null default 0,
    error       text,
    fetched_at  timestamptz not null default now()
);

alter table theme_signals drop constraint if exists theme_signals_kind_check;
alter table theme_signals add constraint theme_signals_kind_check check (kind in
    ('category_breakout', 'leader_breakout', 'breadth', 'cluster', 'tvl_rotation', 'news_velocity',
     'etf_breakout', 'earnings_cluster'));

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on theme_etf_holdings to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on theme_etf_holdings to research_worker;
    end if;
end
$$;
