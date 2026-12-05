-- The daily portfolio review and research from the book: each position is
-- researched with a case and a thesis, and similar mid to high cap assets
-- are recommended from research and the watchlists, every day.
--
-- The review is a core pass (core/internal/portfolio/review.go) after the
-- nightly fact packs and the thesis monitor, off until the operator turns it
-- on (the setting portfolio_review_enabled, on the Portfolio jobs stage).
-- Each open position gets a cheap one-call note (job kind position_note) and
-- is escalated to a deep dive only when it needs one; similar assets are
-- ranked in code and written into Mandate's list Portfolio ideas, with
-- one cheap call a day (job kind idea_lines) for their "why it fits" lines.
-- Nothing is ever added to the paper book by Mandate. New here:
--
--   portfolio_reviews        one row a day: when it ran, its counts, its
--                            summary line
--   portfolio_review_items   one row per open position per review: what
--                            changed (computed in code), the thesis state,
--                            the escalation, and the AI note once written
--   portfolio_escalations    deep dives the review asked for: pending until
--                            today's cap and the Deep research budget allow,
--                            then queued with the job, oldest first
--   portfolio_ideas          a similar asset found for a position: where it
--                            came from, its signals and rank, its list row,
--                            and the one line the AI wrote for it
--   watchlists.purpose       'portfolio_ideas' marks Mandate's second
--                            list; Mandate picks keeps purpose null, so the
--                            one-Mandate-list index now reads purpose too
--
-- The review's alert is a system alert (alerts.Raise, event
-- portfolio_review): it is always on the console's alert list and leaves the
-- console only while the alert_events setting has portfolio_review, which
-- it does not by default.
--
-- Budgets do not move: the notes and lines are paid from the Portfolio jobs
-- budget, the escalated deep dives from Deep research's.
--
-- Re-runnable. Rollback: delete from watchlist_items where watchlist_id in
-- (select id from watchlists where purpose = 'portfolio_ideas'); delete from
-- watchlists where purpose = 'portfolio_ideas'; drop index
-- watchlists_one_purpose; drop index watchlists_one_mandate and create it
-- again as 0013 did; alter table watchlists drop column purpose; drop table
-- portfolio_ideas, portfolio_escalations, portfolio_review_items,
-- portfolio_reviews.

alter table watchlists add column if not exists purpose text;
alter table watchlists drop constraint if exists watchlists_purpose_check;
alter table watchlists add constraint watchlists_purpose_check check (purpose is null or purpose in ('portfolio_ideas'));
drop index if exists watchlists_one_mandate;
create unique index if not exists watchlists_one_mandate_picks on watchlists (owner) where owner = 'mandate' and purpose is null;
create unique index if not exists watchlists_one_purpose on watchlists (purpose) where purpose is not null;

create table if not exists portfolio_reviews (
    id           uuid primary key default gen_random_uuid(),
    seq          bigserial unique,
    day          date not null unique,
    started_at   timestamptz not null default now(),
    finished_at  timestamptz,
    status       text not null default 'running' check (status in ('running', 'done', 'failed', 'skipped')),
    trigger      text not null default 'schedule' check (trigger in ('schedule', 'you')),
    positions    int not null default 0,
    escalated    int not null default 0,
    deferred     int not null default 0,
    ideas        int not null default 0,
    line         text,
    summary      jsonb not null default '{}',
    error        text
);

create table if not exists portfolio_review_items (
    id            uuid primary key default gen_random_uuid(),
    review_id     uuid not null references portfolio_reviews (id) on delete cascade,
    subject_id    uuid not null references subjects (id),
    portfolio_id  uuid not null references portfolios (id),
    status        text not null check (status in ('steady', 'watch', 'attention')),
    thesis_state  text not null default 'none',
    facts         jsonb not null default '{}',
    changes       text[] not null default '{}',
    action        text,
    escalation    text,
    note          text,
    note_model    text,
    note_at       timestamptz,
    note_job_id   uuid,
    created_at    timestamptz not null default now(),
    unique (review_id, subject_id, portfolio_id)
);
create index if not exists portfolio_review_items_subject on portfolio_review_items (subject_id, created_at desc);

create table if not exists portfolio_escalations (
    id          uuid primary key default gen_random_uuid(),
    subject_id  uuid not null references subjects (id),
    review_id   uuid references portfolio_reviews (id) on delete set null,
    reason      text not null check (reason in ('no_research', 'thesis_broken', 'thesis_tripping', 'thesis_out_of_date',
                                                'material_filing', 'large_move', 'research_old')),
    detail      text,
    status      text not null default 'pending' check (status in ('pending', 'queued', 'done', 'dropped')),
    job_id      uuid,
    created_at  timestamptz not null default now(),
    queued_at   timestamptz,
    closed_at   timestamptz,
    closed_why  text
);
create unique index if not exists portfolio_escalations_open on portfolio_escalations (subject_id) where status in ('pending', 'queued');
create index if not exists portfolio_escalations_queue on portfolio_escalations (status, created_at);

create table if not exists portfolio_ideas (
    id                   uuid primary key default gen_random_uuid(),
    subject_id           uuid not null unique references subjects (id),
    key                  text not null,
    market               text not null check (market in ('stocks', 'crypto')),
    source_subject_id    uuid not null references subjects (id),
    source_portfolio_id  uuid references portfolios (id),
    review_id            uuid references portfolio_reviews (id) on delete set null,
    watchlist_item_id    uuid references watchlist_items (id) on delete set null,
    sources              text[] not null default '{}',
    reason               text not null,
    score                double precision not null default 0,
    signals              jsonb not null default '{}',
    why_line             text,
    why_model            text,
    why_at               timestamptz,
    created_at           timestamptz not null default now(),
    last_seen_at         timestamptz not null default now()
);
create index if not exists portfolio_ideas_review on portfolio_ideas (review_id);

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on portfolio_reviews, portfolio_review_items, portfolio_escalations, portfolio_ideas to research_core;
        grant usage, select on sequence portfolio_reviews_seq_seq to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on portfolio_reviews, portfolio_escalations to research_worker;
        grant select, update on portfolio_review_items, portfolio_ideas to research_worker;
    end if;
end
$$;
