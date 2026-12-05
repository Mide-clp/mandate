-- The trend radar (20 Oct 2026): "if there's a shift towards new trend,
-- can Mandate identify current trend and future trend and build themes
-- around". A pass with no AI after the nightly theme scan reads the
-- Mandate's own stored data (CoinGecko categories and their members, the
-- DefiLlama TVL by category, exchange listings, the scan's cluster pairs,
-- the ETFs against SPY and the earnings clusters) and keeps what it sees:
--
--   trend_radar             one row per day, market and key (a CoinGecko
--                           category id, or etf:XLE for a stock ETF): its
--                           kind (now, a trend already running: strong over
--                           30 days, broad, its share rising; or next, early
--                           and unconfirmed: strength picking up, breadth
--                           widening, small caps leading, volume before
--                           price, TVL before price, listings, cluster
--                           pairs), its two scores, the evidence in figures,
--                           how many of the last 5 days it was seen and
--                           whether that is persistent (3 of 5), and the
--                           theme drafted from it
--   trend_radar_dismissals  a radar entry the operator said no to: it stays
--                           off the radar for 30 days
--
-- themes.source gains 'radar': the top persistent entries become candidate
-- themes (at most 3 a day, under the scan's 5 a day), drafted by the same
-- theme_draft call under themes_daily_ai_cap. Nothing is adopted on its
-- own. One notification kind joins the closed list: trend_emerging (a radar
-- theme was drafted and waits for you), with its notification_prefs row.
--
-- No budget, cap or schedule rows are written. Nothing is deleted.
-- Re-runnable.
--
-- Rollback:
--   drop table if exists trend_radar_dismissals, trend_radar;
--   update themes set source = 'category' where source = 'radar';
--   put themes_source_check back to ('category', 'cluster', 'operator');
--   delete from notifications where kind = 'trend_emerging';
--   delete from notification_prefs where kind = 'trend_emerging';
--   and put notifications_kind_check back to the list in 0050_theme_review.sql.

create table if not exists trend_radar (
    id          bigserial primary key,
    day         date not null,
    market      text not null check (market in ('crypto', 'stocks')),
    key         text not null,
    kind        text not null check (kind in ('now', 'next')),
    name        text not null,
    now_score   double precision not null default 0,
    next_score  double precision not null default 0,
    evidence    jsonb not null default '{}',
    days_seen   int not null default 1 check (days_seen between 1 and 5),
    persistent  boolean not null default false,
    theme_id    uuid references themes (id) on delete set null,
    created_at  timestamptz not null default now(),
    unique (day, market, key)
);
create index if not exists trend_radar_key on trend_radar (market, key, day desc);

create table if not exists trend_radar_dismissals (
    market        text not null check (market in ('crypto', 'stocks')),
    key           text not null,
    dismissed_at  timestamptz not null default now(),
    dismissed_by  text not null default 'you',
    note          text,
    primary key (market, key)
);

alter table themes drop constraint if exists themes_source_check;
alter table themes add constraint themes_source_check check (source in ('category', 'cluster', 'operator', 'radar'));

-- The closed list of kinds; TestKindsMatchSchema keeps it equal to kinds.go.
alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt', 'theme_review', 'theme_condition', 'trend_emerging'));

insert into notification_prefs (kind, in_app, external) values ('trend_emerging', true, false) on conflict (kind) do nothing;
