-- Ask Mandate (6 Nov 2026). The operator types a question about an
-- asset on its page ("research this coin and compare the upside with the
-- downside risk"), may pick a second asset to compare with, and may ask for
-- fresh web research (on by default). One job of kind asset_ask reads what
-- Mandate already stores (the CoinMarketCap profile, the history card,
-- analogues, sentiment over time, the fact pack, prices, the thesis and its
-- conditions when held), runs at most two grounded web searches when fresh
-- research is on, and makes one AI call on the reasoning tier for a
-- structured answer: a short summary, the bull and the bear case each with a
-- price, a probability and a timeframe, what would change the view, the
-- sources, a compare block when a second asset was named, and optional
-- proposals. The ratio line is worked out in code from the figures.
--
-- Proposals never run. Each one waits for the operator's Accept or Deny on
-- the asset page; accepting records the decision and opens the place where
-- the operator acts (the watchlist, the book, the thesis). Nothing is
-- bought, sold or written to a thesis by Mandate.
--
-- New here:
--   asset_asks           one row per question: the question as typed, the
--                        compare asset, fresh or not, the cost estimate and
--                        cap shown before Ask, the validated answer, its
--                        model and cost, and the job
--   asset_ask_proposals  one row per proposed action, pending until the
--                        operator accepts or denies it
--   notifications        kind asset_ask (worth knowing): an answer is ready,
--                        with its notification_prefs row (in the app only)
--   settings             a new row budget_asks of $1.00, the Asks stage's
--                        own daily budget. No existing budget or cap moves,
--                        and Asks ship off (asks_enabled has no row and
--                        reads false).
--
-- Re-runnable. Nothing is deleted.
--
-- Rollback:
--   drop table if exists asset_ask_proposals, asset_asks;
--   delete from notifications where kind = 'asset_ask';
--   delete from notification_prefs where kind = 'asset_ask';
--   put notifications_kind_check back to the list in 0061_notification_kinds.sql;
--   delete from settings where key in ('budget_asks', 'asks_enabled', 'asks_cap_usd', 'asks_cap_fresh_usd');

create table if not exists asset_asks (
    id                  uuid primary key default gen_random_uuid(),
    subject_id          uuid not null references subjects (id) on delete cascade,
    compare_subject_id  uuid references subjects (id) on delete set null,
    question            text not null check (length(btrim(question)) between 1 and 1000),
    fresh               boolean not null default true,
    status              text not null default 'queued' check (status in ('queued', 'running', 'done', 'failed', 'cancelled')),
    est_cost_usd        numeric(10, 4),
    cap_usd             numeric(10, 4) not null check (cap_usd > 0),
    answer              jsonb,
    model               text,
    cost_usd            numeric(10, 6),
    job_id              uuid references jobs (id) on delete set null,
    error               text,
    asked_by            text not null default 'you',
    created_at          timestamptz not null default now(),
    finished_at         timestamptz,
    check (compare_subject_id is null or compare_subject_id <> subject_id)
);
create index if not exists asset_asks_subject on asset_asks (subject_id, created_at desc);
create index if not exists asset_asks_open on asset_asks (subject_id) where status in ('queued', 'running');

create table if not exists asset_ask_proposals (
    id          uuid primary key default gen_random_uuid(),
    ask_id      uuid not null references asset_asks (id) on delete cascade,
    seq         int not null check (seq between 1 and 5),
    action      text not null check (action in ('watch', 'buy', 'close', 'add_condition')),
    subject_id  uuid references subjects (id) on delete set null,
    title       text not null check (length(title) between 1 and 160),
    reason      text not null check (length(reason) between 1 and 600),
    detail      jsonb not null default '{}',
    status      text not null default 'pending' check (status in ('pending', 'accepted', 'denied', 'expired')),
    decided_by  text,
    decided_at  timestamptz,
    created_at  timestamptz not null default now(),
    unique (ask_id, seq)
);
create index if not exists asset_ask_proposals_pending on asset_ask_proposals (ask_id) where status = 'pending';

-- The closed list of kinds; TestKindsMatchSchema keeps it equal to kinds.go.
alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt', 'theme_review', 'theme_condition', 'trend_emerging', 'lead_chain',
    'paper_buy_prompt', 'auto_exit', 'theme_upside', 'asset_ask'));

insert into notification_prefs (kind, in_app, external) values ('asset_ask', true, false) on conflict (kind) do nothing;

-- The Asks stage's own daily AI budget: a new row, so no existing stage
-- budget or the daily cap moves. The operator changes it in Controls.
with added as (
    insert into settings (key, value)
    values ('budget_asks', jsonb_build_object('usd', 1.00, 'by', 'mandate', 'at', now(),
            'note', 'Set by migration 0062: the daily budget for the questions you ask about an asset, used only while Asks are switched on.'))
    on conflict (key) do nothing
    returning key, value
)
insert into settings_audit (area, key, old_value, new_value, actor, reason)
select 'stage_budget', key, null, value, 'mandate', 'Migration 0062: the Asks daily budget, a new row'
from added;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on asset_asks, asset_ask_proposals to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select, update on asset_asks to research_worker;
        grant select, insert on asset_ask_proposals to research_worker;
    end if;
end
$$;
