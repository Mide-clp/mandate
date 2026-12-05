-- Per app budget lines under the
-- platform's daily cap. The cap is the research app's budgets.daily_usd
-- (0016), which this does not touch; a line is the most one app's model calls
-- may spend in a UTC day, and the lines together never exceed the cap
-- (platform.set_app_budget refuses a line that would). The research app's
-- own per stage budgets stay in public.budgets and its stage rows; it has no
-- line here. The desk's line (4.00 USD) is written by the desk's
-- bootstrap, not here. The kill switch routes need no schema: POST
-- /api/kill and /api/resume write the settings row kill_switch, as PUT
-- /api/settings/kill_switch does.
--
-- It also adds three functions the desk's build asked for: my_settings_versions,
-- my_events and record_vendor_usage (the vendor usage writer; a later
-- platform file takes 0004).
--
-- Re-runnable. Rollback: drop function platform.set_app_budget(text, numeric,
-- jsonb, text), platform.my_budget(), platform.my_settings_versions(text),
-- platform.my_events(bigint, int), platform.record_vendor_usage(text, text,
-- text, int, numeric, int); drop table platform.app_budgets; revoke select on
-- public.budgets from platform_owner.

create table if not exists platform.app_budgets (
  app         text primary key check (app in ('research', 'meme')),
  ai_line_usd numeric(10,2) not null check (ai_line_usd >= 0),
  steps       jsonb not null default '[]'::jsonb,
  updated_at  timestamptz not null default now(),
  updated_by  text not null,
  constraint app_budgets_not_research check (app <> 'research')
);
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter table platform.app_budgets owner to platform_owner$s$; end if; end $$;

do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant select on public.budgets to platform_owner$s$; end if; end $$;

-- Set an app's line; only the platform (a research role, the platform API
-- today) may. The lines' sum must stay within the daily cap when one is set.
create or replace function platform.set_app_budget(p_app text, p_line numeric, p_steps jsonb, p_actor text)
  returns numeric
  language plpgsql volatile security definer set search_path = pg_catalog, pg_temp
as $$
declare
  cap   numeric;
  other numeric;
begin
  if platform.caller_app() <> 'research' then
    raise exception 'platform.set_app_budget: only the platform sets budget lines';
  end if;
  if p_actor is null or p_actor = '' then
    raise exception 'platform.set_app_budget: an actor is required';
  end if;
  select b.daily_usd into cap from public.budgets b where b.id = 1;
  select coalesce(sum(a.ai_line_usd), 0) into other from platform.app_budgets a where a.app <> p_app;
  if cap is not null and other + p_line > cap then
    raise exception 'platform.set_app_budget: lines of % USD would exceed the daily cap of % USD', other + p_line, cap
      using errcode = 'check_violation';
  end if;
  insert into platform.app_budgets (app, ai_line_usd, steps, updated_at, updated_by)
    values (p_app, p_line, coalesce(p_steps, '[]'::jsonb), now(), p_actor)
    on conflict (app) do update set ai_line_usd = excluded.ai_line_usd, steps = excluded.steps,
      updated_at = excluded.updated_at, updated_by = excluded.updated_by;
  return p_line;
end
$$;

-- The calling app's line, its steps and the platform cap.
create or replace function platform.my_budget()
  returns table (ai_line_usd numeric, steps jsonb, daily_cap_usd numeric)
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select a.ai_line_usd, a.steps, (select b.daily_usd from public.budgets b where b.id = 1)
      from platform.app_budgets a where a.app = platform.caller_app() $$;

do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.set_app_budget(text, numeric, jsonb, text) owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.my_budget() owner to platform_owner$s$; end if; end $$;
revoke all on function platform.set_app_budget(text, numeric, jsonb, text) from public;
revoke all on function platform.my_budget() from public;

-- Reads and one writer for the desk, on top of 0001 and 0002 (named here;
-- execute for the desk's roles is granted by its own migration).

-- The calling app's versions of a versioned key (meme.rails), newest first.
create or replace function platform.my_settings_versions(p_key text)
  returns table (id bigint, version int, value jsonb, created_at timestamptz, author text, note text, active boolean)
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select v.id, v.version, v.value, v.created_at, v.author, v.note, v.active from platform.settings_versions v
      where v.app = platform.caller_app() and v.key = p_key order by v.version desc $$;

-- The calling app's events after a sequence number, oldest first (its stream).
create or replace function platform.my_events(p_after bigint default 0, p_limit int default 500)
  returns table (seq bigint, ts timestamptz, topic text, entity text, entity_id text, payload jsonb, actor text, verb text)
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select e.seq, e.ts, e.topic, e.entity, e.entity_id, e.payload, e.actor, e.verb from public.events e
      where e.app = platform.caller_app() and e.seq > coalesce(p_after, 0)
      order by e.seq limit least(greatest(coalesce(p_limit, 500), 1), 5000) $$;

-- One metered vendor call of the calling app.
create or replace function platform.record_vendor_usage(p_vendor text, p_endpoint text, p_status text,
    p_units int default 1, p_credits numeric default null, p_latency_ms int default null) returns bigint
  language sql volatile security definer set search_path = pg_catalog, pg_temp
as $$ insert into platform.vendor_usage (app, vendor, endpoint, units, credits, latency_ms, status)
      values (platform.caller_app(), p_vendor, p_endpoint, coalesce(p_units, 1), p_credits, p_latency_ms, p_status)
      returning id $$;

do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.my_settings_versions(text) owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.my_events(bigint, int) owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.record_vendor_usage(text, text, text, int, numeric, int) owner to platform_owner$s$; end if; end $$;
revoke all on function platform.my_settings_versions(text) from public;
revoke all on function platform.my_events(bigint, int) from public;
revoke all on function platform.record_vendor_usage(text, text, text, int, numeric, int) from public;
