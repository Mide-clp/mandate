-- Least privilege for the code worker consumer (codeworker/consumer.py).
-- The consumer runs in the same container, as the same user, as the stage
-- commands it starts, so a stage command can read whatever credential the
-- consumer holds. The role it connects as can therefore do no more than the
-- consumer needs: read codeworker_commands and update the columns of the
-- claim and the result. No insert, no delete, no other table. A forged
-- result is still re-validated by the core (the brief's sources against the
-- tool calls, the forbidden paths before any PR), and a row the core timed
-- out cannot be overwritten (the consumer's updates require status running).
--
-- Created NOLOGIN with no password, like the roles of 0019: nothing connects
-- as it until the operator gives it LOGIN and a password from the key file
-- pg_codeworker_password in the keys folder. Idempotent.
--
-- Rollback: `revoke all on codeworker_commands from research_codeworker;
-- revoke usage on schema public from research_codeworker; drop role
-- research_codeworker;`
do $$
begin
    if not exists (select 1 from pg_roles where rolname = 'research_codeworker') and (select rolsuper or rolcreaterole from pg_roles where rolname = current_user) then
        create role research_codeworker nologin;
    end if;
end
$$;

do $$ begin if exists (select 1 from pg_roles where rolname = 'research_codeworker') then execute $s$grant usage on schema public to research_codeworker$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'research_codeworker') then execute $s$grant select on codeworker_commands to research_codeworker$s$; end if; end $$;
do $$ begin if exists (select 1 from pg_roles where rolname = 'research_codeworker') then execute $s$grant update (status, started_at, worker, reply, output, agent_run_id, error, finished_at) on codeworker_commands to research_codeworker$s$; end if; end $$;
