-- One locked thesis per trade, broken means exit: a trade keeps one
-- consistent thesis, and when it is invalidated the operator is prompted to
-- close (Mandate never closes on its own).
--
-- Without a lock a research thesis and a book thesis can be active at once,
-- an alert raised on the one that is not the trade's, and the book thesis
-- rewritten with its conditions replaced each time. A paper position, when it opens, locks the asset's current
-- thesis (the book's, else the research one) with its conditions frozen.
-- While the position is open nothing automatic replaces them: a deep dive, a
-- rebuild or a stale rule may only propose a new version, a proposal that
-- only adds or tightens conditions is offered as stricter conditions (accept
-- re-locks with the union), and anything else is shown for information; the
-- operator can still re-lock on purpose, with a reason. When a fatal locked
-- condition fails on two checks in a row the trade is broken and the
-- operator is prompted to close it (notification kind exit_prompt). Nothing
-- closes on its own. When the position closes the lock is released and
-- kept as history. New here:
--
--   trade_theses             one row per lock: the position (portfolio and
--                            subject), the thesis id and version it froze,
--                            its scope, stance and headline, locked_at, why
--                            it was locked (opened, backfill, tightened,
--                            relocked, by_you), and its release; at most one
--                            open lock per position. exit_dismissed_at and
--                            exit_dismiss_reason record an exit prompt the
--                            operator dismissed, with the reason
--   trade_thesis_predicates  the frozen conditions of a lock, each with its
--                            own live state (holding, tripping, broken,
--                            unevaluable) written by the nightly monitor,
--                            independent of the thesis rows it was copied
--                            from
--   notifications kind       exit_prompt joins the closed list (kinds.go),
--                            with its notification_prefs row
--   trade_thesis_backfill()  locks every open position that has none: the
--                            newest active thesis of any scope for that
--                            asset, conditions copied with their current
--                            state. Run once below; safe to run again
--
-- Pending review escalations for a broken, tripping or out of date thesis
-- are dropped: a held asset's thesis is no longer rebuilt for those.
--
-- No budget, spend or schedule changes.
--
-- Re-runnable. Rollback: drop function trade_thesis_backfill(); drop table
-- trade_thesis_predicates, trade_theses; delete from notification_prefs where
-- kind = 'exit_prompt'; delete from notifications where kind = 'exit_prompt';
-- and put notifications_kind_check back as 0042 wrote it.

create table if not exists trade_theses (
    id                   uuid primary key default gen_random_uuid(),
    portfolio_id         uuid not null references portfolios (id) on delete cascade,
    subject_id           uuid not null references subjects (id) on delete cascade,
    thesis_id            uuid not null references thesis (id) on delete cascade,
    thesis_version       int not null,
    thesis_scope         text not null check (thesis_scope in ('book', 'research')),
    stance               text not null default '',
    headline             text not null default '',
    locked_at            timestamptz not null default now(),
    lock_reason          text not null default 'opened'
                         check (lock_reason in ('opened', 'backfill', 'tightened', 'relocked', 'by_you')),
    relock_reason        text,
    released_at          timestamptz,
    release_reason       text,
    replaced_by          uuid references trade_theses (id) on delete set null,
    exit_dismissed_at    timestamptz,
    exit_dismiss_reason  text,
    created_at           timestamptz not null default now()
);
create unique index if not exists trade_theses_one_open on trade_theses (portfolio_id, subject_id) where released_at is null;
create index if not exists trade_theses_subject on trade_theses (subject_id, locked_at desc);
create index if not exists trade_theses_thesis on trade_theses (thesis_id);

create table if not exists trade_thesis_predicates (
    id                bigserial primary key,
    lock_id           uuid not null references trade_theses (id) on delete cascade,
    predicate_id      text not null,
    source_thesis_id  uuid references thesis (id) on delete set null,
    kind              text not null check (kind in ('hard', 'soft')),
    claim             text not null,
    spec              jsonb not null,
    severity          text not null check (severity in ('fatal', 'structural', 'watch')),
    state             text not null default 'holding' check (state in ('holding', 'tripping', 'broken', 'unevaluable')),
    trip_count        int not null default 0,
    trip_at           jsonb not null default '[]',
    first_trip_at     timestamptz,
    last_checked_at   timestamptz,
    last_value        text,
    last_reason       text,
    broken_at         timestamptz,
    unique (lock_id, predicate_id)
);
create index if not exists trade_thesis_predicates_broken on trade_thesis_predicates (lock_id) where state = 'broken';

-- The closed list of kinds; TestKindsMatchSchema keeps it equal to kinds.go.
alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt'));

insert into notification_prefs (kind, in_app, external) values ('exit_prompt', true, false) on conflict (kind) do nothing;

-- The backfill: every open position without an open lock locks the newest
-- active thesis of any scope for its asset (ONDS: the book's v3 hold, not
-- the research avoid). A position with no active thesis gets no lock; the
-- console says "No thesis locked". Returns how many it locked.
create or replace function trade_thesis_backfill() returns int language plpgsql as $$
declare
    pos record;
    th record;
    lid uuid;
    n int := 0;
begin
    for pos in
        select p.portfolio_id, p.subject_id from portfolio_positions p
        where p.status = 'open' and p.qty > 0
          and not exists (select 1 from trade_theses l where l.portfolio_id = p.portfolio_id and l.subject_id = p.subject_id and l.released_at is null)
        order by p.portfolio_id, p.subject_id
    loop
        select t.id, t.version, t.portfolio_id, t.stance, t.headline into th from thesis t
        where t.subject_id = pos.subject_id and t.status = 'active'
        order by t.created_at desc, t.version desc limit 1;
        if not found then
            continue;
        end if;
        insert into trade_theses (portfolio_id, subject_id, thesis_id, thesis_version, thesis_scope, stance, headline, lock_reason)
        values (pos.portfolio_id, pos.subject_id, th.id, th.version, case when th.portfolio_id is null then 'research' else 'book' end,
                coalesce(th.stance, ''), coalesce(th.headline, ''), 'backfill')
        returning id into lid;
        insert into trade_thesis_predicates (lock_id, predicate_id, source_thesis_id, kind, claim, spec, severity, state, trip_count,
                                             first_trip_at, last_checked_at, last_value, broken_at)
        select lid, q.predicate_id, q.thesis_id, q.kind, q.claim, q.spec, q.severity,
               case q.state when 'breached' then 'broken' else q.state end,
               q.trip_count, q.first_trip_at, q.last_checked_at, q.last_value,
               case when q.state = 'breached' then coalesce(q.last_checked_at, now()) end
        from thesis_predicate q where q.thesis_id = th.id
        on conflict (lock_id, predicate_id) do nothing;
        insert into thesis_event (thesis_id, kind, detail)
        values (th.id, 'locked', jsonb_build_object('lock_id', lid, 'portfolio_id', pos.portfolio_id, 'reason', 'backfill',
                'note', 'locked as the trade thesis of a position already open'));
        n := n + 1;
    end loop;
    return n;
end
$$;

select trade_thesis_backfill();

-- A held asset's thesis is not rebuilt for a broken, tripping or out of date
-- thesis any more: the trade keeps its locked conditions.
update portfolio_escalations set status = 'dropped', closed_at = now(), closed_why = 'a held asset keeps its locked trade thesis'
where status = 'pending' and reason in ('thesis_broken', 'thesis_tripping', 'thesis_out_of_date');

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on trade_theses, trade_thesis_predicates to research_core;
        grant usage, select on sequence trade_thesis_predicates_id_seq to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on trade_theses to research_worker;
        grant select, update on trade_thesis_predicates to research_worker;
    end if;
end
$$;
