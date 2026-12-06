-- The replacement of platform.set_setting for the desk's calibration and
-- chat settings.
--
-- What an app's role may write is unchanged (its halt and its source
-- switches), plus, for Memecoin app only:
--
--   * meme.tg.available: the sidecar's list of chats the operator may
--     approve, stored by meme-core. 0001 refused it.
--   * meme.ladder_slow_pct and meme.ladder_exits_only_pct, the budget steps
--     the weekly recalibration writes: only with actor
--     calibration, each a number from 50 to 99, and the sells only step
--     always above the slower reviews step (the stored value of the other
--     key is read under a lock). Never meme.ai_line_usd and no other budget
--     key: the line stays the operator's, raised with the meme.budget
--     confirm through the platform API.
--
-- The platform API (a research role) still writes any key of the desk's
-- segment, as before; the bounds above are for the desk's own role.
--
-- Re-runnable: create or replace keeps the owner and the grants. Rollback:
-- apply 0001's set_setting body again.

create or replace function platform.set_setting(p_key text, p_value jsonb, p_actor text, p_note text default null)
  returns jsonb
  language plpgsql volatile security definer set search_path = pg_catalog, pg_temp
as $$
declare
  caller text := platform.caller_app();
  seg    text := split_part(p_key, '.', 1);
  old    jsonb;
  other  jsonb;
  v      numeric;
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
    if seg <> caller then
      raise exception 'platform.set_setting: % may not write %', caller, p_key;
    end if;
    if p_key = caller || '.halt' or p_key ~ ('^' || caller || '\.sources\.[A-Za-z0-9_:.-]+\.enabled$') then
      null;
    elsif caller = 'meme' and p_key = 'meme.tg.available' then
      null;
    elsif caller = 'meme' and p_key in ('meme.ladder_slow_pct', 'meme.ladder_exits_only_pct') then
      if p_actor <> 'calibration' then
        raise exception 'platform.set_setting: meme may write % only as actor calibration', p_key;
      end if;
      if jsonb_typeof(p_value) <> 'number' then
        raise exception 'platform.set_setting: % must be a number', p_key;
      end if;
      v := (p_value #>> '{}')::numeric;
      if v < 50 or v > 99 then
        raise exception 'platform.set_setting: % must be from 50 to 99, not %', p_key, v;
      end if;
      perform pg_advisory_xact_lock(hashtext('platform.set_setting meme.ladder'));
      select s.value into other from platform.settings s
       where s.app = 'meme'
         and s.key = case when p_key = 'meme.ladder_slow_pct' then 'meme.ladder_exits_only_pct' else 'meme.ladder_slow_pct' end;
      if other is not null and jsonb_typeof(other) = 'number' then
        if p_key = 'meme.ladder_slow_pct' and v >= (other #>> '{}')::numeric then
          raise exception 'platform.set_setting: meme.ladder_slow_pct % must stay below meme.ladder_exits_only_pct %', v, other;
        elsif p_key = 'meme.ladder_exits_only_pct' and v <= (other #>> '{}')::numeric then
          raise exception 'platform.set_setting: meme.ladder_exits_only_pct % must stay above meme.ladder_slow_pct %', v, other;
        end if;
      end if;
    else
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

do $$ begin if exists (select 1 from pg_roles where rolname = 'platform_owner') and pg_has_role('platform_owner', 'MEMBER') then execute $s$alter function platform.set_setting(text, jsonb, text, text) owner to platform_owner$s$; end if; end $$;
revoke all on function platform.set_setting(text, jsonb, text, text) from public;
