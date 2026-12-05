-- Settings in the database.
--
-- The database is the one source of truth for what the operator can set:
-- the model catalog and prices, the model policy (versioned), the AI
-- services' own switches and caps, the budgets, and every other knob as a
-- typed `settings` row. Every write lands in settings_audit with its old and
-- new value so it can be reverted. worker/config/models.yaml and the price
-- JSON files become seeds: copied in here once, ignored after that.
--
-- Note on names: policy_versions already holds the trading policy (0011), so
-- the model policy lives in model_policy_versions.

-- Every model each AI service lists, refreshed daily by the core.
create table if not exists model_catalog (
    provider           text not null,
    model              text not null,
    display_name       text,
    line               text,                              -- haiku, sonnet, opus, flash, pro ...
    max_input_tokens   bigint,
    max_output_tokens  bigint,
    capabilities       jsonb not null default '{}',       -- {thinking, web_search, tools, images, pdfs, batch, structured_outputs, effort: [...]}
    lifecycle          text not null default 'active' check (lifecycle in ('active', 'deprecated', 'retired')),
    deprecated_at      timestamptz,
    retires_at         timestamptz,
    first_seen         timestamptz not null default now(),
    last_seen          timestamptz not null default now(),
    source             text not null default 'api' check (source in ('api', 'manual')),
    listed             boolean not null default true,     -- in the service's newest list (manual rows: not asked)
    primary key (provider, model)
);

-- Prices per model, versioned: a change is a new row, so a ledger row keeps
-- the price it was charged at. `tiers` is the full rate card in the shape the
-- ledger prices with (standard/long, peak/off_peak, le_200k/gt_200k); the
-- flat columns are the headline tier for lists and sorting.
create table if not exists model_prices (
    id                   bigserial primary key,
    provider             text not null,
    model                text not null,
    tier                 text not null,                   -- the headline tier the flat columns show
    input_per_m          numeric(14, 6),
    output_per_m         numeric(14, 6),
    cache_write_per_m    numeric(14, 6),
    cache_read_per_m     numeric(14, 6),
    web_search_per_1000  numeric(14, 6),
    tiers                jsonb not null,
    effective_from       timestamptz not null default now(),
    note                 text,
    author               text not null default 'mandate',
    created_at           timestamptz not null default now()
);
create index if not exists model_prices_lookup on model_prices (provider, model, effective_from desc, id desc);

-- The model policy, versioned. `policy` is an array of {task, entries:
-- [{provider, model, tier}]} so the task order the operator sees survives.
create table if not exists model_policy_versions (
    id          bigserial primary key,
    policy      jsonb not null,
    active      boolean not null default false,
    note        text,
    author      text not null default 'mandate',
    source      text not null default 'console',          -- file, settings, console, revert, preset
    created_at  timestamptz not null default now()
);
create unique index if not exists model_policy_versions_one_active on model_policy_versions (active) where active;

-- Each AI service's own switches and caps. A null cap is no cap.
create table if not exists provider_settings (
    provider            text primary key,
    enabled             boolean not null default true,
    daily_cap_usd       numeric(12, 4),
    monthly_cap_usd     numeric(12, 4),
    max_concurrent      int check (max_concurrent is null or max_concurrent > 0),
    preferred_model     text,
    note                text,
    catalog_checked_at  timestamptz,
    catalog_ok_at       timestamptz,
    catalog_error       text,
    credit              jsonb,                             -- what the service says is left, where it says (DeepSeek)
    credit_at           timestamptz,
    updated_at          timestamptz not null default now()
);
insert into provider_settings (provider) values ('anthropic'), ('deepseek'), ('google') on conflict (provider) do nothing;

