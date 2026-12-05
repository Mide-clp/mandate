-- The shared tables stay in
-- public and gain app in place, default 'research', so every research insert
-- (including insert ... on conflict) keeps working untouched. Then the write
-- functions through which another app's roles put their own rows into those
-- tables and read their own back; the app is stamped from the calling role.
--
-- The events verb check: research rows are held to the research list exactly
-- as 0040 left it; another app's rows must carry a verb registered for that
-- app in platform.verbs, checked by a trigger that never fires for research
-- rows (so a restore loads events before platform.verbs without a problem).
-- A research migration that changes the verb list must keep the
-- "app <> 'research' or" clause.
--
-- Adding a column with a constant default rewrites nothing on Postgres 16;
-- the app checks scan each table once. Re-runnable. Rollback:
--   drop function platform.record_cost(jsonb), platform.emit(text, text, text, text, jsonb, text),
--     platform.notify(text, text, text, text, text, text, text, text, jsonb), platform.my_costs(date),
--     platform.events_verb_registered() cascade;
--   alter table events drop constraint events_verb_check; then add the 0040 constraint back;
--   alter table cost_ledger drop column app; (and events, notifications, alert_rules)

alter table public.cost_ledger add column if not exists app text not null default 'research' check (app in ('research', 'meme'));
alter table public.events add column if not exists app text not null default 'research' check (app in ('research', 'meme'));
alter table public.notifications add column if not exists app text not null default 'research' check (app in ('research', 'meme'));
alter table public.alert_rules add column if not exists app text not null default 'research' check (app in ('research', 'meme'));

-- The research list is 0040's, unchanged.
alter table public.events drop constraint if exists events_verb_check;
alter table public.events add constraint events_verb_check check (verb is null or app <> 'research' or verb in (
    'sighted', 'passed_gate', 'failed_gate', 'scouted', 'started', 'finished', 'attacked', 'synthesised',
    'promoted', 'vetoed', 'cooled_down', 'released', 'retried', 'errored', 'cancelled', 'topped_up',
    'stopped', 'resumed',
    'gated', 'approved', 'rejected', 'proposed', 'paused', 'opened_pr',
    'reordered',
    'interrupted',
    'switched'
));

create or replace function platform.events_verb_registered() returns trigger
  language plpgsql security definer set search_path = pg_catalog, pg_temp
as $$
begin
  if new.verb is not null and not exists (select 1 from platform.verbs v where v.app = new.app and v.verb = new.verb) then
    raise exception 'event verb % is not registered for app % (platform.verbs)', new.verb, new.app
      using errcode = 'check_violation';
  end if;
  return new;
end
$$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.events_verb_registered() owner to platform_owner$s$; end if; end $$;
revoke all on function platform.events_verb_registered() from public;
drop trigger if exists events_verb_registered on public.events;
create trigger events_verb_registered before insert or update of verb, app on public.events
  for each row when (new.app <> 'research') execute function platform.events_verb_registered();

-- What the write and read functions need, as their owner.
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant select, insert on public.cost_ledger to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant usage on sequence public.cost_ledger_id_seq to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant select, insert on public.events to platform_owner$s$; end if; end $$;  -- select for insert ... returning seq
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant usage on sequence public.events_seq_seq to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant select, insert, update on public.notifications to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') then execute $s$grant usage on sequence public.notifications_seq_seq to platform_owner$s$; end if; end $$;

-- A ledger row for the calling app. p_row carries the cost_ledger columns by
-- name (kind, provider, model, called_at, usage_raw, the token counts, the
-- costs, unpriced_reason, ...); the research links (run, bundle, subject) are
-- never set for another app. Returns the row's id.
create or replace function platform.record_cost(p_row jsonb) returns bigint
  language plpgsql volatile security definer set search_path = pg_catalog, pg_temp
as $$
declare
  caller text := platform.caller_app();
  new_id bigint;
