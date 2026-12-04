-- The watch set (PLAN-v3 M8): the fixed, public list of coins Mandate
-- writes notes on, frozen once by rule on 5 Dec 2026, before any note is
-- written, and the three daily batches that write them. The feature's own
-- tables; internal/watchset is the only writer.
--
-- One frozen list ever: the single row of watchset says when it was frozen
-- and from which stored CoinGecko answers (mandate.response, by hash).

create table if not exists mandate.watchset (
    one             boolean primary key default true check (one),
    frozen_at       timestamptz not null,
    rule            text not null,
    drop_rule       text not null,
    mint_source     text not null,
    markets_url     text not null,
    markets_hash    text not null,
    list_hash       text not null,
    category_hashes jsonb not null default '{}'
);

-- The 60 coins, ranked by market value as CoinGecko gave it at freezing.
create table if not exists mandate.watchset_coin (
    rank            int primary key check (rank between 1 and 60),
    coin_id         text not null unique,
    symbol          text not null,
    name            text not null default '',
    mint            text not null unique,
    market_cap_usd  numeric not null,
    market_cap_rank int,
    price_usd       numeric,
    frozen_at       timestamptz not null,
    response_hash   text not null
);

-- Every coin above the 60th kept that the rule left out, and why.
create table if not exists mandate.watchset_dropped (
    position        int primary key, -- its place in CoinGecko's answer, from 1
    coin_id         text not null,
    symbol          text not null default '',
    name            text not null default '',
    market_cap_usd  numeric,
    reason          text not null
);

-- One batch a day, never run twice: day 1 is ranks 1 to 20 and the demo
-- wallet's holdings, day 2 ranks 21 to 40, day 3 ranks 41 to 60.
create table if not exists mandate.watchset_batch (
    day          int primary key check (day between 1 and 3),
    started_at   timestamptz not null default now(),
    finished_at  timestamptz,
    ranks        text not null,
    started      int not null default 0, -- notes started
    skipped      int not null default 0, -- coins with a note from the last 24 hours
    failed       int not null default 0, -- coins whose note could not be started
    wallet_notes int not null default 0, -- notes started on the demo wallet's holdings (day 1)
    note         text not null default ''
);
