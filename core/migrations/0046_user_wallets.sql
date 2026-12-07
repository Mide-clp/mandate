-- The wallets a signed-in wallet has checked on Mandate, with the label its
-- owner gave each. Only the owner reads, labels or forgets them.
create table if not exists mandate.user_wallet (
    owner_hash  text not null,
    address     text not null,
    label       text not null default '' check (length(label) <= 40),
    checked_at  timestamptz not null default now(),
    labelled_at timestamptz,
    primary key (owner_hash, address)
);
create index if not exists user_wallet_recent on mandate.user_wallet (owner_hash, checked_at desc);
