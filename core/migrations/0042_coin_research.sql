-- What Mandate reads about a coin with no AI, once for everyone who opens
-- it: the pack (what it is, market, pools, holders, the mint account,
-- fees) once a day, and the price chart more often while the coin is being
-- opened. Opening a coin reads these rows and asks no provider.
create table if not exists mandate.coin_research (
    mint       text primary key,
    symbol     text not null default '',
    name       text not null default '',
    coin_id    text not null default '',
    first_at   timestamptz not null default now(),
    opened_at  timestamptz,
    pack       jsonb,
    pack_at    timestamptz,
    chart      jsonb,
    chart_at   timestamptz,
    tried_at   timestamptz,
    tries      integer not null default 0,
    error      text not null default ''
);
create index if not exists coin_research_due on mandate.coin_research (pack_at nulls first);
