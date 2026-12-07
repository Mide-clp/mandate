-- What a signed-in wallet did itself: research in depth it started and the
-- coins it added to or took off its list. Shown in Activity to that wallet
-- only, never to someone viewing the same address. The wallet is kept as its
-- hash; DELETE /api/me removes its rows.
create table if not exists mandate.user_event (
  id          bigint generated always as identity primary key,
  wallet_hash text not null,
  kind        text not null check (kind in ('dive', 'list_add', 'list_remove')),
  mint        text not null,
  symbol      text not null default '',
  at          timestamptz not null default now()
);
create index if not exists user_event_wallet on mandate.user_event (wallet_hash, at desc);

-- Each wallet's latest holdings read, kept even when it found no coin, so a
-- wallet read and found empty is worth $0 rather than "not read".
create table if not exists mandate.wallet_read (
  wallet_hash  text primary key,
  wallet_short text not null,
  read_at      timestamptz not null,
  coins        int not null
);
