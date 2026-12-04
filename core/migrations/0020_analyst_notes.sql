-- The personal analyst's notes (PLAN-v3 M3, M4 and M6), in the feature's own
-- tables: nothing here is read by another feature, and these tables read
-- no other feature's rows.
--
-- A note is about one token and is shared by every visitor for 24 hours.
-- It is written when a wallet that holds the token is read (its scope is a
-- hash of the address and its short form, never the full address) or when
-- the coin is asked for. Its figures are analyst_fact rows: each names the
-- stored CoinGecko answer (mandate.response, the shared answer store) and
-- the JSON path it was read at.

create table if not exists mandate.analyst_fact (
    id            bigint generated always as identity primary key,
    mint          text not null,
    measure       text not null default '',
    name          text not null,
    label         text not null default '',
    value         numeric,
    text_value    text,
    unit          text not null default '',
    display       text not null default '',
    as_of         timestamptz not null,
    source        text not null default 'coingecko' check (source in ('coingecko', 'solana_rpc', 'derived')),
    response_hash text references mandate.response (hash),
    json_path     text,
    formula       text,
    worked        text,
    created_at    timestamptz not null default now()
);
create index if not exists analyst_fact_mint on mandate.analyst_fact (mint, created_at desc);

-- status: writing (facts read, waiting for the writer), ready (passed the
-- review and the number check), refused (the review or the number check
-- refused it twice), failed (no reply, or the day's AI limit).
-- canonical is the exact bytes fingerprinted; sha256 is their hex digest.
-- The fingerprint columns follow one memo through: fingerprint_signature
-- and fingerprint_last_valid are written before the first send, so a crash
-- after sending is settled from Solana and never sends a second memo.
create table if not exists mandate.analyst_note (
    id                     bigint generated always as identity primary key,
    mint                   text not null,
    symbol                 text not null default '',
    name                   text not null default '',
    coin_id                text not null default '',
    wallet_hash            text not null default '',
    wallet_short           text not null default '',
    status                 text not null default 'writing' check (status in ('writing', 'ready', 'refused', 'failed')),
    attempts               int not null default 0,
    claimed_at             timestamptz,
    fact_ids               bigint[] not null default '{}',
    case_for               text not null default '',
    case_against           text not null default '',
    text                   text not null default '',
    call                   jsonb,
    verdict                text not null default '',
    number_check           jsonb,
    refused                jsonb,
    error                  text not null default '',
    model                  text not null default '',
    cost_usd               numeric not null default 0,
    canonical              text,
    sha256                 text,
    created_at             timestamptz not null default now(),
    written_at             timestamptz,
    fingerprint_state      text not null default '' check (fingerprint_state in ('', 'sending', 'landed', 'refused')),
    fingerprint_memo       text,
    fingerprint_signature  text,
    fingerprint_last_valid bigint,
    fingerprint_slot       bigint,
    fingerprinted_at       timestamptz,
    fingerprint_error      text not null default ''
);
create unique index if not exists analyst_note_one_writing on mandate.analyst_note (mint) where status = 'writing';
create index if not exists analyst_note_mint on mandate.analyst_note (mint, created_at desc);
create index if not exists analyst_note_wallet on mandate.analyst_note (wallet_hash, created_at desc) where wallet_hash <> '';
create unique index if not exists analyst_note_sha on mandate.analyst_note (sha256) where sha256 is not null;

-- 3 to 5 conditions a note is judged by: a measure from the closed list,
-- a comparison and a limit (a number, or a word for the authorities).
create table if not exists mandate.analyst_condition (
    id          bigint generated always as identity primary key,
    note_id     bigint not null references mandate.analyst_note (id) on delete cascade,
    n           int not null,
    measure     text not null,
    op          text not null check (op in ('lt', 'lte', 'gt', 'gte', 'eq')),
    limit_value numeric,
    limit_text  text,
    unit        text not null default '',
    sentence    text not null,
    why         text not null default '',
    fact_ids    bigint[] not null default '{}',
    unique (note_id, n)
);

-- Each reading of a condition: the one taken when the note was written,
-- then the daily checks (M5). state: holds, close (holds, within a tenth
-- of its limit), broken, unknown (could not check; why says so).
create table if not exists mandate.analyst_reading (
    id           bigint generated always as identity primary key,
    condition_id bigint not null references mandate.analyst_condition (id) on delete cascade,
    fact_id      bigint references mandate.analyst_fact (id),
    value        numeric,
    text_value   text,
    state        text not null check (state in ('holds', 'close', 'broken', 'unknown')),
    why          text not null default '',
    read_at      timestamptz not null default now()
);
create index if not exists analyst_reading_condition on mandate.analyst_reading (condition_id, read_at desc);

-- A wallet's holdings as read for its notes: the largest 12 by value, SOL
-- and stablecoins listed and not judged. One read is one read_at.
create table if not exists mandate.analyst_holding (
    id            bigint generated always as identity primary key,
    wallet_hash   text not null,
    wallet_short  text not null,
    read_at       timestamptz not null,
    rank          int not null,
    mint          text not null,
    symbol        text not null default '',
    value_usd     numeric,
    value_fact_id bigint references mandate.analyst_fact (id),
    judged        boolean not null,
    why_not       text not null default '',
    more          int not null default 0
);
create index if not exists analyst_holding_wallet on mandate.analyst_holding (wallet_hash, read_at desc);

-- What the notes cost in AI, counted against their own daily limit.
create table if not exists mandate.analyst_cost (
    id         bigint generated always as identity primary key,
    note_id    bigint references mandate.analyst_note (id) on delete set null,
    role       text not null,
    model      text not null,
    tokens_in  int not null default 0,
    tokens_out int not null default 0,
    usd        numeric not null default 0,
    at         timestamptz not null default now()
);
create index if not exists analyst_cost_at on mandate.analyst_cost (at);
