-- A daily AI budget per stage. With one daily cap, deep dives can spend it
-- all early in the day and leave cheap scout jobs unable to run. A cheap
-- stage must never be starved by an expensive one.
--
-- Each stage that spends on AI gets its own daily budget, a settings row
-- budget_<stage> holding {usd, by, at, note}, with its history in
-- settings_audit (area "stage_budget"). The stages are scout, research and
-- portfolio (the keys of core/internal/controls); find, screen and verdict
-- are code with no AI and have none. A future stage (themes) gets its row
-- the same way, by key.
--
-- Spend per stage today is the cost_ledger rows whose job is of one of the
-- stage's job kinds, on the same budget day as the daily cap:
--
--   scout      scout
--   research   research, research_single, synthesis
--   portfolio  fact_pack, predicate_check, thesis_build, book_review
--
-- The rules (the worker enforces them before every claim; the core shows
-- them in Controls and the queue):
--
--   1. A stage whose spend today reached its own budget claims nothing more
--      today, like a paused stage; the others keep flowing.
--   2. The daily cap (budgets.daily_usd) stays the ceiling. It counts each
--      stage's spend only up to that stage's own budget, so a stage that ran
--      over (a deep dive already running may finish) never uses another
--      stage's allowance; spend outside the stages counts in full.
--   3. A new deep dive starts only while the research budget has what one
--      usually costs left (the median of recent finished deep dives, else
--      the per case cap, and never more than the whole research budget);
--      research_single and synthesis need one session's cap left.
--   4. Stage budgets summing above the daily cap are allowed; Controls warns,
--      and the daily cap wins.
--   5. At a stage's budget, at_cap 'wait' waits for the next budget day;
--      'stop' pauses that stage (pause_<stage>, by Mandate) and tells you.
--
-- Defaults, chosen so total spend does not rise: scout $0.10 and portfolio
-- $0.20, research the daily cap less those ($1.70 of a $2.00 cap). A daily
-- cap under $0.50 is split 5%, 10% and 85% instead, so research always has a
-- budget and the three sum to the cap. A missing daily cap reads as the
-- core's default ($20). Rows already present are left alone.
--
-- Re-runnable. Rollback: delete the budget_* settings rows (every stage then
-- reads as having no budget of its own, and only the daily cap applies).

with cap as (
    select coalesce((select daily_usd from budgets where id = 1), 20)::numeric as d
), split (stage, usd) as (
    select 'scout', case when d >= 0.5 then 0.10 else round(d * 0.05, 4) end from cap
    union all
    select 'portfolio', case when d >= 0.5 then 0.20 else round(d * 0.10, 4) end from cap
    union all
    select 'research', case when d >= 0.5 then d - 0.30 else d - round(d * 0.05, 4) - round(d * 0.10, 4) end from cap
), added as (
    insert into settings (key, value)
    select 'budget_' || stage, jsonb_build_object('usd', usd, 'by', 'mandate', 'at', now(),
           'note', 'Set by migration 0033 from the daily cap, without raising it.')
    from split
    on conflict (key) do nothing
    returning key, value
)
insert into settings_audit (area, key, old_value, new_value, actor, reason)
select 'stage_budget', key, null, value, 'mandate', 'Migration 0033: a daily budget per stage, within the daily cap'
from added;

-- The worker pauses a stage at its budget when at_cap is "stop and tell me",
-- with its history row like a pause from Controls; grant by name when the
-- 0019 roles exist.
do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select, insert on public.settings_audit to research_worker;
        grant usage, select on sequence public.settings_audit_id_seq to research_worker;
    end if;
end
$$;
