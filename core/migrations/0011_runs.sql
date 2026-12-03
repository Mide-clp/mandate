-- Investigations for many teams: tool calls made for a vault review name
-- it; each run records the measure inputs its plans were sized from; the
-- claim order round-robins teams by when each last had a run claimed.
alter table mandate.tool_call add column if not exists review_id bigint;
alter table mandate.run add column if not exists sized_from_check bigint references mandate."check" (id);
alter table mandate.run add column if not exists claimed_at timestamptz;
alter table mandate.run add column if not exists memo_attempts int not null default 0;
alter table mandate.plan add column if not exists expected_out_usd numeric not null default 0;
alter table mandate.plan add column if not exists sentence text not null default '';
create index if not exists run_team_status on mandate.run (team_id, status);
create index if not exists tool_call_run on mandate.tool_call (run_id);
create unique index if not exists run_one_per_breach on mandate.run (breach_id) where status in ('queued', 'waiting', 'running');
grant insert on mandate.plan to mandate_worker;
