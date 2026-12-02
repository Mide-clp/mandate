-- The worker's own login role: it writes its steps, claims, attacks and costs,
-- updates the session or ask it claimed, reads elsewhere, and cannot touch proposals.
do $$
begin
    if not exists (select 1 from pg_roles where rolname = 'steward_worker') then
        create role steward_worker login;
    end if;
end $$;
grant usage on schema steward to steward_worker;
grant select on all tables in schema steward to steward_worker;
revoke all on steward.proposal, steward.guard_result, steward.proposal_event from steward_worker;
grant insert on steward.tool_call, steward.claim, steward.attack, steward.ai_cost, steward.event, steward.decision to steward_worker;
grant update on steward.session, steward.ask, steward.run, steward.tool_call to steward_worker;
grant usage on all sequences in schema steward to steward_worker;
grant select on public.settings to steward_worker;