begin
  if caller = 'research' then
    raise exception 'platform.record_cost is for the other apps; the research app writes its ledger directly';
  end if;
  insert into public.cost_ledger (app, job_id, kind, provider, model, called_at, turn, request_id, usage_raw,
      uncached_input, cache_write_5m, cache_write_1h, cache_read, output, thoughts, web_searches, rate_tier,
      price_table_version, cost_uncached_input, cost_cache_write, cost_cache_read, cost_output, cost_tools,
      cost_usd, unpriced_reason, estimated_usd)
    values (caller, (p_row->>'job_id')::uuid, p_row->>'kind', p_row->>'provider', p_row->>'model',
      coalesce((p_row->>'called_at')::timestamptz, now()), coalesce((p_row->>'turn')::int, 1), p_row->>'request_id',
      coalesce(p_row->'usage_raw', '{}'::jsonb),
      (p_row->>'uncached_input')::bigint, (p_row->>'cache_write_5m')::bigint, (p_row->>'cache_write_1h')::bigint,
      (p_row->>'cache_read')::bigint, (p_row->>'output')::bigint, (p_row->>'thoughts')::bigint,
      (p_row->>'web_searches')::int, p_row->>'rate_tier', p_row->>'price_table_version',
      (p_row->>'cost_uncached_input')::numeric, (p_row->>'cost_cache_write')::numeric,
      (p_row->>'cost_cache_read')::numeric, (p_row->>'cost_output')::numeric, (p_row->>'cost_tools')::numeric,
      (p_row->>'cost_usd')::numeric, p_row->>'unpriced_reason', (p_row->>'estimated_usd')::numeric)
    returning id into new_id;
  return new_id;
end
$$;

-- An event of the calling app; its verb must be registered for the app.
create or replace function platform.emit(p_verb text, p_topic text, p_entity text, p_entity_id text,
    p_payload jsonb default '{}'::jsonb, p_actor text default 'mandate') returns bigint
  language plpgsql volatile security definer set search_path = pg_catalog, pg_temp
as $$
declare
  caller text := platform.caller_app();
  new_seq bigint;
begin
  if caller = 'research' then
    raise exception 'platform.emit is for the other apps; the research app writes its events directly';
  end if;
  insert into public.events (app, topic, entity, entity_id, payload, actor, verb)
    values (caller, p_topic, p_entity, p_entity_id, coalesce(p_payload, '{}'::jsonb), coalesce(p_actor, 'mandate'), p_verb)
    returning seq into new_seq;
  return new_seq;
end
$$;

-- A notification of the calling app. Its dedupe key is prefixed with the app
-- so two apps never fold into one open notification; a repeat while open
-- counts up. The kind must be one notifications_kind_check allows.
create or replace function platform.notify(p_kind text, p_severity text, p_title text, p_body text,
    p_dedupe_key text, p_href text default null, p_entity text default null, p_entity_id text default null,
    p_payload jsonb default '{}'::jsonb) returns uuid
  language plpgsql volatile security definer set search_path = pg_catalog, pg_temp
as $$
declare
  caller text := platform.caller_app();
  new_id uuid;
begin
  if caller = 'research' then
    raise exception 'platform.notify is for the other apps; the research app writes its notifications directly';
  end if;
  insert into public.notifications (app, kind, severity, title, body, href, entity, entity_id, dedupe_key, payload)
    values (caller, p_kind, p_severity, p_title, coalesce(p_body, ''), p_href, p_entity, p_entity_id,
      caller || ':' || p_dedupe_key, coalesce(p_payload, '{}'::jsonb))
    on conflict (dedupe_key) where acted_at is null and resolved_at is null
    do update set count = public.notifications.count + 1, last_at = now(), title = excluded.title,
      body = excluded.body, payload = excluded.payload
    returning id into new_id;
  return new_id;
end
$$;

-- The calling app's own ledger rows since a UTC day.
create or replace function platform.my_costs(p_since date default (now() at time zone 'UTC')::date)
  returns table (id bigint, called_at timestamptz, day_utc date, kind text, provider text, model text,
                 cost_usd numeric, estimated_usd numeric, unpriced_reason text, job_id uuid)
  language sql stable security definer set search_path = pg_catalog, pg_temp
as $$ select c.id, c.called_at, c.day_utc, c.kind, c.provider, c.model, c.cost_usd, c.estimated_usd,
             c.unpriced_reason, c.job_id
      from public.cost_ledger c where c.app = platform.caller_app() and c.day_utc >= p_since order by c.id $$;

do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.record_cost(jsonb) owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.emit(text, text, text, text, jsonb, text) owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.notify(text, text, text, text, text, text, text, text, jsonb) owner to platform_owner$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.my_costs(date) owner to platform_owner$s$; end if; end $$;
revoke all on function platform.record_cost(jsonb) from public;
revoke all on function platform.emit(text, text, text, text, jsonb, text) from public;
revoke all on function platform.notify(text, text, text, text, text, text, text, text, jsonb) from public;
revoke all on function platform.my_costs(date) from public;
