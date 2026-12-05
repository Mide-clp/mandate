-- The lead agent: every action it wants is proposed, with its reason, for
-- the operator to accept or deny, until the operator trusts it. It has its
-- own page, queues the jobs it wants to run, and chains several actions on
-- one asset (or several of one action) so the flow is approved as a whole.
-- It never closes a position itself; it prompts.
--
-- Once a day, after the portfolio review, the core builds a digest in code
-- (the review, locked theses and exit prompts, the theme review, the radar,
-- notifications, budgets, the book, the research queue) and one AI call on
-- the reasoning tier turns it into at most 3 chains of proposals. Nothing
-- runs until the operator accepts; an accepted chain becomes one workflow
-- run whose steps queue real jobs under the existing budgets and pauses.
--
--   lead_action_types  the closed allowlist of what the lead may propose,
--                      with the trust switch per type. Every type starts
--                      propose only (auto_accept false); never_auto types
--                      can never be switched on (a check, and code).
--   lead_runs          one pass: the digest it saw (for replay and audit),
--                      the plan the model returned, what was refused, cost
--   lead_chains        the unit the operator decides: asset, batch, single
--   lead_proposals     one step: action, asset, plain reason, evidence that
--                      points at stored rows, cost and which budget pays,
--                      what happens if denied, expiry, the draft job
--   lead_events        append only: every proposal, edit, decision, result
--   lead_watch         what it is watching and why
--
-- Also: jobs.queued_by gains 'lead'; one notification kind joins the closed
-- list, lead_chain (one needs_you row per chain), with its
-- notification_prefs row; workflow_runs gains inline_def, the definition a
-- chain compiles to; the lead's own AI gets a daily budget row budget_lead
-- of $0.15 (a new row; no existing budget or cap changes). The lead ships
-- switched off: lead_enabled is a knob whose missing row reads false.
--
-- Re-runnable. Nothing is deleted.
--
-- Rollback:
--   drop table if exists lead_events, lead_watch, lead_proposals, lead_chains, lead_runs, lead_action_types;
--   alter table workflow_runs drop column if exists inline_def;
--   delete from notifications where kind = 'lead_chain';
--   delete from notification_prefs where kind = 'lead_chain';
--   put notifications_kind_check back to the list in 0051_trend_radar.sql;
--   update jobs set queued_by = 'you' where queued_by = 'lead';
--   put jobs_queued_by_check back to ('you', 'mandate');
--   delete from settings where key in ('budget_lead', 'lead_enabled');

create table if not exists lead_action_types (
    action_type  text primary key,
    label        text not null,
    tier         int not null default 0 check (tier in (0, 1, 2)),
    enabled      boolean not null default true,
    auto_accept  boolean not null default false,
    never_auto   boolean not null default false,
    daily_cap    int not null default 3 check (daily_cap between 0 and 20),
    opted_in_by  text,
    opted_in_at  timestamptz,
    note         text,
    updated_at   timestamptz not null default now(),
    constraint lead_action_types_never_auto check (not (never_auto and auto_accept))
);

-- The allowlist. Tier 0 is every type today (propose only); tier 1 marks the
-- low risk types an operator may opt in after a track record; tier 2 is the
-- paper prompts, which only raise the operator's own prompt. A re-run keeps
-- each type's switch and cap, and puts its label, tier and never_auto back.
insert into lead_action_types (action_type, label, tier, never_auto, daily_cap) values
    ('research',           'Research an asset (deep dive)',            1, false, 3),
    ('thesis_rebuild',     'Rebuild a thesis as a proposal',           1, false, 3),
    ('thesis_accept',      'Accept a waiting thesis version',          0, true,  3),
    ('thesis_reject',      'Reject a waiting thesis version',          0, true,  3),
    ('watchlist_add',      'Add to a watchlist',                       1, false, 3),
    ('watchlist_remove',   'Remove from a watchlist',                  0, true,  3),
    ('idea_accept',        'Accept a Portfolio idea onto a watchlist', 0, true,  3),
    ('idea_dismiss',       'Dismiss a stale Portfolio idea',           1, false, 5),
    ('signoff_approve',    'Approve research on an idea',              0, true,  3),
    ('signoff_reject',     'Pass on an idea in Research approvals',    1, false, 5),
    ('theme_adopt',        'Adopt a proposed theme',                   0, true,  2),
    ('theme_dismiss',      'Dismiss a proposed theme',                 0, true,  2),
    ('book_review',        'Queue the book review',                    1, false, 1),
    ('paper_open_prompt',  'Prompt you to open a paper position',      2, true,  2),
    ('paper_close_prompt', 'Prompt you to close a paper position',     2, true,  3)
