-- The analysis plumbing. New here:
--
--   retro_outcomes   four columns. direction_prob is the probability the
--                    report's own scenarios put on its call, brier_direction
--                    that probability against the verdict; brier stays the
--                    confidence Brier (a thesis confidence scored as if it
--                    were the call's probability, kept for continuity).
--                    neutral_band_pct is the band a neutral call was judged
--                    inside, tied to the asset's volatility over the horizon
--                    (volatility_pct), no longer the flat 15% that made a
--                    neutral call right by construction.
--   authorizations   the promoter never buys on its own (no automatic
--                    paper buys from AI scores). A
--                    decision the policy would have promoted is written as
--                    decision 'prompt' with prompt_status open, and raises a
--                    needs_you notification with Accept; Accept is the
--                    operator's own manual authorization (the same policy,
--                    the same caps), Dismiss closes it. prompt_authorization_id
--                    is the manual authorization an Accept wrote.
--   notifications    two kinds join the closed list (core/internal/notify/
--                    kinds.go, TestKindsMatchSchema): paper_buy_prompt (the
--                    prompt above) and auto_exit (the paper trader's stop,
--                    trailing stop and take profit exits stay automatic, and
--                    each raises one row), each with its notification_prefs
--                    row (in the app, not sent anywhere else).
--
-- No budget, cap, policy or schedule rows are written; no live order is
-- touched. Re-runnable.
--
-- Rollback:
--   alter table retro_outcomes drop column if exists direction_prob, drop column if exists brier_direction,
--     drop column if exists neutral_band_pct, drop column if exists volatility_pct;
--   update authorizations set decision = 'no' where decision = 'prompt';
--   alter table authorizations drop column if exists prompt_status, drop column if exists prompt_decided_at,
--     drop column if exists prompt_decided_by, drop column if exists prompt_authorization_id;
--   put authorizations_decision_check back to ('promote', 'no', 'veto');
--   delete from notifications where kind in ('paper_buy_prompt', 'auto_exit');
--   delete from notification_prefs where kind in ('paper_buy_prompt', 'auto_exit');
--   and put notifications_kind_check back to the list in 0051_trend_radar.sql.

alter table retro_outcomes add column if not exists direction_prob double precision;
alter table retro_outcomes add column if not exists brier_direction double precision;
alter table retro_outcomes add column if not exists neutral_band_pct double precision;
alter table retro_outcomes add column if not exists volatility_pct double precision;

alter table authorizations drop constraint if exists authorizations_decision_check;
alter table authorizations add constraint authorizations_decision_check check (decision in ('promote', 'no', 'veto', 'prompt'));
alter table authorizations add column if not exists prompt_status text;
alter table authorizations drop constraint if exists authorizations_prompt_status_check;
alter table authorizations add constraint authorizations_prompt_status_check
    check (prompt_status is null or prompt_status in ('open', 'accepted', 'dismissed', 'expired'));
alter table authorizations add column if not exists prompt_decided_at timestamptz;
alter table authorizations add column if not exists prompt_decided_by text;
alter table authorizations add column if not exists prompt_authorization_id uuid references authorizations (id);
create index if not exists authorizations_prompts_open on authorizations (created_at) where prompt_status = 'open';

alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt', 'theme_review', 'theme_condition', 'trend_emerging',
    'paper_buy_prompt', 'auto_exit'));

insert into notification_prefs (kind, in_app, external) values ('paper_buy_prompt', true, false), ('auto_exit', true, false)
on conflict (kind) do nothing;
