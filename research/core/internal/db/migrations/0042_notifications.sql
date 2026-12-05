-- In-app notifications.
--
-- One table the console reads for its bell, its Notifications page and the
-- Watchlist's Price alerts, written by the core only (core/internal/notify):
-- every alert (rules and system alerts), and the events and conditions that
-- would otherwise stay silent (a failed job, a finished deep dive, a feed failing, a
-- thesis gone out of date). New here:
--
--   notifications        one row per thing worth telling: its kind (a closed
--                        list, core/internal/notify/kinds.go, checked
--                        below), its severity (needs_you, worth_knowing or
--                        fyi), its words and deep link, what it is about,
--                        and its life: read, done (acted), resolved (the
--                        condition cleared), expired. dedupe_key is unique
--                        while the row is open (not done, not resolved), so
--                        a repeat updates the open row; group_key folds a
--                        burst (68 failed jobs in one hour) into one row
--                        with a count
--   notification_prefs   one row per kind: in_app (the bell and the page
--                        show it) and external (a later channel may send
--                        it; nothing reads it until a channel is connected).
--                        Seeded from the alert_events setting, so a kind
--                        that may leave the console today keeps that
--
-- Backfill: every unacknowledged alert becomes an unread notification
-- (fatal and act are needs_you, structural and watch are worth_knowing),
-- one row per alert dedupe key with the alert count. It skips an alert
-- already copied, so it is safe to run again.
--
-- The alerts_channel default moves to the console only (in Go, knobs.go);
-- no settings row is written here, so a channel the operator chose stays.
--
-- Re-runnable. Rollback: drop table notification_prefs, notifications; and
-- put the alerts_channel default back to telegram_then_pushover in knobs.go.

create table if not exists notifications (
    id               uuid primary key default gen_random_uuid(),
    seq              bigserial unique,
    kind             text not null,
    severity         text not null check (severity in ('needs_you', 'worth_knowing', 'fyi')),
    title            text not null,
    body             text not null default '',
    href             text,
    subject_id       uuid references subjects (id) on delete set null,
    entity           text,
    entity_id        text,
    dedupe_key       text not null,
    group_key        text,
    count            int not null default 1,
    first_at         timestamptz not null default now(),
    last_at          timestamptz not null default now(),
    source_alert_id  uuid references alerts (id) on delete set null,
    payload          jsonb not null default '{}',
    read_at          timestamptz,
    acted_at         timestamptz,
    resolved_at      timestamptz,
    expires_at       timestamptz,
    created_at       timestamptz not null default now()
);

-- The closed list of kinds; TestKindsMatchSchema keeps it equal to kinds.go.
alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift'));

create unique index if not exists notifications_open_dedupe on notifications (dedupe_key) where acted_at is null and resolved_at is null;
create index if not exists notifications_group on notifications (group_key, first_at desc) where group_key is not null and acted_at is null and resolved_at is null;
create index if not exists notifications_last on notifications (last_at desc, seq desc);
create index if not exists notifications_unread on notifications (severity, last_at desc) where read_at is null and acted_at is null and resolved_at is null;
create index if not exists notifications_kind_created on notifications (kind, created_at desc);
create index if not exists notifications_subject on notifications (subject_id, last_at desc) where subject_id is not null;
create index if not exists notifications_alert on notifications (source_alert_id) where source_alert_id is not null;

create table if not exists notification_prefs (
    kind        text primary key,
    in_app      boolean not null default true,
    external    boolean not null default false,
    updated_at  timestamptz not null default now()
);

