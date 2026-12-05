-- More places to find coins than DexScreener, which lists mostly memecoins.
-- Four new feeds, each with its own switch (feed_<name>_enabled) and none with AI:
--
--   exchange_listings     Binance, Coinbase and OKX spot markets once a day;
--                         a base asset new on any of them is a find
--   geckoterminal         trending pools on chosen networks, above floors
--   defillama_fees        protocols whose fees grew strongly in 7 days
--   coingecko_categories  every CoinGecko category once a day, and which
--                         large coins sit in the categories labels use
--
-- The tables below are what those feeds remember between polls. Every
-- statement is re-runnable.

-- One row per (exchange, base asset): what each exchange lists. The first
-- snapshot of an exchange only seeds (seeded true): nothing it holds is new.
-- A row added later is a listing; emitted_at is set once it became a find,
-- and cg_id once its symbol was matched to a CoinGecko coin.
create table if not exists exchange_assets (
    exchange    text not null,
    base        text not null,
    quotes      text[] not null default '{}',
    first_seen  timestamptz not null default now(),
    last_seen   timestamptz not null default now(),
    seeded      boolean not null default false,
    cg_id       text,
    cg_matches  int,
    emitted_at  timestamptz,
    primary key (exchange, base)
);
create index if not exists exchange_assets_pending on exchange_assets (first_seen) where not seeded and emitted_at is null;

-- One row per snapshot taken: when, how many assets, how many were new.
create table if not exists exchange_snapshots (
    id        bigserial primary key,
    exchange  text not null,
    taken_at  timestamptz not null default now(),
    assets    int not null,
    added     int not null,
    seeded    boolean not null default false
);
create index if not exists exchange_snapshots_exchange on exchange_snapshots (exchange, taken_at desc);

-- CoinGecko's coin list (id, symbol, name), refreshed at most once a day, to
-- match an exchange's ticker to a coin.
create table if not exists cg_coins (
    id         text primary key,
    symbol     text not null,
    name       text not null,
    fetched_at timestamptz not null default now()
);
create index if not exists cg_coins_symbol on cg_coins (lower(symbol));

-- A daily snapshot of every CoinGecko category: the raw material of the
-- theme work. Nothing reads it for decisions yet.
create table if not exists category_snapshots (
    day          date not null,
    category_id  text not null,
    name         text not null,
    market_cap   double precision,
    change_24h   double precision,
    volume_24h   double precision,
    top_coins    text[] not null default '{}',
    taken_at     timestamptz not null default now(),
    primary key (day, category_id)
);

-- Which coins sit in the categories the labels use (the largest 250 of each
-- by market cap), refreshed daily: a coin's category tags.
create table if not exists coin_categories (
    coin_id      text not null,
    category_id  text not null,
    rank         int,
    seen_at      timestamptz not null default now(),
    primary key (coin_id, category_id)
);
create index if not exists coin_categories_category on coin_categories (category_id);

-- The core role reads and writes these (0019 gave it default privileges on
-- new tables already; the grants are repeated for databases where the
-- migration runs as another owner).
do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on exchange_assets, exchange_snapshots, cg_coins, category_snapshots, coin_categories to research_core;
        grant usage, select on sequence exchange_snapshots_id_seq to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on coin_categories, category_snapshots to research_worker;
    end if;
end $$;
