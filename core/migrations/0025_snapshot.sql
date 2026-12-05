-- The no-keys snapshot (PLAN-v3 1f, Fri 11): a copy with no CoinGecko key
-- and no notes of its own opens on a labelled snapshot of Mandate's own
-- copy (internal/snapshot). Its rows are marked snapshot = true and are
-- read-only: the note writer, the daily check, the batches, the 7-day
-- results, the fingerprint sender and retention never run on, change or
-- resend them. A copy that later starts with a key removes them and writes
-- its own. Additive: every existing row stays snapshot = false.

-- One loaded snapshot at most: the day it was taken, its sentence and when
-- it was loaded.
create table if not exists mandate.snapshot (
    one       boolean primary key default true check (one),
    taken_on  date not null,
    about     text not null default '', -- the snapshot's own sentence
    format    int not null,
    notes     int not null default 0,
    loaded_at timestamptz not null default now()
);

alter table mandate.analyst_note add column if not exists snapshot boolean not null default false;
alter table mandate.analyst_fact add column if not exists snapshot boolean not null default false;
alter table mandate.response add column if not exists snapshot boolean not null default false;
alter table mandate.watchset add column if not exists snapshot boolean not null default false;
alter table mandate.watchset_coin add column if not exists snapshot boolean not null default false;
alter table mandate.watchset_dropped add column if not exists snapshot boolean not null default false;
alter table mandate.watchset_batch add column if not exists snapshot boolean not null default false;
