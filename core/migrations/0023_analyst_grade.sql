-- The 7-day result of each of Mandate's own calls (PLAN-v3 M1), in the
-- notes feature's own tables. internal/callrecord is the only writer.
--
-- Once a note is 7 days old, the token's and its benchmark's CoinGecko
-- prices at 7 days after written_at are read from stored answers
-- (mandate.response, by hash, with the JSON path of each price), the
-- note's own rule is applied (internal/notes Grade), and one row is
-- stored. A row is written once and never changes: the trigger below
-- refuses any update.

create table if not exists mandate.analyst_grade (
    note_id             bigint primary key references mandate.analyst_note (id) on delete cascade,
    horizon_days        int not null default 7 check (horizon_days = 7),
    target_at           timestamptz not null, -- written_at + 7 days
    benchmark           text not null,
    said                text not null check (said in ('ahead', 'behind', 'within')),
    came                text not null check (came in ('ahead', 'behind', 'within')),
    is_right            boolean not null,
    gap_points          numeric not null, -- the token's change less the benchmark's, in percentage points
    token_start_usd     numeric not null,
    bench_start_usd     numeric not null,
    token_usd           numeric not null,
    token_at            timestamptz not null,
    token_response_hash text not null references mandate.response (hash),
    token_json_path     text not null,
    bench_usd           numeric not null,
    bench_at            timestamptz not null,
    bench_response_hash text not null references mandate.response (hash),
    bench_json_path     text not null,
    graded_at           timestamptz not null default now()
);
create index if not exists analyst_grade_graded on mandate.analyst_grade (graded_at);

create or replace function mandate.analyst_grade_never_changes() returns trigger language plpgsql as $$
begin
    raise exception 'a stored 7-day result never changes (note %)', old.note_id;
end
$$;
drop trigger if exists analyst_grade_never_changes on mandate.analyst_grade;
create trigger analyst_grade_never_changes before update on mandate.analyst_grade
    for each row execute function mandate.analyst_grade_never_changes();

-- A note that is due but could not be graded yet (CoinGecko had no price
-- near the time, or did not answer): when it was last tried and why, so
-- it is tried again later and never more than once every few hours.
create table if not exists mandate.analyst_grade_try (
    note_id bigint primary key references mandate.analyst_note (id) on delete cascade,
    tries   int not null default 0,
    last_at timestamptz not null,
    why     text not null default ''
);