-- The budgets, one row. A null field is filled once from the environment of
-- whichever process first knows it (the core for the daily cap, the worker
-- for the per session limits), then the database wins.
create table if not exists budgets (
    id                   int primary key default 1 check (id = 1),
    daily_usd            numeric(12, 4) check (daily_usd is null or daily_usd > 0),
    monthly_usd          numeric(12, 4) check (monthly_usd is null or monthly_usd > 0),
    per_session_usd      numeric(12, 4) check (per_session_usd is null or per_session_usd > 0),
    per_bundle_usd       numeric(12, 4) check (per_bundle_usd is null or per_bundle_usd > 0),
    tier_deep_share      numeric(5, 4) not null default 0.5 check (tier_deep_share between 0 and 1),
    tier_standard_share  numeric(5, 4) not null default 0.2 check (tier_standard_share between 0 and 1),
    at_cap               text not null default 'wait' check (at_cap in ('wait', 'stop')),
    warn_percents        int[] not null default '{50,80,100}',
    updated_at           timestamptz not null default now()
);
insert into budgets (id, daily_usd)
select 1, (select (value #>> '{}')::numeric from settings where key = 'daily_budget_usd'
           and jsonb_typeof(value) in ('number', 'string') and (value #>> '{}') ~ '^[0-9]+(\.[0-9]+)?$' and (value #>> '{}')::numeric > 0)
on conflict (id) do nothing;

-- Who changed what, when, from what to what. Revert writes a new row.
create table if not exists settings_audit (
    id             bigserial primary key,
    area           text not null,                          -- knob, budgets, provider, policy, price, gate, trading
    key            text not null,
    old_value      jsonb,
    new_value      jsonb,
    actor          text not null default 'console',
    reason         text,
    reverted_from  bigint references settings_audit (id),
    created_at     timestamptz not null default now()
);
create index if not exists settings_audit_newest on settings_audit (created_at desc, id desc);

-- Outside services, status only (never a secret): present or missing, last
-- success, last error. The worker reports the keys it can read.
create table if not exists connection_status (
    name           text primary key,
    present        boolean,
    detail         text,
    last_success   timestamptz,
    last_error     text,
    last_error_at  timestamptz,
    reported_by    text not null default 'core',
    updated_at     timestamptz not null default now()
);

-- The worker's agent files as it loaded them, so the core can show each
-- researcher's defaults beside the operator's overrides.
create table if not exists agent_defaults (
    name           text primary key,
    role           text not null,
    agent_version  text not null,
    runner         text not null,
    task_class     text not null,
    max_turns      int not null,
    budget_share   numeric(6, 4) not null,
    wall_seconds   int not null,
    updated_at     timestamptz not null default now()
);

-- Which settings produced a session.
alter table runs add column if not exists policy_version_id bigint;

-- Seed: the policy in force today. The settings override when one was
-- saved (in the canonical task order), else worker/config/models.yaml as of
-- 11 Oct 2026.
insert into model_policy_versions (policy, active, note, author, source)
select coalesce(
    (select jsonb_agg(jsonb_build_object('task', e.k, 'entries', e.v)
                      order by coalesce(array_position(array['agent_research', 'contrarian', 'classify', 'extract', 'grounded_search', 'compile'], e.k), 99), e.k)
       from settings s, jsonb_each(s.value) as e(k, v)
      where s.key = 'model_policy' and jsonb_typeof(s.value) = 'object' and jsonb_typeof(e.v) = 'array'),
    '[{"task":"agent_research","entries":[{"provider":"google","model":"gemini-3.8-flash","tier":"cheap"},{"provider":"google","model":"gemini-3.5-flash","tier":"standard"}]},{"task":"contrarian","entries":[{"provider":"google","model":"gemini-3.5-flash","tier":"standard"},{"provider":"google","model":"gemini-3.8-flash","tier":"cheap"}]},{"task":"classify","entries":[{"provider":"google","model":"gemini-3.8-flash","tier":"cheap"},{"provider":"google","model":"gemini-3.5-flash","tier":"standard"}]},{"task":"extract","entries":[{"provider":"google","model":"gemini-3.8-flash","tier":"cheap"},{"provider":"google","model":"gemini-3.5-flash","tier":"standard"}]},{"task":"grounded_search","entries":[{"provider":"google","model":"gemini-3.8-flash","tier":"standard"}]},{"task":"compile","entries":[{"provider":"google","model":"gemini-3.5-flash","tier":"standard"},{"provider":"google","model":"gemini-3.8-flash","tier":"cheap"}]}]'::jsonb),
    true,
    case when exists (select 1 from settings where key = 'model_policy' and jsonb_typeof(value) = 'object')
         then 'copied from the saved model_policy setting' else 'copied from worker/config/models.yaml' end,
    'mandate',
    case when exists (select 1 from settings where key = 'model_policy' and jsonb_typeof(value) = 'object') then 'settings' else 'file' end
where not exists (select 1 from model_policy_versions);

-- Seed: prices from core/internal/ledger/prices/2026-10-09.1.json.
with doc as (select '[{"model":"claude-opus-5-5","provider":"anthropic","web_search_usd_per_1000":"10.00","tiers":{"standard":{"uncached_input":"4.00","cache_write_5m":"5.00","cache_write_1h":"8.00","cache_read":"0.20","output":"20.00"}}},{"model":"claude-sonnet-5-5","provider":"anthropic","web_search_usd_per_1000":"10.00","tiers":{"standard":{"uncached_input":"2.00","cache_write_5m":"2.50","cache_write_1h":"4.00","cache_read":"0.20","output":"10.00"}}},{"model":"claude-haiku-5-5","provider":"anthropic","web_search_usd_per_1000":"10.00","tiers":{"standard":{"uncached_input":"0.10","cache_write_5m":"0.125","cache_write_1h":"0.20","cache_read":"0.01","output":"0.50"},"long":{"uncached_input":"0.50","cache_write_5m":"0.625","cache_write_1h":"1.00","cache_read":"0.05","output":"2.50"}}},{"model":"deepseek-v4-pro","provider":"deepseek","tiers":{"peak":{"uncached_input":"1.32","cache_read":"0.044","output":"3.96"},"off_peak":{"uncached_input":"0.66","cache_read":"0.022","output":"1.98"}}},{"model":"deepseek-v4-flash","provider":"deepseek","tiers":{"peak":{"uncached_input":"0.30","cache_read":"0.006","output":"1.20"},"off_peak":{"uncached_input":"0.15","cache_read":"0.003","output":"0.60"}}},{"model":"deepseek-flash","provider":"deepseek","tiers":{"peak":{"uncached_input":"0.30","cache_read":"0.006","output":"1.20"},"off_peak":{"uncached_input":"0.15","cache_read":"0.003","output":"0.60"}}},{"model":"gemini-3.8-flash","provider":"google","tiers":{"le_200k":{"uncached_input":"0.75","cache_read":"0.075","output":"3.75"}}},{"model":"gemini-3.5-flash","provider":"google","tiers":{"le_200k":{"uncached_input":"1.50","cache_read":"0.15","output":"9.00"}}}]'::jsonb as j),
m as (
    select e->>'provider' as provider, e->>'model' as model, e->'tiers' as tiers,
           nullif(e->>'web_search_usd_per_1000', '')::numeric as web,
           case e->>'provider' when 'deepseek' then 'peak' when 'google' then 'le_200k' else 'standard' end as tier
    from doc, jsonb_array_elements(doc.j) as e
)
insert into model_prices (provider, model, tier, input_per_m, output_per_m, cache_write_per_m, cache_read_per_m,
                          web_search_per_1000, tiers, effective_from, note, author)
select provider, model, tier, (tiers->tier->>'uncached_input')::numeric, (tiers->tier->>'output')::numeric,
       (tiers->tier->>'cache_write_5m')::numeric, (tiers->tier->>'cache_read')::numeric, web, tiers,
       '2026-10-09T00:00:00Z', 'seeded from price table 2026-10-09.1', 'mandate'
from m
where not exists (select 1 from model_prices);

-- Seed: the catalog knows every priced or chosen model before the first
-- refresh, as manual rows, so the policy in force validates on day one.
insert into model_catalog (provider, model, source, listed, display_name)
select distinct provider, model, 'manual', false, model from model_prices
on conflict (provider, model) do nothing;
insert into model_catalog (provider, model, source, listed, display_name)
select distinct e->>'provider', e->>'model', 'manual', false, e->>'model'
from model_policy_versions v, jsonb_array_elements(v.policy) t, jsonb_array_elements(t->'entries') e
where v.active
on conflict (provider, model) do nothing;

-- Typed settings rows that exist today keep their values; new knobs read
-- their defaults from the core's registry until first saved.
