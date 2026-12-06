-- A signed-in wallet's own list: coins it asked Mandate to follow and does
-- not have to hold. Only the wallet's owner adds to it; Mandate never does.
-- The wallet is kept as its hash and short form, never in full.
create table if not exists mandate.user_list (
    wallet_hash  text not null,
    wallet_short text not null,
    mint         text not null,
    symbol       text not null default '',
    name         text not null default '',
    added_at     timestamptz not null default now(),
    added_price  numeric,
    primary key (wallet_hash, mint)
);
