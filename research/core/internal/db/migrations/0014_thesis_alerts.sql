-- The thesis engine's tables (one immutable row per
-- version, its predicates with live state, an append only timeline), the book
-- review, and alerts (rules by scope, edge triggered fires, delivery state).

create table if not exists thesis (
    id                uuid primary key default gen_random_uuid(),
    subject_id        uuid not null references subjects (id),
    portfolio_id      uuid references portfolios (id),        -- null replaces the legacy WATCHLIST_PORTFOLIO_ID 0
    report_id         uuid references reports (id),
    version           int not null,
    status            text not null check (status in ('proposed', 'active', 'superseded', 'broken', 'closed')),
    stance            text not null,
    conviction        int,
    horizon_months    int not null,
    headline          text not null,
    body              text not null,
    entry_context     text,
    fact_pack         jsonb not null default '{}',
    fact_hash         text not null default '',
    trigger_hash      text,
    research_brief    text,
    sources           jsonb not null default '[]',
    models            jsonb not null default '{}',
    confidence        text not null default 'medium',
    valuation         jsonb,
    created_at        timestamptz not null default now(),
    superseded_at     timestamptz,
    supersede_reason  text,
    legacy_id         int
);
create index if not exists thesis_subject on thesis (subject_id, version desc);
create index if not exists thesis_status on thesis (status);
-- One active version per (subject, portfolio or watchlist).
create unique index if not exists thesis_one_active on thesis (subject_id, coalesce(portfolio_id, '00000000-0000-0000-0000-000000000000'::uuid)) where status = 'active';

create table if not exists thesis_predicate (
    id               bigserial primary key,
    thesis_id        uuid not null references thesis (id) on delete cascade,
    predicate_id     text not null,
    kind             text not null check (kind in ('hard', 'soft')),
    claim            text not null,
    spec             jsonb not null,
    severity         text not null check (severity in ('fatal', 'structural', 'watch')),
    state            text not null check (state in ('holding', 'tripping', 'breached', 'unevaluable')),
    trip_count       int not null default 0,
    first_trip_at    timestamptz,
    last_checked_at  timestamptz,
    last_value       text,
    legacy_id        int,
    unique (thesis_id, predicate_id)
);

-- kinds: created, check, trip, untrip, breach, superseded, override, accepted,
-- adopted, plus the new fact_hash_changed, rerearch_queued, proposed, closed.
create table if not exists thesis_event (
    id            bigserial primary key,
    thesis_id     uuid not null references thesis (id) on delete cascade,
    predicate_id  text,
    kind          text not null,
    detail        jsonb not null default '{}',
    created_at    timestamptz not null default now(),
    legacy_id     int
);
create index if not exists thesis_event_tid on thesis_event (thesis_id, created_at);
create index if not exists thesis_event_kind on thesis_event (kind, created_at desc);

create table if not exists book_reviews (
    id                      uuid primary key default gen_random_uuid(),
    portfolio_id            uuid not null references portfolios (id),
    run_id                  uuid references runs (id),
    created_at              timestamptz not null default now(),
    model                   text,
    positions               int,
    ranked                  int,
    total_value             double precision,
    concentration_top2_pct  double precision,
    payload                 jsonb not null,
    legacy_id               int
);
create index if not exists book_reviews_pc on book_reviews (portfolio_id, created_at desc);

-- Alerts. A rule names a scope and a type; the engine (core/internal/alerts)
-- evaluates every enabled rule each minute, fires only on a state transition
-- recorded in alert_state, and honours cooldown_seconds per dedupe key.
create table if not exists alert_rules (
    id                uuid primary key default gen_random_uuid(),
    scope             text not null check (scope in ('subject', 'watchlist', 'portfolio', 'global')),
    scope_id          uuid,
    type              text not null check (type in ('price_vs_entry', 'liquidity_change', 'holder_change',
                                                   'new_contradiction', 'source_removed', 'predicate_breach',
                                                   'score_change', 'rerearch_result', 'exit_logged')),
    params            jsonb not null default '{}',
    channel           text not null default 'notify',   -- notify (Telegram then Pushover), digest, none
    cooldown_seconds  int not null default 0,
    enabled           boolean not null default true,
    created_by        text not null default 'user',
    created_at        timestamptz not null default now()
);
create index if not exists alert_rules_enabled on alert_rules (enabled) where enabled;

create table if not exists alerts (
    id               uuid primary key default gen_random_uuid(),
    rule_id          uuid references alert_rules (id) on delete set null,
    subject_id       uuid references subjects (id),
    thesis_id        uuid references thesis (id),
    predicate_id     text,
    dedupe_key       text not null,
    severity         text not null default 'watch',
    title            text not null,
    body             text not null,
    payload          jsonb not null default '{}',
    created_at       timestamptz not null default now(),
    delivered_at     timestamptz,
    delivery         jsonb,
    acknowledged_at  timestamptz
);
create index if not exists alerts_created on alerts (created_at desc);
create index if not exists alerts_open on alerts (created_at desc) where acknowledged_at is null;

create table if not exists alert_state (
    dedupe_key     text primary key,
    last_state     text,
    last_fired_at  timestamptz,
    cursor         bigint not null default 0,         -- for event rules: the last thesis_event or evidence id consumed
    updated_at     timestamptz not null default now()
);

-- The default rule set, global scope, so the migrated book is watched from
-- the first tick. holder_change ships disabled: the legacy has no holder source.
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'price_vs_entry', '{"up_pct": 50, "down_pct": 20}', 21600, true, 'migration'
where not exists (select 1 from alert_rules where type = 'price_vs_entry' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'predicate_breach', '{}', 0, true, 'migration'
where not exists (select 1 from alert_rules where type = 'predicate_breach' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'exit_logged', '{}', 0, true, 'migration'
where not exists (select 1 from alert_rules where type = 'exit_logged' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'rerearch_result', '{}', 0, true, 'migration'
where not exists (select 1 from alert_rules where type = 'rerearch_result' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'score_change', '{"delta": 15}', 86400, true, 'migration'
where not exists (select 1 from alert_rules where type = 'score_change' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'liquidity_change', '{"down_pct": 40}', 21600, true, 'migration'
where not exists (select 1 from alert_rules where type = 'liquidity_change' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'new_contradiction', '{}', 0, true, 'migration'
where not exists (select 1 from alert_rules where type = 'new_contradiction' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'source_removed', '{}', 86400, true, 'migration'
where not exists (select 1 from alert_rules where type = 'source_removed' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'holder_change', '{"reason": "no holder source in this deployment"}', 86400, false, 'migration'
where not exists (select 1 from alert_rules where type = 'holder_change' and scope = 'global');
