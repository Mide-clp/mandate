create table mandate.decision (
    id          bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    breach_id   bigint,
    run_id      bigint,
    proposal_id bigint,
    ask_id      bigint,
    kind        text not null check (kind in ('investigated', 'proposed', 'declined', 'escalated', 'held', 'waited_for_you', 'skipped', 'not_filed', 'approved_spend')),
    sentence    text not null,
    detail      jsonb not null default '{}',
    at          timestamptz not null default now()
);

create table mandate.grade (
    id               bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    run_id           bigint not null references mandate.run (id),
    horizon_days     int not null check (horizon_days in (7, 30)),
    due_on           date not null,
    status           text not null check (status in ('due', 'graded', 'no_price')),
    reading_then     numeric,
    inside_limit     boolean,
    token_change_pct numeric,
    fact_ids         bigint[] not null default '{}',
    graded_at        timestamptz,
    unique (run_id, horizon_days)
);

-- F42 Replayed cases: past moments built from CoinGecko price history, the
-- facts as they stood then, the outcome hidden from the agent.
create table mandate.eval_case (
    id                bigint generated always as identity primary key,
    team_id           bigint not null references mandate.team (id) on delete cascade,
    mint              text not null,
    symbol            text not null default '',
    title             text not null default '',
    moment            timestamptz not null,
    line              jsonb not null,
    fact_ids          bigint[] not null default '{}',
    plan              jsonb,
    outcomes          jsonb not null default '[]',
    limits            text[] not null default '{}',
    hidden_after_days int not null default 30,
    created_at        timestamptz not null default now(),
    unique (team_id, mint, moment, line)
);
create table mandate.eval_run (
    id                   bigint generated always as identity primary key,
    team_id              bigint not null references mandate.team (id) on delete cascade,
    agent_version        text not null,
    model_policy_version int not null,
    status               text not null default 'running' check (status in ('running', 'done', 'failed')),
    cost_usd             numeric not null default 0,
    started_at           timestamptz not null default now(),
    finished_at          timestamptz
);
create table mandate.eval_reply (
    id           bigint generated always as identity primary key,
    team_id      bigint not null references mandate.team (id) on delete cascade,
    eval_run_id  bigint not null references mandate.eval_run (id) on delete cascade,
    eval_case_id bigint not null references mandate.eval_case (id) on delete cascade,
    action       text not null check (action in ('propose', 'decline', 'escalate')),
    passed       boolean not null,
    reason       text not null default '',
    detail       jsonb not null default '{}',
    unique (eval_run_id, eval_case_id)
);
