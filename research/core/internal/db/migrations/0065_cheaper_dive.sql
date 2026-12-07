-- A deep dive at the harness's cost (7 Dec 2026, reports/ai-cost-compare).
-- The harness's Concrete dive cost $0.218 on DeepSeek Flash; Mandate's
-- averaged $0.56 on Gemini because the devil's advocate and the final
-- review ran on gemini-3.5-flash (twice the price), the final review
-- thought its way to about 11,000 output tokens, and the social and story
-- researchers ran on the same model as the rest. New active policy:
--   agent_research        (project, on-chain)   gemini-3.8-flash, then flash-lite
--   agent_research_light  (social, story)       gemini-3.1-flash-lite, then 3.8-flash
--   contrarian                                  gemini-3.8-flash, then flash-lite
--   compile (final review, thesis, asks)        gemini-3.8-flash, then 3.5-flash
-- Every other task keeps its entries. Re-runnable: does nothing once a
-- version with agent_research_light is active.
with cur as (
    select policy from model_policy_versions where active
), kept as (
    select e from cur, jsonb_array_elements(cur.policy) e
    where e->>'task' not in ('agent_research', 'agent_research_light', 'contrarian', 'compile')
), next as (
    select coalesce(jsonb_agg(e), '[]'::jsonb) || jsonb_build_array(
        jsonb_build_object('task', 'agent_research', 'entries', jsonb_build_array(
            jsonb_build_object('provider', 'google', 'model', 'gemini-3.8-flash', 'tier', 'cheap'),
            jsonb_build_object('provider', 'google', 'model', 'gemini-3.1-flash-lite', 'tier', 'cheap'))),
        jsonb_build_object('task', 'agent_research_light', 'entries', jsonb_build_array(
            jsonb_build_object('provider', 'google', 'model', 'gemini-3.1-flash-lite', 'tier', 'cheap'),
            jsonb_build_object('provider', 'google', 'model', 'gemini-3.8-flash', 'tier', 'cheap'))),
        jsonb_build_object('task', 'contrarian', 'entries', jsonb_build_array(
            jsonb_build_object('provider', 'google', 'model', 'gemini-3.8-flash', 'tier', 'cheap'),
            jsonb_build_object('provider', 'google', 'model', 'gemini-3.1-flash-lite', 'tier', 'cheap'))),
        jsonb_build_object('task', 'compile', 'entries', jsonb_build_array(
            jsonb_build_object('provider', 'google', 'model', 'gemini-3.8-flash', 'tier', 'cheap'),
            jsonb_build_object('provider', 'google', 'model', 'gemini-3.5-flash', 'tier', 'standard')))
    ) as policy from kept
), off as (
    update model_policy_versions set active = false
    where active and not exists (select 1 from model_policy_versions v, jsonb_array_elements(v.policy) e where v.active and e->>'task' = 'agent_research_light')
    returning id
)
insert into model_policy_versions (policy, active, note, author, source)
select next.policy, true, 'A deep dive at the harness''s cost: cheaper models for the attacker, the final review and the social and story researchers.', 'mandate', 'migration'
from next where exists (select 1 from off);
