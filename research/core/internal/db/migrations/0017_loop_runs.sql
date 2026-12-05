-- Loop reliability: the last run of every scheduled loop, so a loop whose slot
-- passed while the core was down runs at start instead of waiting a day, and
-- so a silent loop can be seen. One row per loop name; the core upserts it.
-- The worker writes its own heartbeat row here too (name 'worker:<host>').
create table if not exists loop_runs (
    name          text primary key,
    last_started  timestamptz,
    last_finished timestamptz,
    last_ok       boolean,
    last_error    text,
    runs          bigint not null default 0,
    updated_at    timestamptz not null default now()
);
