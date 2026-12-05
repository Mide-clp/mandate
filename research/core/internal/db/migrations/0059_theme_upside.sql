-- The theme upside pick: the asset in a theme with the best expected upside,
-- as a recommendation. For each adopted theme, once a day
-- after the theme review, a job of kind theme_upside ranks the theme's
-- members by expected forward upside in code (catch-up room, the trend of
-- relative strength, participation in breadth, the analogues base rate,
-- the valuation gap from reports, liquidity floors and the safety screen),
-- recommends the best one or two, and makes one cheap AI call (the classify
-- tier, paid from the Themes budget) for the reasoning: the bull case with
-- a catalyst and a horizon, the risks, and what would invalidate it.
-- Nothing is bought: the theme page offers Add to paper book (you choose
-- the quantity and the price), Research this and Add to watchlist.
--
-- New here:
--   theme_upside_picks  one row per adopted theme and UTC day: every
--                       member's figures and score (ranked), the picks, the
--                       reasoning when the call was made, its model and cost
--   notifications       kind theme_upside (worth knowing): the top pick of
--                       an adopted theme changed, with its notification_prefs
--                       row (in the app, not sent anywhere else)
--
-- No budget, cap or schedule rows are written: budget_themes stays where the
-- operator set it, the one call per adopted theme per day is enforced in
-- code.
-- Re-runnable.
--
-- Rollback:
--   drop table if exists theme_upside_picks;
--   delete from notifications where kind = 'theme_upside';
--   delete from notification_prefs where kind = 'theme_upside';
--   and put notifications_kind_check back to the list in 0057_analysis_plumbing.sql.

create table if not exists theme_upside_picks (
    id           uuid primary key default gen_random_uuid(),
    theme_id     uuid not null references themes (id) on delete cascade,
    day          date not null,
    status       text not null default 'ranked' check (status in ('ranked', 'reasoned', 'failed')),
    ranked       jsonb not null default '[]',
    picks        jsonb not null default '[]',
    reasoning    jsonb,
    previous_top text,
    model        text,
    cost_usd     numeric(10, 6),
    job_id       uuid references jobs (id),
    error        text,
    created_at   timestamptz not null default now(),
    reasoned_at  timestamptz,
    unique (theme_id, day)
);
create index if not exists theme_upside_picks_theme on theme_upside_picks (theme_id, day desc);

alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt', 'theme_review', 'theme_condition', 'trend_emerging',
    'paper_buy_prompt', 'auto_exit', 'theme_upside'));

insert into notification_prefs (kind, in_app, external) values ('theme_upside', true, false) on conflict (kind) do nothing;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on theme_upside_picks to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select, insert, update on theme_upside_picks to research_worker;
    end if;
end
$$;
