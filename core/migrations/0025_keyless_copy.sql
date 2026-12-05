-- A read-only copy of notes for a copy without keys. Retired: 0029 drops
-- what this made. Kept so a database migrated before stays in step.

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
