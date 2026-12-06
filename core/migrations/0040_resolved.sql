-- Answers of the paste box that do not change: a coin's address, a ticker,
-- a multisig. Keyed by a hash of the text; a wallet's answer is never kept.
create table if not exists mandate.resolved (
    key_hash text primary key,
    kind     text not null,
    id       text not null,
    symbol   text not null default '',
    name     text not null default '',
    mint     text not null default '',
    at       timestamptz not null default now()
);
