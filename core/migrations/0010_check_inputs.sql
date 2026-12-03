-- What the measures read at each check (holdings, pools, history, safety),
-- kept so a clause can be previewed and a policy drafted against the latest
-- check without calling CoinGecko again.
alter table mandate."check" add column if not exists inputs jsonb;

-- AI cost rows from the reviewer, drafter and case replier name what they
-- were for (the worker sends these ids).
alter table mandate.ai_cost add column if not exists review_id bigint;
alter table mandate.ai_cost add column if not exists draft_id bigint;
alter table mandate.ai_cost add column if not exists case_run_id bigint;
alter table mandate.ai_cost add column if not exists case_id bigint;
create index if not exists ai_cost_team_at on mandate.ai_cost (team_id, at);
