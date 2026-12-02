create table mandate.decision (
    id          bigint generated always as identity primary key,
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

create table mandate.eval_case (
    id        bigint generated always as identity primary key,
    breach_id bigint references mandate.breach (id),
    title     text not null default '',
    moment    timestamptz not null,
    fact_ids  bigint[] not null default '{}',
    outcomes  jsonb not null default '{}',
    created_at timestamptz not null default now()
);
create table mandate.eval_run (
    id                   bigint generated always as identity primary key,
    agent_version        text not null,
    model_policy_version int not null,
    started_at           timestamptz not null default now(),
    finished_at          timestamptz
);
create table mandate.eval_reply (
    id           bigint generated always as identity primary key,
    eval_run_id  bigint not null references mandate.eval_run (id),
    eval_case_id bigint not null references mandate.eval_case (id),
    action       text not null,
    passed       boolean not null,
    detail       jsonb not null default '{}'
);
