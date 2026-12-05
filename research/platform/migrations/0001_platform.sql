-- Schema platform and the new
-- tables and functions only. Nothing here changes a research table, a
-- research settings row or a research grant: the research settings stay in
-- public.settings, and the shared tables (cost_ledger, events,
-- notifications, alert_rules) gain their app column in 0002, with the write
-- functions that insert into them.
--
-- Who is calling: platform.caller_app() names the app of the session's login
-- role. The desk's roles (meme_core, meme_worker, meme_progress, created by
-- the desk's own migration 0001) are app 'meme'; every other role is the
-- research app, which today also serves the platform API. A function never
-- takes the app as an argument.
--
-- Re-runnable. Rollback: drop schema platform cascade; drop role
-- platform_owner (after reassigning nothing: it owns only this schema).

do $$
begin
  if not exists (select 1 from pg_roles where rolname = 'platform_owner') and (select rolsuper or rolcreaterole from pg_roles where rolname = current_user) then
    create role platform_owner nologin;
  end if;
end
$$;

create schema if not exists platform;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter schema platform owner to platform_owner$s$; end if; end $$;
revoke all on schema platform from public;

-- The runner records this folder here (platform/go/db); owned like the rest.
create table if not exists platform.schema_migrations (
  version text primary key, applied_at timestamptz not null default now());
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter table platform.schema_migrations owner to platform_owner$s$; end if; end $$;

-- Settings of the apps other than research: the desk's meme.* keys.
create table if not exists platform.settings (
  app        text not null check (app in ('research', 'meme')),
  key        text not null,
  value      jsonb not null,
  updated_at timestamptz not null default now(),
  updated_by text,
  unique (app, key),
  -- the research app's settings stay in public.settings
  constraint settings_not_research check (app <> 'research'),
  constraint settings_key_in_segment check (key like app || '.%')
);

-- Versioned keys (meme.rails): each change is a new version, one active.
create table if not exists platform.settings_versions (
  id         bigserial primary key,
  app        text not null check (app in ('research', 'meme')),
  key        text not null,
  version    int not null,
  value      jsonb not null,
  created_at timestamptz not null default now(),
  author     text not null,
  note       text,
  active     boolean not null default false,
  unique (app, key, version),
  constraint settings_versions_key_in_segment check (key like app || '.%')
);
create unique index if not exists settings_versions_one_active
  on platform.settings_versions (app, key) where active;

-- Every write to platform.settings, with its actor.
create table if not exists platform.settings_audit (
  id         bigserial primary key,
  at         timestamptz not null default now(),
  app        text not null check (app in ('research', 'meme')),
  key        text not null,
  old_value  jsonb,
  new_value  jsonb,
  actor      text not null,
  note       text
);
create index if not exists settings_audit_app_at on platform.settings_audit (app, at desc);

-- Every vendor call, metered per app.
create table if not exists platform.vendor_usage (
  id         bigserial primary key,
  at         timestamptz not null default now(),
  app        text not null check (app in ('research', 'meme')),
  vendor     text not null,
  endpoint   text not null,
  units      int not null default 1,
  credits    numeric(14,4),
  latency_ms int,
  status     text not null
);
create index if not exists vendor_usage_app_at on platform.vendor_usage (app, at desc);
create index if not exists vendor_usage_vendor_at on platform.vendor_usage (vendor, at desc);

-- Each app's share of a vendor's limit (Jupiter 7 of 10 a second for the desk
-- to start, set with the desk's bootstrap; no rows here).
create table if not exists platform.vendor_shares (
  vendor text not null,
  app    text not null check (app in ('research', 'meme')),
  share  numeric(10,4) not null check (share >= 0),
  primary key (vendor, app)
);

-- Event verbs of the apps other than research. The research list stays in
-- events_verb_check (0002 keeps it as it is for research rows).
create table if not exists platform.verbs (
  app  text not null check (app in ('research', 'meme')),
  verb text not null check (verb ~ '^[a-z][a-z0-9_]*$'),
  primary key (app, verb),
  constraint verbs_not_research check (app <> 'research')
);

do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter table platform.settings owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter table platform.settings_versions owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter table platform.settings_audit owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter table platform.vendor_usage owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter table platform.vendor_shares owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter table platform.verbs owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter sequence platform.settings_versions_id_seq owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter sequence platform.settings_audit_id_seq owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter sequence platform.vendor_usage_id_seq owner to platform_owner$s$; end if; end $$;

-- The kill switch is the research app's settings row kill_switch (the one
-- switch); the platform reads it for every app.
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant usage on schema public to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant select on public.settings to platform_owner$s$; end if; end $$;

