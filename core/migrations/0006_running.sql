create table steward.control_event (
    id    bigint generated always as identity primary key,
    part  text not null check (part in ('watch', 'investigate', 'propose', 'everything', 'approval')),
    value text not null,
    by    text not null,
    at    timestamptz not null default now()
);

create table steward.model_policy (
    version    int primary key,
    body       jsonb not null,
    active     boolean not null default false,
    created_by text not null default 'operator',
    created_at timestamptz not null default now()
);
create unique index model_policy_one_active on steward.model_policy (active) where active;

create table steward.ai_cost (
    id         bigint generated always as identity primary key,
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
create index ai_cost_at on steward.ai_cost (at);

create table steward.event (
    id       bigint generated always as identity primary key,
    kind     text not null,
    ref      text not null default '',
    sentence text not null,
    at       timestamptz not null default now()
);

create table steward.message_state (
    key      text primary key,
    state    text not null,
    fired_at timestamptz
);

create table steward.delivery (
    id         bigint generated always as identity primary key,
    event_kind text not null,
    ref_id     text not null default '',
    channel    text not null default 'telegram',
    ok         boolean not null,
    status     int not null default 0,
    error      text,
    text       text not null default '',
    attempts   int not null default 1,
    at         timestamptz not null default now()
);

create table steward.ask (
    id           bigint generated always as identity primary key,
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

create table steward.coingecko_usage (
    id          bigint generated always as identity primary key,
    plan        text,
    rate_limit  int,
    used_month  bigint,
    left_month  bigint,
    response_hash text,
    at          timestamptz not null default now()
);
