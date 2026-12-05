-- Faulty conditions never break a trade, and a broken thesis shows the
-- figures it broke on.
--
-- An example. PUMP's trade broke on its fatal condition
-- revenue_floor, "30-day protocol revenue annualized stays above $400M",
-- whose metric is chain.tvl (total value locked, not revenue), with the rule
-- lt 400000000. Its reading when the thesis was written was $349.7M, so the
-- condition failed on its first check: it could never have held, and two
-- checks later the trade was told to close. SOL's mcap_to_fees_floor (at
-- freeze 16.6, rule lt 100) and NEAR's open_interest_collapse (at freeze
-- 0.97, rule lt 1, an open interest claim on a volume ratio) were born the
-- same way.
--
-- From here a locked hard condition that could never have been a fair test
-- is faulty: it is shown as "Faulty condition" with the reason and its
-- figures, it never counts toward breaking the trade and never raises an
-- exit prompt, and the operator may drop it from the lock (a re-lock without
-- it, the reason kept). The thesis build refuses such a condition from now
-- on (worker/worker/thesis/faults.py). New here:
--
--   trade_thesis_predicates.state            gains 'faulty'
--   trade_thesis_predicates.faulty_reason    why, in words ("Already below
--                                            its floor when locked", "The
--                                            claim says revenue; it measures
--                                            total value locked")
--   trade_thesis_predicates.faulty_at        when it was marked
--   trade_thesis_predicates.fault_checked_at when the core last ran its
--                                            claim and metric check on it
--                                            (figures.Faults); null rows are
--                                            checked by the minute sweep
--   trade_condition_faults                   every condition marked faulty,
--                                            with its state and broken_at
--                                            before, for the rollback; the
--                                            core's own marks are kept here
--                                            too (marked_by 'core')
--   notification_resolves_0046               every notification this
--                                            migration resolved, for the
--                                            rollback
--
-- What this migration marks, on open locks only (a released lock is
-- history): a hard condition whose value_at_freeze already broke its own
-- rule (lt, lte, gt, gte; a rule on the change from a baseline is left to
-- the core). The claim and metric check needs the registry's labels and
-- units, so the core runs it on its first sweep (fault_checked_at null).
-- Then it resolves the open exit prompts that rest only on faulty
-- conditions (PUMP's), the open "a locked condition failed" notifications
-- of faulty conditions (SOL's, NEAR's), and the open alert notifications of
-- the same conditions on the thesis they were locked from.
--
-- No budget, spend or schedule changes. Nothing is deleted.
--
-- Re-runnable: columns and tables are created if missing, a condition
-- already faulty is left alone, trade_condition_faults keeps the first
-- state it saw, and a notification already resolved is not touched again.
--
-- Rollback:
--   update trade_thesis_predicates p set state = f.old_state, broken_at = f.old_broken_at,
--     faulty_reason = null, faulty_at = null
--     from trade_condition_faults f where f.condition_id = p.id;
--   update notifications n set resolved_at = null from notification_resolves_0046 r
--     where r.notification_id = n.id and n.resolved_at = r.resolved_at
--     and not exists (select 1 from notifications o where o.dedupe_key = n.dedupe_key
--       and o.id <> n.id and o.acted_at is null and o.resolved_at is null);
--   drop table if exists notification_resolves_0046, trade_condition_faults;
--   alter table trade_thesis_predicates drop constraint trade_thesis_predicates_state_check,
--     add constraint trade_thesis_predicates_state_check
--     check (state in ('holding', 'tripping', 'broken', 'unevaluable'));
--   alter table trade_thesis_predicates drop column if exists faulty_reason,
--     drop column if exists faulty_at, drop column if exists fault_checked_at;
--   and put back the figures, locks, watch and monitor code of this change.

alter table trade_thesis_predicates add column if not exists faulty_reason text;
alter table trade_thesis_predicates add column if not exists faulty_at timestamptz;
alter table trade_thesis_predicates add column if not exists fault_checked_at timestamptz;

alter table trade_thesis_predicates drop constraint if exists trade_thesis_predicates_state_check;
alter table trade_thesis_predicates add constraint trade_thesis_predicates_state_check
    check (state in ('holding', 'tripping', 'broken', 'unevaluable', 'faulty'));

create table if not exists trade_condition_faults (
    condition_id   bigint primary key references trade_thesis_predicates (id) on delete cascade,
    lock_id        uuid not null,
    predicate_id   text not null,
    old_state      text not null,
    old_broken_at  timestamptz,
    reason         text not null,
    marked_by      text not null,
    marked_at      timestamptz not null default now()
);

create table if not exists notification_resolves_0046 (
    notification_id uuid primary key references notifications (id) on delete cascade,
    dedupe_key      text not null,
    resolved_at     timestamptz not null
);

-- A hard condition on an open lock whose reading when it was written
-- already broke its own rule.
insert into trade_condition_faults (condition_id, lock_id, predicate_id, old_state, old_broken_at, reason, marked_by)
select p.id, p.lock_id, p.predicate_id, p.state, p.broken_at,
       case when p.spec->>'op' in ('lt', 'lte') then 'Already below its floor when locked'
            else 'Already above its ceiling when locked' end,
       'migration 0046'
from trade_thesis_predicates p
join trade_theses l on l.id = p.lock_id
where l.released_at is null
  and p.kind = 'hard'
  and p.state <> 'faulty'
  and jsonb_typeof(p.spec->'value_at_freeze') = 'number'
  and jsonb_typeof(p.spec->'threshold') = 'number'
  and case p.spec->>'op'
        when 'lt'  then (p.spec->>'value_at_freeze')::float8 <  (p.spec->>'threshold')::float8
        when 'lte' then (p.spec->>'value_at_freeze')::float8 <= (p.spec->>'threshold')::float8
        when 'gt'  then (p.spec->>'value_at_freeze')::float8 >  (p.spec->>'threshold')::float8
        when 'gte' then (p.spec->>'value_at_freeze')::float8 >= (p.spec->>'threshold')::float8
        else false
      end
on conflict (condition_id) do nothing;

update trade_thesis_predicates p
set state = 'faulty', faulty_reason = f.reason, faulty_at = now(), broken_at = null
from trade_condition_faults f
where f.condition_id = p.id and f.marked_by = 'migration 0046' and p.state <> 'faulty';

-- The notifications that rest only on faulty conditions, resolved and kept
-- for the rollback.
with gone as (
    select n.id, n.dedupe_key from notifications n
    where n.acted_at is null and n.resolved_at is null and (
        -- an exit prompt whose lock has a faulty condition and no fatal
        -- condition broken any more
        (n.kind = 'exit_prompt' and exists (
            select 1 from trade_thesis_predicates p
            where 'exit_prompt:' || p.lock_id::text = n.dedupe_key and p.state = 'faulty')
         and not exists (
            select 1 from trade_thesis_predicates p
            where 'exit_prompt:' || p.lock_id::text = n.dedupe_key and p.severity = 'fatal' and p.state = 'broken'))
        -- "a locked condition failed" for a faulty one
        or (n.kind = 'thesis_broken' and exists (
            select 1 from trade_thesis_predicates p
            where p.state = 'faulty' and n.dedupe_key = 'thesis_broken:trade:' || p.lock_id::text || ':' || p.predicate_id))
        -- the alert on the thesis the faulty condition was locked from (a
        -- capped "more" row folds several alerts and is left alone)
        or (n.kind = 'thesis_broken' and n.payload ? 'event_id' and coalesce(n.group_key, '') not like 'cap:%' and exists (
            select 1 from thesis_event e
            join trade_thesis_predicates p on p.source_thesis_id = e.thesis_id and p.predicate_id = e.predicate_id and p.state = 'faulty'
            join trade_theses l on l.id = p.lock_id and l.released_at is null
            where e.id = case when jsonb_typeof(n.payload->'event_id') = 'number' then (n.payload->>'event_id')::bigint end))
    )
),
done as (
    update notifications n set resolved_at = now() from gone where gone.id = n.id
    returning n.id, n.dedupe_key, n.resolved_at
)
insert into notification_resolves_0046 (notification_id, dedupe_key, resolved_at)
select id, dedupe_key, resolved_at from done
on conflict (notification_id) do nothing;
