-- The coins each visitor opened, a row a coin a day: a coin opened before is
-- the visitor's and always opens; a coin new to them counts against the
-- day's coin opens. The visitor is kept as a keyed hash of its address, or
-- the signed-in wallet's hash, never in full.
create table if not exists mandate.coin_open (
  visitor text not null,
  mint    text not null,
  day     date not null,
  own     boolean not null default false, -- the visitor's own coin: never counted
  at      timestamptz not null default now(),
  primary key (visitor, mint, day)
);
create index if not exists coin_open_day on mandate.coin_open (visitor, day);
