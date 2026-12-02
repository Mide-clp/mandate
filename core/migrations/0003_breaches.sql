create table mandate.breach (
    id             bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    treasury_id    bigint not null references mandate.treasury (id),
    policy_line_id bigint not null references mandate.policy_line (id),
    check_id       bigint references mandate."check" (id),
    station        text not null default 'breached'
        check (station in ('breached', 'investigated', 'sized', 'guarded', 'proposed', 'signed', 'executed', 'checked_again')),
    status         text not null default 'running'
        check (status in ('running', 'waiting_gate', 'budget_exhausted', 'done', 'failed', 'rejected')),
    exit           text check (exit in ('declined', 'escalated', 'held', 'not_filed', 'rejected', 'expired', 'failed', 'skipped')),
    state          jsonb not null default '{}',
    budget_usd     numeric not null default 0,
    spent_usd      numeric not null default 0,
    opened_at      timestamptz not null default now(),
    closed_at      timestamptz
);
create unique index breach_one_open on mandate.breach (policy_line_id) where closed_at is null;

create table mandate.station_run (
    id          bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    breach_id   bigint not null references mandate.breach (id),
    station     text not null,
    attempt     int not null default 1,
    status      text not null check (status in ('pending', 'running', 'waiting', 'done', 'failed', 'skipped', 'interrupted')),
    checkpoint  jsonb not null default '{}',
    started_at  timestamptz,
    heartbeat_at timestamptz,
    finished_at timestamptz,
    error       text,
    unique (breach_id, station, attempt)
);

create table mandate.gate (
    id           bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    breach_id    bigint not null references mandate.breach (id),
    run_id       bigint,
    kind         text not null check (kind in ('approve', 'topup')),
    status       text not null check (status in ('open', 'approved', 'rejected', 'expired')),
    estimate_usd numeric not null,
    limit_usd    numeric not null,
    basis        text not null default '',
    decided_by   text,
    decided_at   timestamptz,
    created_at   timestamptz not null default now()
);

create table mandate.run (
    id                   bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    breach_id            bigint references mandate.breach (id),
    treasury_id          bigint not null references mandate.treasury (id),
    policy_line_id       bigint not null references mandate.policy_line (id),
    check_id             bigint references mandate."check" (id),
    status               text not null check (status in ('queued', 'waiting', 'running', 'done', 'failed', 'held')),
    waiting_for          text check (waiting_for in ('you', 'budget', 'key')),
    decision             text check (decision in ('propose', 'decline', 'escalate')),
    model_policy_version int not null default 1,
    agent_version        text not null default '',
    attempt              int not null default 1,
    started_at           timestamptz,
    finished_at          timestamptz,
    cost_usd             numeric not null default 0,
    memo                 jsonb,
    number_check         jsonb,
    score                jsonb,
    chosen_plan_id       bigint,
    error                text,
    created_at           timestamptz not null default now()
);

create table mandate.session (
    id           bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    run_id       bigint not null references mandate.run (id),
    role         text not null check (role in ('market', 'token', 'challenger', 'memo')),
    status       text not null check (status in ('pending', 'running', 'done', 'failed', 'interrupted')),
    model        text not null default '',
    turns        int not null default 0,
    max_turns    int not null default 0,
    wall_seconds int not null default 0,
    budget_usd   numeric not null default 0,
    cost_usd     numeric not null default 0,
    output       jsonb,
    claimed_at   timestamptz,
    heartbeat_at timestamptz,
    started_at   timestamptz,
    finished_at  timestamptz,
    error        text,
    unique (run_id, role)
);

create table mandate.tool_call (
    id             bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    run_id         bigint references mandate.run (id),
    session_id     bigint references mandate.session (id),
    ask_id         bigint,
    seq            int not null,
    tool           text not null,
    input          jsonb not null default '{}',
    ok             boolean,
    refused_reason text,
    result_excerpt text not null default '',
    fact_ids       bigint[] not null default '{}',
    started_at     timestamptz not null default now(),
    ms             int
);
create index tool_call_session on mandate.tool_call (session_id, seq);

create table mandate.claim (
    id         bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    run_id     bigint not null references mandate.run (id),
    session_id bigint references mandate.session (id),
    text       text not null,
    kind       text not null check (kind in ('price', 'depth', 'holders', 'flow', 'context')),
    supports   boolean not null,
    fact_ids   bigint[] not null default '{}',
    as_of      timestamptz,
    status     text not null check (status in ('kept', 'dropped_unknown_fact'))
);

create table mandate.attack (
    id       bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    run_id   bigint not null references mandate.run (id),
    claim_id bigint not null references mandate.claim (id),
    verdict  text not null check (verdict in ('refuted', 'weakened', 'unverifiable')),
    reason   text not null,
    fact_ids bigint[] not null default '{}'
);

create table mandate.plan (
    id               bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    run_id           bigint references mandate.run (id),
    breach_id        bigint references mandate.breach (id),
    label            text not null default '',
    kind             text not null check (kind in ('swap', 'transfer')),
    sell_mint        text not null,
    sell_symbol      text not null default '',
    buy_mint         text not null,
    buy_symbol       text not null default '',
    sell_amount      numeric not null,
    sell_usd         numeric not null default 0,
    expected_out     numeric not null default 0,
    pool             text not null default '',
    pool_share       numeric not null default 0,
    volume_share     numeric not null default 0,
    price_impact_pct numeric not null default 0,
    step             int not null default 1,
    steps            int not null default 1,
    restores_line    boolean not null default false,
    reading_after    numeric,
    within_caps      boolean not null default true,
    refused_reason   text,
    fact_ids         bigint[] not null default '{}',
    created_at       timestamptz not null default now()
);
