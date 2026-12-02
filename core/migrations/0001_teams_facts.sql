-- Teams (PRODUCT-PRINCIPLES): every row a team creates carries team_id and
-- every query is scoped to it. A team exists because a wallet that is a member
-- of its Squads multisig signed in and registered it.
create table mandate.team (
    id           bigint generated always as identity primary key,
    name         text not null,
    multisig     text not null unique,
    vault_index  int not null default 0,
    status       text not null default 'active' check (status in ('active', 'suspended', 'deleted')),
    is_demo      boolean not null default false,
    created_by   text not null,
    created_at   timestamptz not null default now(),
    deleted_at   timestamptz
);

create table mandate.team_member (
    team_id     bigint not null references mandate.team (id) on delete cascade,
    wallet      text not null,
    permissions text[] not null default '{}',
    verified_at timestamptz not null default now(),
    primary key (team_id, wallet)
);
create index team_member_wallet on mandate.team_member (wallet);

-- Sign in with a Solana wallet: a one-use nonce, then a session whose id is
-- stored only as a hash.
create table mandate.sign_nonce (
    nonce      text primary key,
    wallet     text not null,
    message    text not null,
    expires_at timestamptz not null,
    used_at    timestamptz
);

create table mandate.wallet_session (
    id_hash      bytea primary key,
    wallet       text not null,
    team_id      bigint references mandate.team (id) on delete cascade,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null,
    last_used_at timestamptz not null default now(),
    user_agent   text not null default ''
);
create index wallet_session_expires on mandate.wallet_session (expires_at);

-- Each team's propose-only agent key, encrypted at rest under a key derived
-- from the service master key. Only the public address is ever shown.
create table mandate.agent_key (
    team_id    bigint primary key references mandate.team (id) on delete cascade,
    pubkey     text not null unique,
    sealed     bytea not null,
    key_id     text not null,
    source     text not null check (source in ('generated', 'uploaded', 'demo')),
    created_at timestamptz not null default now()
);

-- Per-team switches and amounts: pause_watch, pause_investigate,
-- pause_propose, kill_switch, approval, daily_ai_usd, max_proposals_per_day.
create table mandate.team_setting (
    team_id    bigint not null references mandate.team (id) on delete cascade,
    key        text not null,
    value      jsonb not null,
    updated_by text not null default 'system',
    updated_at timestamptz not null default now(),
    primary key (team_id, key)
);

-- Fair use: what each team used each day of the shared keys.
create table mandate.team_usage (
    team_id   bigint not null references mandate.team (id) on delete cascade,
    day       date not null,
    cg_calls  int not null default 0,
    ai_usd    numeric not null default 0,
    rpc_calls int not null default 0,
    primary key (team_id, day)
);

create table mandate.response (
    hash       text primary key,
    source     text not null check (source in ('coingecko', 'solana_rpc', 'jupiter')),
    url        text not null,
    status     int not null,
    fetched_at timestamptz not null,
    bytes      int not null,
    path       text not null,
    endpoint   text not null default '',
    body       bytea,
    recorded   boolean not null default false
);
create index response_fetched on mandate.response (fetched_at desc);

create table mandate.fact (
    id            bigint generated always as identity primary key,
    name          text not null,
    label         text not null default '',
    subject       text not null,
    subject_label text not null default '',
    value         numeric,
    text_value    text,
    unit          text not null default '',
    as_of         timestamptz not null,
    response_hash text references mandate.response (hash),
    json_path     text,
    derived_from  bigint[],
    formula       text,
    worked        text,
    display       text not null default '',
    source        text not null default 'coingecko'
        check (source in ('coingecko', 'solana_rpc', 'jupiter', 'derived', 'declared')),
    slot          bigint,
    team_id       bigint references mandate.team (id) on delete cascade,
    check_id      bigint,
    run_id        bigint,
    created_at    timestamptz not null default now()
);
create index fact_run on mandate.fact (run_id);
create index fact_check on mandate.fact (check_id);
create index fact_subject on mandate.fact (subject, name, as_of desc);