-- Seed: external follows the alert_events setting (its default when unset)
-- for the kinds it governs, stays on for the alert kinds it never covered
-- (they could always leave the console), and is off for the kinds that are
-- new here. in_app is on for every kind.
with ev as (
    select coalesce((select value from settings where key = 'alert_events' and jsonb_typeof(value) = 'array'),
                    '["provider_paused", "budget_threshold", "thesis_broken", "price_move", "theme_status"]'::jsonb) as v
)
insert into notification_prefs (kind, in_app, external)
select k.kind, true, case when k.event is not null then (select ev.v ? k.event from ev) else k.always end
from (values
    ('price_move', 'price_move', false), ('thesis_broken', 'thesis_broken', false), ('thesis_result', null, true),
    ('position_exited', null, true), ('score_change', null, true), ('contradiction', null, true), ('source_removed', null, true),
    ('theme_status', 'theme_status', false), ('theme_new', 'theme_new', false), ('budget_threshold', 'budget_threshold', false),
    ('provider_paused', 'provider_paused', false), ('portfolio_review', 'portfolio_review', false), ('alert', null, true),
    ('job_failed', null, false), ('job_interrupted', null, false), ('bundle_ready', null, false), ('report_created', null, false),
    ('ai_switched', null, false), ('kill_switch', null, false), ('stage_paused', null, false), ('signoff_waiting', null, false),
    ('thesis_stale', null, false), ('budget_stop', null, false), ('jobs_held', null, false), ('feed_failing', null, false),
    ('exit_target', null, false), ('review_escalation', null, false), ('loop_missed', null, false), ('ledger_drift', null, false)
) as k (kind, event, always)
on conflict (kind) do nothing;

-- Backfill the open alerts: one row per dedupe key, newest words, the count
-- of alerts behind it. An alert older than 3 days lands already read, so the
-- bell starts with what is recent; it stays on the Notifications page. Skips a key that is already open or an alert already
-- copied.
with open_alerts as (
    select a.*, r.type as rule_type,
           count(*) over (partition by a.dedupe_key) as n,
           min(a.created_at) over (partition by a.dedupe_key) as first_seen,
           row_number() over (partition by a.dedupe_key order by a.created_at desc, a.id) as rn
    from alerts a left join alert_rules r on r.id = a.rule_id
    where a.acknowledged_at is null
), mapped as (
    select o.*,
           case
               when o.rule_type in ('price_vs_entry', 'liquidity_change') then 'price_move'
               when o.rule_type = 'predicate_breach' then 'thesis_broken'
               when o.rule_type = 'rerearch_result' then 'thesis_result'
               when o.rule_type = 'exit_logged' then 'position_exited'
               when o.rule_type = 'score_change' then 'score_change'
               when o.rule_type = 'new_contradiction' then 'contradiction'
               when o.rule_type = 'source_removed' then 'source_removed'
               when o.rule_type in ('theme_status', 'theme_new') then o.rule_type
               when o.rule_id is null and o.payload ->> 'event' in ('budget_threshold', 'provider_paused', 'portfolio_review') then o.payload ->> 'event'
               else 'alert'
           end as kind
    from open_alerts o where o.rn = 1
)
insert into notifications (kind, severity, title, body, href, subject_id, entity, entity_id, dedupe_key, count, first_at, last_at,
                           source_alert_id, payload, created_at, read_at)
select m.kind,
       case when m.severity in ('fatal', 'act') then 'needs_you' else 'worth_knowing' end,
       m.title, m.body,
       case
           when m.kind = 'budget_threshold' then '/money'
           when m.kind = 'provider_paused' then '/live'
           when m.kind = 'portfolio_review' then '/portfolio/review'
           when m.subject_id is not null then '/subjects/' || m.subject_id::text
           else '/notifications'
       end,
       m.subject_id,
       case when m.subject_id is not null then 'subject' end,
       m.subject_id::text,
       'alert:' || m.dedupe_key, m.n, m.first_seen, m.created_at, m.id,
       m.payload || jsonb_build_object('alert_severity', m.severity, 'backfilled', true),
       m.created_at,
       case when m.created_at < now() - interval '3 days' then now() end
from mapped m
where not exists (select 1 from notifications x where x.source_alert_id = m.id)
on conflict (dedupe_key) where acted_at is null and resolved_at is null do nothing;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on notifications, notification_prefs to research_core;
        grant usage, select on sequence notifications_seq_seq to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on notifications, notification_prefs to research_worker;
    end if;
end
$$;
