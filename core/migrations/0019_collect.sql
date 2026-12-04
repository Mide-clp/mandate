-- The daily collection (PLAN-v3 1e, "cannot be backfilled"): once a day,
-- pool money, holders, top-10 share and creator share for the demo wallet's
-- tokens and the tokens Mandate's notes cover. CoinGecko only ever answers
-- these "now", so a past value exists only if it was stored on the day.
-- Only internal/collect writes these tables; the per-token measures read
-- them for history.

-- The tokens collected. sources says why each is on the list
-- (demo_wallet, note, listed by MANDATE_COLLECT_MINTS). A token not listed
-- on a day is not read that day.
create table if not exists mandate.collect_token (
    network     text not null,
    address     text not null,
    symbol      text not null default '',
    name        text not null default '',
    sources     text[] not null default '{}',
    first_day   date not null,
    last_day    date not null,
    primary key (network, address)
);

-- One run a UTC day. A run that started and never finished may be taken
-- over after two hours.
create table if not exists mandate.collect_run (
    day         date primary key,
    started_at  timestamptz not null default now(),
    finished_at timestamptz,
    tokens      int not null default 0,
    readings    int not null default 0,
    calls       int not null default 0,
    note        text not null default ''
);

-- One reading of one measure (internal/tokenmeasures ids) for one token on
-- one day; pool is set for a single pool's money. Every reading names the
-- stored CoinGecko answer and the JSON path it came from.
create table if not exists mandate.collect_reading (
    day           date not null,
    network       text not null,
    address       text not null,
    measure       text not null,
    pool          text not null default '',
    value         double precision,
    text          text,
    unit          text not null default '',
    response_hash text not null references mandate.response (hash),
    json_path     text not null,
    fetched_at    timestamptz not null,
    primary key (day, network, address, measure, pool),
    check (value is not null or text is not null)
);
create index if not exists collect_reading_token on mandate.collect_reading (network, address, measure, day desc);