-- The calling app, from the session's login role.
create or replace function platform.caller_app() returns text
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select case when session_user::text like 'meme\_%' then 'meme' else 'research' end $$;

-- One of the caller's settings, or null.
create or replace function platform.get_setting(p_key text) returns jsonb
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select s.value from platform.settings s where s.app = platform.caller_app() and s.key = p_key $$;

create or replace function platform.my_settings()
  returns table (key text, value jsonb, updated_at timestamptz, updated_by text)
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select s.key, s.value, s.updated_at, s.updated_by from platform.settings s
      where s.app = platform.caller_app() order by s.key $$;

create or replace function platform.my_settings_audit()
  returns table (id bigint, at timestamptz, key text, old_value jsonb, new_value jsonb, actor text, note text)
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select a.id, a.at, a.key, a.old_value, a.new_value, a.actor, a.note from platform.settings_audit a
      where a.app = platform.caller_app() order by a.id $$;

create or replace function platform.my_vendor_usage(p_since timestamptz default now() - interval '1 day')
  returns table (id bigint, at timestamptz, vendor text, endpoint text, units int, credits numeric,
                 latency_ms int, status text)
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select u.id, u.at, u.vendor, u.endpoint, u.units, u.credits, u.latency_ms, u.status
      from platform.vendor_usage u where u.app = platform.caller_app() and u.at >= p_since order by u.at $$;

-- The one kill switch, for every app; a missing row is off.
create or replace function platform.get_kill_switch() returns boolean
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select coalesce((select s.value = 'true'::jsonb from public.settings s where s.key = 'kill_switch'), false) $$;

-- Write a setting. An app may write only <app>.halt and
-- <app>.sources.<id>.enabled (the desk's halt and the retro's source
-- switch-off); the platform API (the research core)
-- writes any key of another app's segment. The research app's own keys are
-- never written here. Every write is audited with its actor.
create or replace function platform.set_setting(p_key text, p_value jsonb, p_actor text, p_note text default null)
  returns jsonb
  language plpgsql volatile security definer set search_path = pg_catalog, pg_temp
as $$
declare
  caller text := platform.caller_app();
  seg    text := split_part(p_key, '.', 1);
  old    jsonb;
begin
  if p_value is null then
    raise exception 'platform.set_setting: a value is required';
  end if;
  if p_actor is null or p_actor = '' then
    raise exception 'platform.set_setting: an actor is required';
  end if;
  if seg not in ('meme') then
    raise exception 'platform.set_setting: % is not in an app segment held by the platform', p_key;
  end if;
  if caller <> 'research' then
    if seg <> caller or not (p_key = caller || '.halt' or p_key ~ ('^' || caller || '\.sources\.[A-Za-z0-9_:.-]+\.enabled$')) then
      raise exception 'platform.set_setting: % may not write %', caller, p_key;
    end if;
  end if;
  select s.value into old from platform.settings s where s.app = seg and s.key = p_key for update;
  insert into platform.settings (app, key, value, updated_at, updated_by)
    values (seg, p_key, p_value, now(), p_actor)
    on conflict (app, key) do update set value = excluded.value, updated_at = excluded.updated_at,
      updated_by = excluded.updated_by;
  insert into platform.settings_audit (app, key, old_value, new_value, actor, note)
    values (seg, p_key, old, p_value, p_actor, p_note);
  return p_value;
end
$$;

do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.caller_app() owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.get_setting(text) owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.my_settings() owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.my_settings_audit() owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.my_vendor_usage(timestamptz) owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.get_kill_switch() owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.set_setting(text, jsonb, text, text) owner to platform_owner$s$; end if; end $$;

-- Execute is granted per role by each app's own migration (the desk's 0001);
-- nobody gets it by default.
revoke all on function platform.caller_app() from public;
revoke all on function platform.get_setting(text) from public;
revoke all on function platform.my_settings() from public;
revoke all on function platform.my_settings_audit() from public;
revoke all on function platform.my_vendor_usage(timestamptz) from public;
revoke all on function platform.get_kill_switch() from public;
revoke all on function platform.set_setting(text, jsonb, text, text) from public;
