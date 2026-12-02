create table mandate.control_event (
    id    bigint generated always as identity primary key,
    team_id bigint references mandate.team (id) on delete cascade,
    part  text not null check (part in ('watch', 'investigate', 'propose', 'everything', 'approval')),
    value text not null,
    by    text not null,
    at    timestamptz not null default now()
);

create table mandate.model_policy (
    version    int primary key,
    body       jsonb not null,
    active     boolean not null default false,
    created_by text not null default 'operator',
    created_at timestamptz not null default now()
);
create unique index model_policy_one_active on mandate.model_policy (active) where active;

create table mandate.ai_cost (
    id         bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    run_id     bigint,
    session_id bigint,
    ask_id     bigint,
    role       text not null,
    model      text not null,
    tokens_in  int not null default 0,
    tokens_out int not null default 0,
    usd        numeric not null default 0,
    at         timestamptz not null default now()
);
create index ai_cost_at on mandate.ai_cost (at);

create table mandate.event (
    id       bigint generated always as identity primary key,
    team_id bigint references mandate.team (id) on delete cascade,
    kind     text not null,
    ref      text not null default '',
    sentence text not null,
    at       timestamptz not null default now()
);

create table mandate.message_state (
    team_id  bigint not null references mandate.team (id) on delete cascade,
    key      text not null,
    state    text not null,
    fired_at timestamptz,
    primary key (team_id, key)
);

-- In-app messages (F31; Telegram is dropped): one per change of state,
-- the same sentence as Decisions and Activity.
create table mandate.message (
    id       bigint generated always as identity primary key,
    team_id  bigint not null references mandate.team (id) on delete cascade,
    kind     text not null,
    ref      text not null default '',
    sentence text not null,
    link     text not null default '',
    read_at  timestamptz,
    at       timestamptz not null default now()
);
create index message_team on mandate.message (team_id, at desc);

create table mandate.ask (
    id           bigint generated always as identity primary key,
    team_id bigint not null references mandate.team (id) on delete cascade,
    mint         text not null,
    symbol       text not null default '',
    question     text not null,
    status       text not null check (status in ('quoted', 'queued', 'running', 'done', 'failed', 'refused')),
    quote_usd    numeric not null default 0,
    cost_usd     numeric not null default 0,
    answer       jsonb,
    number_check jsonb,
    refused_reason text,
    asked_by     text not null default 'operator',
    created_at   timestamptz not null default now(),
    finished_at  timestamptz
);

create table mandate.coingecko_usage (
    id          bigint generated always as identity primary key,
    team_id bigint references mandate.team (id) on delete cascade,
    plan        text,
    rate_limit  int,
    used_month  bigint,
    left_month  bigint,
    response_hash text,
    at          timestamptz not null default now()
);
