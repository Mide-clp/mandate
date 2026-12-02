-- The worker's own login role: it writes its steps, claims, attacks and costs,
-- updates the session or ask it claimed, reads elsewhere, and cannot touch proposals.
do $$
begin
    if not exists (select 1 from pg_roles where rolname = 'mandate_worker') then
        create role mandate_worker login;
    end if;
end $$;
grant usage on schema mandate to mandate_worker;
grant select on all tables in schema mandate to mandate_worker;
revoke all on mandate.proposal, mandate.guard_result, mandate.proposal_event from mandate_worker;
grant insert on mandate.tool_call, mandate.claim, mandate.attack, mandate.ai_cost, mandate.event, mandate.decision to mandate_worker;
grant update on mandate.session, mandate.ask, mandate.run, mandate.tool_call to mandate_worker;
grant usage on all sequences in schema mandate to mandate_worker;
grant select on public.settings to mandate_worker;
