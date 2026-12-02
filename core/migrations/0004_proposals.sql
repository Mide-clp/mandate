create table mandate.proposal (
    id                 bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    run_id             bigint references mandate.run (id),
    plan_id            bigint references mandate.plan (id),
    treasury_id        bigint not null references mandate.treasury (id),
    breach_id          bigint references mandate.breach (id),
    status             text not null check (status in ('drafted', 'guard_failed', 'held', 'not_filed', 'filed', 'approved', 'rejected', 'executed', 'cancelled', 'expired', 'failed')),
    not_filed_reason   text,
    title              text not null default '',
    reason             text not null check (char_length(reason) between 1 and 600),
    if_ignored         text not null default '',
    evidence           bigint[] not null check (cardinality(evidence) > 0),
    inner_message      bytea,
    inner_hash         text,
    outer_tx           bytea,
    transaction_index  bigint,
    squads_transaction text,
    squads_proposal    text,
    signature          text,
    approvals          int not null default 0,
    rejections         int not null default 0,
    executed_signature text,
    outcome            jsonb,
    expires_at         timestamptz not null,
    filed_at           timestamptz,
    created_at         timestamptz not null default now(),
    updated_at         timestamptz not null default now()
);
create unique index proposal_one_open_per_breach on mandate.proposal (breach_id)
    where status in ('drafted', 'filed', 'approved');

create table mandate.guard_result (
    id          bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    proposal_id bigint not null references mandate.proposal (id),
    step        text not null check (step in ('inner_inspection', 'simulation', 'price_check', 'outer_inspection')),
    ok          boolean not null,
    reason      text,
    sentence    text not null default '',
    detail      jsonb not null default '{}',
    fact_ids    bigint[] not null default '{}',
    at          timestamptz not null default now()
);

create table mandate.proposal_event (
    id          bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    proposal_id bigint not null references mandate.proposal (id),
    kind        text not null,
    actor       text not null check (actor in ('agent', 'signer', 'operator', 'system')),
    detail      jsonb not null default '{}',
    at          timestamptz not null default now()
);
