-- Notes for signed-in wallets (PLAN-v3 M3 and M5; coordinator, 5 Dec):
-- a wallet's owner, signed in with that wallet, who opens its Holdings
-- gets a note on each of its largest 12 judged holdings, and their
-- conditions are checked every day.
--
-- owner_wallet lists those wallets. Only the signed-in owner adds their
-- own wallet (internal/holdings). The address is kept, as sessions keep
-- it, so the analyst can read the wallet; it is never logged in full and
-- never sent to a browser. wallet_hash is notes.WalletHash, the key the
-- holdings reads are stored under. A wallet whose owner has not signed in
-- for 7 days is passed no more and removed at the next pass.
--
-- The notes themselves stay the coin's notes: shared by every wallet for
-- 24 hours, and never holding a wallet address. No snapshot copies these
-- tables.
create table if not exists mandate.owner_wallet (
    wallet_hash  text primary key,
    address      text not null,
    wallet_short text not null,
    added_at     timestamptz not null default now(),
    signed_at    timestamptz not null default now(), -- the owner's latest visit, signed in
    passed_at    timestamptz,                        -- the analyst's latest pass over it
    queued       int not null default 0              -- notes that pass started
);
create index if not exists owner_wallet_signed on mandate.owner_wallet (signed_at);
create index if not exists owner_wallet_passed on mandate.owner_wallet (passed_at);

-- The analyst's latest pass over these wallets, so the core (which never
-- starts a note) can tell an owner the truth: notes are coming, the day's
-- caps are full, or notes cannot start now. kind is ok, full (the day's
-- wallets are passed), day (the day's notes or AI limit), refused (the AI
-- provider turns notes away) or off (no keys, Stop everything, a snapshot).
create table if not exists mandate.owner_pass (
    one          boolean primary key default true check (one),
    at           timestamptz not null,
    kind         text not null,
    per_day      int not null default 0,
    passed_today int not null default 0,
    every_secs   int not null default 0
);