on conflict (action_type) do update set label = excluded.label, tier = excluded.tier, never_auto = excluded.never_auto,
    auto_accept = lead_action_types.auto_accept and not excluded.never_auto, updated_at = now();

create table if not exists lead_runs (
    id           uuid primary key default gen_random_uuid(),
    day          date not null,
    trigger      text not null check (trigger in ('daily', 'change', 'manual', 'replay')),
    status       text not null default 'planning'
                 check (status in ('planning', 'done', 'failed', 'halted', 'skipped')),
    digest_hash  text not null,
    digest       jsonb not null,
    plan         jsonb,
    refused      jsonb not null default '[]',
    chains       int not null default 0,
    model        text,
    cost_usd     numeric(10, 4),
    job_id       uuid references jobs (id) on delete set null,
    started_at   timestamptz not null default now(),
    finished_at  timestamptz,
    error        text
);
create index if not exists lead_runs_day on lead_runs (day desc, started_at desc);
create index if not exists lead_runs_open on lead_runs (status) where status = 'planning';

create table if not exists lead_chains (
    id               uuid primary key default gen_random_uuid(),
    run_id           uuid not null references lead_runs (id) on delete cascade,
    kind             text not null check (kind in ('asset', 'batch', 'single')),
    subject_id       uuid references subjects (id) on delete set null,
    title            text not null check (length(title) between 1 and 160),
    reason           text not null check (length(reason) between 1 and 600),
    status           text not null default 'pending' check (status in
                     ('pending', 'accepted', 'partly_accepted', 'denied', 'expired',
                      'running', 'waiting_review', 'done', 'failed', 'cancelled')),
    est_cost_usd     numeric(10, 4),
    expires_at       timestamptz not null,
    workflow_run_id  uuid references workflow_runs (id) on delete set null,
    notification_id  uuid,
    auto_accepted    boolean not null default false,
    decided_by       text,
    decided_at       timestamptz,
    decision_note    text,
    created_at       timestamptz not null default now()
);
create index if not exists lead_chains_status on lead_chains (status, created_at desc);
create index if not exists lead_chains_day on lead_chains (created_at desc);

create table if not exists lead_proposals (
    id              uuid primary key default gen_random_uuid(),
    chain_id        uuid not null references lead_chains (id) on delete cascade,
    seq             int not null check (seq between 1 and 20),
    depends_on      int[] not null default '{}',
    action_type     text not null references lead_action_types (action_type),
    subject_id      uuid references subjects (id) on delete set null,
    theme_id        uuid references themes (id) on delete set null,
    params          jsonb not null default '{}',
    original_params jsonb,
    reason          text not null check (length(reason) between 1 and 600),
    if_denied       text not null check (length(if_denied) between 1 and 400),
    evidence        jsonb not null check (jsonb_typeof(evidence) = 'array' and jsonb_array_length(evidence) >= 1),
    est_cost_usd    numeric(10, 4),
    budget_stage    text,
    draft_job       jsonb,
    review_gate     boolean not null default false,
    expires_at      timestamptz not null,
    status          text not null default 'pending' check (status in
                    ('pending', 'accepted', 'denied', 'skipped', 'expired', 'queued',
                     'running', 'waiting_review', 'done', 'failed', 'undone')),
    auto_accepted   boolean not null default false,
    job_id          uuid references jobs (id) on delete set null,
    result          jsonb,
    result_line     text,
    undo_ref        text,
    outcome         jsonb not null default '{}',
    decided_by      text,
    decided_at      timestamptz,
    created_at      timestamptz not null default now(),
    unique (chain_id, seq)
);
create index if not exists lead_proposals_type on lead_proposals (action_type, created_at desc);
create index if not exists lead_proposals_subject on lead_proposals (subject_id, created_at desc);

