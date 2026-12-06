-- Kinds of other apps' rows (Memecoin app). Platform 0002 gave
-- cost_ledger and notifications an app column (platform/migrations
-- 0002_app_column.sql) and widened events_verb_check for rows whose app is
-- not research. The two kind checks were left as they were, so a desk row
-- written through platform.record_cost or platform.notify with its own kind
-- (meme_supervisor, a desk alert) was refused. This widens them the same way:
-- research rows keep exactly the research lists below (0037 for the ledger,
-- 0062 for notifications); another app's rows need only a well formed kind.
--
-- On a fresh database the research folder runs before the platform's, so the
-- app column does not exist yet here: it is added with platform 0002's exact
-- definition when missing (0002's own "add column if not exists" then does
-- nothing). On a database where 0002 ran, the column is already there.
--
-- A later research migration that changes either list must keep the
-- "app <> 'research' or" clause (TestAppKindsWidened in platform/go/db fails
-- otherwise).
--
-- Re-runnable. Rollback (after deleting or re-kinding every row whose app is
-- not research and whose kind is outside the research list):
--   alter table cost_ledger drop constraint cost_ledger_kind_check;
--   then add it back with 0037's list;
--   alter table notifications drop constraint notifications_kind_check;
--   then add it back with 0062's list.
-- The app columns stay (platform 0002's rollback removes them).

alter table cost_ledger add column if not exists app text not null default 'research' check (app in ('research', 'meme'));
alter table notifications add column if not exists app text not null default 'research' check (app in ('research', 'meme'));

alter table cost_ledger drop constraint if exists cost_ledger_kind_check;
alter table cost_ledger add constraint cost_ledger_kind_check
    check (app <> 'research' and kind ~ '^[a-z][a-z0-9_]*$'
        or kind in ('gate', 'scout', 'project', 'social', 'narrative', 'onchain', 'contrarian', 'synthesis', 'other',
                    'business', 'fundamentals', 'ownership', 'news', 'theme'));

alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (app <> 'research' and kind ~ '^[a-z][a-z0-9_]*$' or kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt', 'theme_review', 'theme_condition', 'trend_emerging', 'lead_chain',
    'paper_buy_prompt', 'auto_exit', 'theme_upside', 'asset_ask'));
