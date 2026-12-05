-- The daily theme review: every theme refreshed when anything needs
-- updating, and a shift towards a new trend identified so themes can be
-- built around it.
--
-- New here:
--
--   theme_news_reads    one row per theme and UTC day the news count was
--                       read from GDELT: one theme a night in rotation,
--                       retried later the same day when it failed (the scan
--                       read every theme at once and GDELT answered with
--                       429s and TLS timeouts every night, so
--                       theme_news_daily stayed empty)
--   theme_scan_runs     the last scans' results per market (calls, what was
--                       found, the notes: an allowance reached, a source that
--                       failed), shown on the Themes page; before this they
--                       were only in the core's log
--   theme_reviews       one row per day the review ran (code only, no AI):
--                       when, what triggered it, how many themes, the line
--   theme_review_items  one row per theme per review: its stage word
--                       (emerging, building, leading, fading, ended; the
--                       themes.status column is untouched), what changed in
--                       code, the facts behind it, the cheap note when one
--                       was asked for (job kind theme_note, at most
--                       themes_review_ai_cap a day, paid from budget_themes)
--                       and the thesis rebuild when one was queued (at most
--                       one a day, landing as a proposed version)
--
-- Two notification kinds join the closed list (core/internal/notify/kinds.go,
-- TestKindsMatchSchema): theme_review (the daily digest) and theme_condition
-- (one theme condition broke while the theme's status did not change), each
-- with its notification_prefs row (in the app, not sent anywhere else).
--
-- No budget, cap or schedule rows are written: the defaults live in Go
-- (knobs.go): themes_review_enabled on, schedule_theme_review 21:45 UTC,
-- themes_review_ai_cap 2. budget_themes stays where the operator set it.
-- Nothing is deleted. Re-runnable.
--
-- Rollback:
--   drop table if exists theme_review_items, theme_reviews, theme_news_reads, theme_scan_runs;
--   delete from notifications where kind in ('theme_review', 'theme_condition');
--   delete from notification_prefs where kind in ('theme_review', 'theme_condition');
--   and put notifications_kind_check back to the list in 0043_trade_thesis.sql.

create table if not exists theme_news_reads (
    theme_id  uuid not null references themes (id) on delete cascade,
    day       date not null,
    attempts  int not null default 0,
    last_at   timestamptz not null default now(),
    ok        boolean not null default false,
    articles  int,
    error     text,
    primary key (theme_id, day)
);
create index if not exists theme_news_reads_day on theme_news_reads (day desc);

create table if not exists theme_scan_runs (
    day          date not null,
    market       text not null check (market in ('crypto', 'stocks')),
    finished_at  timestamptz not null default now(),
    ok           boolean not null default true,
    notes        text[] not null default '{}',
    summary      jsonb not null default '{}',
    primary key (day, market)
);

create table if not exists theme_reviews (
    id           uuid primary key default gen_random_uuid(),
    day          date not null unique,
    trigger      text not null default 'schedule' check (trigger in ('schedule', 'you')),
    status       text not null default 'running' check (status in ('running', 'done', 'failed')),
    started_at   timestamptz not null default now(),
    finished_at  timestamptz,
    themes       int not null default 0,
    changed      int not null default 0,
    notes        int not null default 0,
    rebuilds     int not null default 0,
    line         text,
    summary      jsonb not null default '{}',
    error        text
);

create table if not exists theme_review_items (
    id              uuid primary key default gen_random_uuid(),
    review_id       uuid not null references theme_reviews (id) on delete cascade,
    theme_id        uuid not null references themes (id) on delete cascade,
    stage           text not null check (stage in ('emerging', 'building', 'leading', 'fading', 'ended')),
    prev_stage      text,
    changes         jsonb not null default '[]',
    facts           jsonb not null default '{}',
    line            text not null default '',
    note            text,
    note_model      text,
    note_at         timestamptz,
    note_job_id     uuid,
    rebuild         text,
    rebuild_job_id  uuid,
    created_at      timestamptz not null default now(),
    unique (review_id, theme_id)
);
create index if not exists theme_review_items_theme on theme_review_items (theme_id, created_at desc);

-- The closed list of kinds; TestKindsMatchSchema keeps it equal to kinds.go.
alter table notifications drop constraint if exists notifications_kind_check;
alter table notifications add constraint notifications_kind_check check (kind in (
    'price_move', 'thesis_broken', 'thesis_result', 'position_exited', 'score_change', 'contradiction', 'source_removed',
    'theme_status', 'theme_new', 'budget_threshold', 'provider_paused', 'portfolio_review', 'alert',
    'job_failed', 'job_interrupted', 'bundle_ready', 'report_created', 'ai_switched', 'kill_switch', 'stage_paused',
    'signoff_waiting', 'thesis_stale', 'budget_stop', 'jobs_held', 'feed_failing', 'exit_target', 'review_escalation',
    'loop_missed', 'ledger_drift', 'exit_prompt', 'theme_review', 'theme_condition'));

insert into notification_prefs (kind, in_app, external) values ('theme_review', true, false), ('theme_condition', true, false)
on conflict (kind) do nothing;