create table if not exists lead_events (
    id           bigserial primary key,
    run_id       uuid references lead_runs (id) on delete cascade,
    chain_id     uuid references lead_chains (id) on delete cascade,
    proposal_id  uuid references lead_proposals (id) on delete cascade,
    kind         text not null check (kind in (
                 'run', 'proposed', 'refused', 'edited', 'reordered', 'gated', 'accepted', 'denied', 'auto_accepted',
                 'expired', 'queued', 'started', 'result', 'reviewed', 'skipped', 'undone', 'cap_hit', 'halted',
                 'evidence_moved', 'opt_in', 'opt_out', 'enabled', 'disabled', 'scored')),
    actor        text not null check (actor in ('lead', 'operator', 'system')),
    reason       text,
    detail       jsonb not null default '{}',
    created_at   timestamptz not null default now()
);
create index if not exists lead_events_chain on lead_events (chain_id, id);
create index if not exists lead_events_recent on lead_events (created_at desc);

create table if not exists lead_watch (
    id               bigserial primary key,
    subject_id       uuid references subjects (id) on delete cascade,
    theme_id         uuid references themes (id) on delete cascade,
    run_id           uuid references lead_runs (id) on delete set null,
    why              text not null check (length(why) between 1 and 300),
    trigger          jsonb not null default '{}',
    since            timestamptz not null default now(),
    last_checked_at  timestamptz,
    cleared_at       timestamptz,
    check (subject_id is not null or theme_id is not null)
);
create unique index if not exists lead_watch_open on lead_watch (coalesce(subject_id::text, ''), coalesce(theme_id::text, ''))
    where cleared_at is null;

-- The definition an accepted chain compiles to; the driver reads it instead
-- of the embedded registry.
alter table workflow_runs add column if not exists inline_def jsonb;

-- Jobs a lead step queued after you accepted it.
alter table jobs drop constraint if exists jobs_queued_by_check;
alter table jobs add constraint jobs_queued_by_check check (queued_by is null or queued_by in ('you', 'mandate', 'lead'));

-- The closed list of kinds; TestKindsMatchSchema keeps it equal to kinds.go.
alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt', 'theme_review', 'theme_condition', 'trend_emerging', 'lead_chain'));

insert into notification_prefs (kind, in_app, external) values ('lead_chain', true, false) on conflict (kind) do nothing;

-- The lead's own daily AI budget: a new row, so no existing stage budget or
-- the daily cap moves. The operator changes it in Controls.
with added as (
    insert into settings (key, value)
    values ('budget_lead', jsonb_build_object('usd', 0.15, 'by', 'mandate', 'at', now(),
            'note', 'Set by migration 0060: the lead agent''s own daily AI budget, used only while you have it switched on.'))
    on conflict (key) do nothing
    returning key, value
)
insert into settings_audit (area, key, old_value, new_value, actor, reason)
select 'stage_budget', key, null, value, 'mandate', 'Migration 0060: the lead agent''s daily budget, a new row'
from added;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on lead_action_types, lead_runs, lead_chains, lead_proposals, lead_events, lead_watch to research_core;
        grant usage, select on sequence lead_events_id_seq, lead_watch_id_seq to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select, update on lead_runs to research_worker;
        grant select on lead_action_types to research_worker;
    end if;
end
$$;
