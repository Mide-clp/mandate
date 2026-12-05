-- Least privilege: a role for the core and a role for the worker, with
-- table grants. This migration only creates the roles (NOLOGIN, no password)
-- and their grants; nothing connects as them until each role is given LOGIN
-- and a password from a key file. Until then the core and the worker connect
-- as the owner.
--
-- research_core: read and write every table, no DDL. Migrations keep running
-- as the owner through MIGRATE_DATABASE_URL. Default privileges carry the
-- grants to every table a later migration creates.
--
-- research_worker: only the tables and verbs its SQL uses (grep of
-- worker/worker, 11 Oct 2026). A later migration that gives the worker a new
-- table must grant it the same way, by name; there are no default grants for
-- the worker. No delete anywhere: the worker deletes nothing.
--
-- Idempotent: safe to run again. Rollback: revoke the grants and drop the
-- two roles.
do $$
begin
    if not exists (select 1 from pg_roles where rolname = 'research_core') and (select rolsuper or rolcreaterole from pg_roles where rolname = current_user) then
        create role research_core nologin;
    end if;
    if not exists (select 1 from pg_roles where rolname = 'research_worker') and (select rolsuper or rolcreaterole from pg_roles where rolname = current_user) then
        create role research_worker nologin;
    end if;
end
$$;

do $$ begin if exists (select 1 from pg_roles where rolname = 'research_core') and exists (select 1 from pg_roles where rolname = 'research_worker') then execute $s$grant usage on schema public to research_core, research_worker$s$; end if; end $$;

do $$ begin if exists (select 1 from pg_roles where rolname = 'research_core') then execute $s$grant select, insert, update, delete on all tables in schema public to research_core$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'research_core') then execute $s$grant usage, select, update on all sequences in schema public to research_core$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'research_core') then execute $s$alter default privileges in schema public grant select, insert, update, delete on tables to research_core$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'research_core') then execute $s$alter default privileges in schema public grant usage, select, update on sequences to research_core$s$; end if; end $$;

do $$
declare
    -- table => privileges the worker's SQL needs (select also covers RETURNING)
    want constant jsonb := '{
        "agent_defaults":        "select, insert, update",
        "book_reviews":          "select, insert",
        "budgets":               "select, insert, update",
        "candidates":            "select, update",
        "connection_status":     "select, insert, update",
        "contrarian_attacks":    "select, insert",
        "cost_ledger":           "select, insert",
        "events":                "select, insert",
        "evidence":              "select, insert",
        "fact_pack_runs":        "select, insert",
        "jobs":                  "select, insert, update",
        "loop_runs":             "select, insert, update",
        "model_policy_versions": "select",
        "model_prices":          "select",
        "portfolio_positions":   "select",
        "portfolios":            "select",
        "position_log":          "select",
        "position_note":         "select",
        "price_history":         "select",
        "provider_settings":     "select",
        "provider_status":       "select, insert, update",
        "reports":               "select, insert",
        "run_bundles":           "select, insert, update",
        "runs":                  "select, insert, update",
        "settings":              "select, insert, update",
        "snapshots":             "select, insert",
        "subject_facts":         "select, insert, update",
        "subjects":              "select, insert, update",
        "thesis":                "select, insert, update",
        "thesis_event":          "select, insert",
        "thesis_predicate":      "select, insert, update",
        "tool_calls":            "select, insert",
        "watchlist_items":       "select"
    }';
    t text;
    privs text;
    seq text;
begin
    if not exists (select 1 from pg_roles where rolname = 'research_worker') then
        return;
    end if;
    for t, privs in select key, value #>> '{}' from jsonb_each(want) loop
        if to_regclass('public.' || t) is null then
            raise notice 'roles: table % not found, skipped', t;
            continue;
        end if;
        execute format('grant %s on public.%I to research_worker', privs, t);
        if privs like '%insert%' then
            for seq in
                select pg_get_serial_sequence('public.' || quote_ident(t), a.attname)
                from pg_attribute a
                where a.attrelid = ('public.' || quote_ident(t))::regclass and a.attnum > 0 and not a.attisdropped
                  and pg_get_serial_sequence('public.' || quote_ident(t), a.attname) is not null
            loop
                execute format('grant usage, select on sequence %s to research_worker', seq);
            end loop;
        end if;
    end loop;
end
$$;
