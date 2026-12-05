-- Every notification kind. 0057 to 0059 and 0060 each rewrote
-- notifications_kind_check and migrations run in name order, so 0060's list (which adds lead_chain)
-- would drop the three kinds 0057 and 0059 added: paper_buy_prompt and
-- auto_exit (the promoter's prompt and the paper trader's automatic exits)
-- and theme_upside (an adopted theme's best upside pick changed). This
-- carries the full list; core/internal/notify/kinds.go and
-- TestKindsMatchSchema keep the two equal. The notification_prefs rows were
-- written by 0057, 0059 and 0060 and are untouched.
--
-- Re-runnable. Rollback: put notifications_kind_check back to the list in
-- 0060_lead_agent.sql after deleting the rows of the three kinds.

alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt', 'theme_review', 'theme_condition', 'trend_emerging', 'lead_chain',
    'paper_buy_prompt', 'auto_exit', 'theme_upside'));

insert into notification_prefs (kind, in_app, external)
values ('paper_buy_prompt', true, false), ('auto_exit', true, false), ('theme_upside', true, false)
on conflict (kind) do nothing;
