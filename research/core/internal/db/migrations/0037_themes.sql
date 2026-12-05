-- Themes: discovering market narratives (a privacy rally that lifts ZEC and
-- then NEAR, say), each with a thesis and its invalidation.
--
-- A theme is a subjects row of kind 'theme'. Its thesis is an ordinary
-- thesis row with ordinary thesis_predicate rows, so the daily predicate
-- check, the soft judge, thesis_event history and the predicate_breach
-- alert rule all work on it unchanged. New here:
--
--   market_daily        one row a day: total crypto market cap (CoinGecko
--                       /global), BTC dominance, total DeFi TVL (DefiLlama)
--   tvl_category_daily  DefiLlama TVL summed by protocol category, a day
--   theme_member_daily  daily price, market cap and volume of every coin a
--                       theme looks at (and bitcoin, the benchmark),
--                       backfilled 365 days on first sight (the Demo key's
--                       limit) and topped up by the daily scan
--   themes              one row per theme: status, where it came from, its
--                       CoinGecko categories, search terms, evidence, draft
--   theme_members       the coins expressing a theme, with role and rank
--   theme_signals       every detector signal that fired, with its numbers
--   theme_event         membership changes and status flips (the thesis's
--                       own history stays in thesis_event)
--   theme_news_daily    articles a day on a theme's search terms (GDELT)
--
-- category_snapshots (0034) is the daily category history, standing in for
-- theme_category_snapshots; market_daily carries the total it is divided by.
--
-- Also: cost_ledger.kind gains 'theme' (the one cheap drafting call);
-- alert_rules gains the types theme_status and theme_new with a global rule
-- each; alert_events (the setting) gains theme_status where it is set; a
-- daily budget row for the new themes stage.
--
-- Budget. The themes stage spends on one cheap call a day at most three
-- times (theme_draft). Its budget_themes row is $0.05 a day, added only
-- when absent. The total does not rise: the same $0.05 is taken from Deep
-- research's budget, but only while research still holds the amount
-- migration 0033 set (by 'mandate') and has at least $0.25 of it; a budget
-- the operator set is left alone (the daily cap stays the ceiling either
-- way, rule 2 of 0033).
--
-- Re-runnable. Rollback: delete from subjects where kind = 'theme' after
-- deleting their thesis rows (cascade covers predicates and events); drop
-- table theme_news_daily, theme_event, theme_signals, theme_members, themes,
-- theme_member_daily, tvl_category_daily, market_daily; delete the
-- budget_themes row (and add its usd back to budget_research if it was
-- taken); put cost_ledger_kind_check and alert_rules_type_check back to
-- their 0036 and 0014 lists after deleting rows of the new kinds.

create table if not exists market_daily (
    day               date primary key,
    total_market_cap  double precision,
    btc_dominance     double precision,
    defi_tvl          double precision,
    taken_at          timestamptz not null default now()
);

create table if not exists tvl_category_daily (
    day       date not null,
    category  text not null,
    tvl       double precision not null,
    protocols int not null default 0,
    primary key (day, category)
);

create table if not exists theme_member_daily (
    coingecko_id  text not null,
    day           date not null,
    price_usd     double precision,
    market_cap    double precision,
    volume_usd    double precision,
    primary key (coingecko_id, day)
);
create index if not exists theme_member_daily_day on theme_member_daily (day);

create table if not exists themes (
    id                 uuid primary key default gen_random_uuid(),
    subject_id         uuid not null unique references subjects (id),
    slug               text not null unique,
    name               text not null,
    market             text not null default 'crypto' check (market in ('crypto', 'stocks')),
    source             text not null check (source in ('category', 'cluster', 'operator')),
    category_ids       text[] not null default '{}',
    search_terms       text[] not null default '{}',
    benchmark          text not null default 'BTC',
    status             text not null default 'candidate' check (status in
        ('candidate', 'proposed', 'active', 'weakening', 'invalidated', 'expired', 'dismissed')),
    status_reason      text,
    first_detected_at  timestamptz not null default now(),
    adopted_at         timestamptz,
    adopted_by         text,
    status_at          timestamptz not null default now(),
    evidence           jsonb not null default '{}',
    draft              jsonb,
    drafted_at         timestamptz,
    score              double precision,
    created_by         text not null default 'detector'
);
create index if not exists themes_status on themes (status, status_at desc);

create table if not exists theme_members (
    theme_id      uuid not null references themes (id) on delete cascade,
    coingecko_id  text not null,
    symbol        text,
    name          text,
    subject_id    uuid references subjects (id),
    role          text not null check (role in ('leader', 'catch_up', 'shovel', 'member', 'excluded')),
    rank          int,
    numbers       jsonb not null default '{}',
    reason        text,
    set_by        text not null default 'detector',
    emitted_at    timestamptz,
    added_at      timestamptz not null default now(),
    removed_at    timestamptz,
    primary key (theme_id, coingecko_id)
);
create index if not exists theme_members_coin on theme_members (coingecko_id) where removed_at is null;

