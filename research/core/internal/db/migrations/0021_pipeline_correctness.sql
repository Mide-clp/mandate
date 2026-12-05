-- Research pipeline correctness.

-- Spend is never lost. A call the price table cannot price keeps its null
-- cost and its reason, and carries an estimate beside it so the budget
-- still counts it. legacy_run_cost marks a row backfilled from a run's old
-- cost figure (a run that failed or timed out before the ledger kept it);
-- no_result marks a session that ended with no usage at all (a timeout or a
-- crash mid session), counted at an estimate.
alter table cost_ledger add column if not exists estimated_usd numeric(14,8);
alter table cost_ledger drop constraint if exists cost_ledger_unpriced_reason_check;
alter table cost_ledger add constraint cost_ledger_unpriced_reason_check
  check (unpriced_reason in ('no_usage','no_price_row','unknown_provider','sdk_estimate_only','legacy_run_cost','no_result'));
alter table cost_ledger drop constraint if exists cost_ledger_estimate_only_unpriced;
alter table cost_ledger add constraint cost_ledger_estimate_only_unpriced check (estimated_usd is null or cost_usd is null);

-- Billing is not a rate limit. A cooldown says which it is and when it
-- began, so a billing cooldown can be released by the operator (the switch
-- or Use it now) or by a balance check newer than it.
alter table provider_status add column if not exists cooldown_kind text
  check (cooldown_kind is null or cooldown_kind in ('rate', 'outage', 'billing'));
alter table provider_status add column if not exists cooled_at timestamptz;

-- A deferral (waiting on a provider) is not an attempt. Deferrals are
-- counted on their own and capped: past the cap the job is parked (still
-- queued, with a plain reason and parked_at set) until a provider is
-- released or switched on.
alter table jobs add column if not exists deferrals int not null default 0;
alter table jobs add column if not exists parked_at timestamptz;

-- The retro of a closed position: graded by the worker's retro handler from
-- the job the exit transaction enqueues, with no AI call.
create table if not exists position_retros (
    id               bigserial primary key,
    job_id           uuid not null unique references jobs (id),
    subject_id       uuid references subjects (id),
    portfolio_id     uuid,
    thesis_id        uuid,
    report_id        uuid,
    name             text,
    entry_avg        numeric,
    exit_avg         numeric,
    realized         numeric,
    return_pct       numeric,
    hold_days        numeric,
    opened_at        timestamptz,
    closed_at        timestamptz,
    direction        text,                  -- the thesis direction at entry: undervalued, overvalued, neutral
    verdict          text not null check (verdict in ('right', 'wrong', 'flat', 'no_thesis')),
    predicate_states jsonb not null default '[]',
    created_at       timestamptz not null default now()
);
create index if not exists position_retros_subject on position_retros (subject_id, created_at desc);

-- The worker writes position_retros (0019 grants the worker by name; the
-- core has default privileges). Guarded so the file runs before 0019's
-- roles exist on a fresh database too.
do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select, insert on public.position_retros to research_worker;
        grant usage, select on sequence public.position_retros_id_seq to research_worker;
    end if;
end
$$;
