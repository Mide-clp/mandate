-- The Squads a signed-in wallet keeps on Mandate: ones it saved with a label,
-- and ones Solana lists it as a member of (found by member_scan). Only the
-- owner reads, labels or removes them; a member's Squads cannot be removed.
create table if not exists mandate.user_squads (
    owner_hash text not null,
    multisig   text not null,
    label      text not null default '' check (length(label) <= 40),
    saved      boolean not null default false,
    member     boolean not null default false,
    added_at   timestamptz not null default now(),
    primary key (owner_hash, multisig)
);

-- When Solana was last asked which Squads a wallet is a member of.
create table if not exists mandate.user_squads_scan (
    owner_hash text primary key,
    at         timestamptz not null default now()
);