create table if not exists theme_signals (
    id        bigserial primary key,
    theme_id  uuid references themes (id) on delete set null,
    day       date not null,
    kind      text not null check (kind in
        ('category_breakout', 'leader_breakout', 'breadth', 'cluster', 'tvl_rotation', 'news_velocity')),
    key       text not null,
    score     double precision,
    evidence  jsonb not null,
    unique (day, kind, key)
);
create index if not exists theme_signals_theme on theme_signals (theme_id, day desc);

create table if not exists theme_event (
    id          bigserial primary key,
    theme_id    uuid not null references themes (id) on delete cascade,
    kind        text not null,
    detail      jsonb not null default '{}',
    created_at  timestamptz not null default now()
);
create index if not exists theme_event_tid on theme_event (theme_id, created_at);

create table if not exists theme_news_daily (
    theme_id  uuid not null references themes (id) on delete cascade,
    day       date not null,
    articles  int not null,
    source    text not null default 'gdelt',
    primary key (theme_id, day)
);

-- The one drafting call is ledgered as kind theme.
alter table cost_ledger drop constraint if exists cost_ledger_kind_check;
alter table cost_ledger add constraint cost_ledger_kind_check
    check (kind in ('gate', 'scout', 'project', 'social', 'narrative', 'onchain', 'contrarian', 'synthesis', 'other',
                    'business', 'fundamentals', 'ownership', 'news', 'theme'));

-- Two alert types: a theme weakening or invalidated, and a new theme drafted.
alter table alert_rules drop constraint if exists alert_rules_type_check;
alter table alert_rules add constraint alert_rules_type_check check (type in ('price_vs_entry', 'liquidity_change', 'holder_change',
    'new_contradiction', 'source_removed', 'predicate_breach', 'score_change', 'rerearch_result', 'exit_logged',
    'theme_status', 'theme_new'));
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'theme_status', '{}', 0, true, 'migration'
where not exists (select 1 from alert_rules where type = 'theme_status' and scope = 'global');
insert into alert_rules (scope, type, params, cooldown_seconds, enabled, created_by)
select 'global', 'theme_new', '{}', 0, true, 'migration'
where not exists (select 1 from alert_rules where type = 'theme_new' and scope = 'global');

-- alert_events: a theme weakening or invalidated alerts by default (it is
-- new, so no one chose otherwise); a new theme does not.
update settings set value = value || '["theme_status"]'::jsonb, updated_at = now()
where key = 'alert_events' and jsonb_typeof(value) = 'array' and not value ? 'theme_status';

-- The themes stage budget, taken from research's migration default.
do $$
declare
    research numeric;
    research_by text;
    taken boolean := false;
begin
    if exists (select 1 from settings where key = 'budget_themes') then
        return;
    end if;
    select (value->>'usd')::numeric, value->>'by' into research, research_by from settings where key = 'budget_research';
    if research is not null and research_by = 'mandate' and research >= 0.25 then
        update settings set value = value || jsonb_build_object('usd', research - 0.05, 'at', now(),
               'note', 'Set by migration 0033 from the daily cap; $0.05 moved to Themes by migration 0037.'), updated_at = now()
        where key = 'budget_research';
        insert into settings_audit (area, key, old_value, new_value, actor, reason)
        select 'stage_budget', 'budget_research', jsonb_build_object('usd', research), value, 'mandate',
               'Migration 0037: $0.05 a day moved from Deep research to Themes, so the total does not rise'
        from settings where key = 'budget_research';
        taken := true;
    end if;
    insert into settings (key, value) values ('budget_themes', jsonb_build_object('usd', 0.05, 'by', 'mandate', 'at', now(),
        'note', case when taken then 'Set by migration 0037, taken from Deep research''s budget.'
                     else 'Set by migration 0037; Deep research''s budget was yours, so it was left alone.' end));
    insert into settings_audit (area, key, old_value, new_value, actor, reason)
    select 'stage_budget', 'budget_themes', null, value, 'mandate', 'Migration 0037: a daily budget for the themes stage'
    from settings where key = 'budget_themes';
end
$$;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on market_daily, tvl_category_daily, theme_member_daily, themes, theme_members,
            theme_signals, theme_event, theme_news_daily to research_core;
        grant usage, select on sequence theme_signals_id_seq, theme_event_id_seq to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on market_daily, tvl_category_daily, theme_member_daily, theme_signals, theme_news_daily to research_worker;
        grant select, update on themes to research_worker;
        grant select, insert, update on theme_members, theme_event to research_worker;
        grant usage, select on sequence theme_event_id_seq to research_worker;
    end if;
end
$$;
