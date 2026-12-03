-- F42 Replayed cases: what the agent is shown for a case (input, nothing
-- dated after the moment) and the hidden score, kept beside the outcomes.
alter table mandate.eval_case add column if not exists input jsonb;
alter table mandate.eval_case add column if not exists score jsonb;

-- Each case of a run waits here until the worker claims and answers it.
create table if not exists mandate.eval_queue (
    team_id      bigint not null references mandate.team (id) on delete cascade,
    eval_run_id  bigint not null references mandate.eval_run (id) on delete cascade,
    eval_case_id bigint not null references mandate.eval_case (id) on delete cascade,
    claimed_at   timestamptz,
    primary key (eval_run_id, eval_case_id)
);

grant select, update on mandate.eval_queue, mandate.eval_run to mandate_worker;
grant insert on mandate.eval_reply to mandate_worker;
