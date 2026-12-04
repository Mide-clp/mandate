-- The public check-up: anyone pastes a Squads or wallet address, with no
-- sign-in, and gets a report. id is the share link itself: 128 random bits
-- or more, URL-safe; nothing lists check-ups, so only whoever has the link
-- can open one. requester is a keyed hash of the caller (never the raw IP),
-- kept only to count new check-ups per hour (fair use).
create table if not exists mandate.checkup (
    id          text primary key check (length(id) >= 22),
    address     text not null,
    kind        text not null default '' check (kind in ('', 'squads', 'squads_vault', 'wallet')),
    status      text not null default 'working' check (status in ('working', 'ready', 'could_not_finish')),
    step        text not null default 'waiting',
    step_detail jsonb not null default '{}',
    monthly_spend_usd numeric,
    report      jsonb,
    reason      text not null default '',
    requester   text not null default '',
    reused_from text,
    created_at  timestamptz not null default now(),
    finished_at timestamptz
);
create index if not exists checkup_address on mandate.checkup (address, created_at desc);
create index if not exists checkup_requester on mandate.checkup (requester, created_at desc);

-- Facts made for a check-up carry its id and no team; a team's facts never
-- carry one. Team queries that also read shared facts (team_id is null)
-- leave check-up facts out, and check-up queries read only their own.
alter table mandate.fact add column if not exists checkup_id text references mandate.checkup (id) on delete cascade;
do $$ begin
    if not exists (select 1 from pg_constraint where conname = 'fact_one_scope') then
        alter table mandate.fact add constraint fact_one_scope check (checkup_id is null or team_id is null);
    end if;
end $$;
create index if not exists fact_checkup on mandate.fact (checkup_id) where checkup_id is not null;

-- The worker never reads check-ups.
revoke all on mandate.checkup from mandate_worker;
