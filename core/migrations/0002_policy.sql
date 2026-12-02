create table steward.treasury (
    id                bigint generated always as identity primary key,
    name              text not null,
    multisig          text not null,
    vault_index       int not null default 0,
    vault             text not null default '',
    threshold         int not null default 0,
    members           jsonb not null default '[]',
    agent_member      text,
    agent_permissions text[] not null default '{}',
    status            text not null default 'ok'
        check (status in ('ok', 'not_found', 'agent_not_member', 'agent_over_permitted', 'not_read')),
    read_at           timestamptz,
    created_at        timestamptz not null default now()
);

create table steward.policy (
    id               bigint generated always as identity primary key,
    treasury_id      bigint not null references steward.treasury (id),
    version          int not null,
    status           text not null check (status in ('draft', 'active', 'retired')),
    monthly_burn_usd numeric not null default 0,
    stable_mints     text[] not null default '{}',
    created_by       text not null default 'operator',
    created_at       timestamptz not null default now(),
    unique (treasury_id, version)
);
create unique index policy_one_active on steward.policy (treasury_id) where status = 'active';

create table steward.policy_line (
    id                 bigint generated always as identity primary key,
    policy_id          bigint not null references steward.policy (id),
    line_id            text not null,
    metric             text not null,
    params             jsonb not null default '{}',
    op                 text not null check (op in ('lt', 'lte', 'gt', 'gte', 'eq')),
    threshold          numeric not null,
    unit               text not null,
    number             int not null,
    sentence           text not null default '',
    severity           text not null check (severity in ('act', 'warn', 'watch')),
    consecutive_checks int not null default 3,
    min_hours          numeric not null default 0,
    state              text not null default 'holding'
        check (state in ('holding', 'tripping', 'breached', 'unevaluable')),
    trip_count         int not null default 0,
    first_trip_at      timestamptz,
    last_checked_at    timestamptz,
    last_counted_at    timestamptz,
    last_value         numeric,
    last_reason        text,
    unique (policy_id, line_id),
    unique (policy_id, number)
);

create table steward.line_event (
    id             bigint generated always as identity primary key,
    policy_line_id bigint not null references steward.policy_line (id),
    kind           text not null check (kind in ('tripped', 'reset', 'breached', 'recovered', 'unevaluable', 'edited')),
    detail         jsonb not null default '{}',
    at             timestamptz not null default now()
);

create table steward.vault_snapshot (
    id            bigint generated always as identity primary key,
    treasury_id   bigint not null references steward.treasury (id),
    slot          bigint not null default 0,
    taken_at      timestamptz not null,
    total_usd     numeric,
    status        text not null check (status in ('ok', 'partial')),
    response_hash text
);

create table steward.holding (
    id               bigint generated always as identity primary key,
    vault_snapshot_id bigint not null references steward.vault_snapshot (id),
    mint             text not null,
    symbol           text not null default '',
    name             text not null default '',
    amount           numeric not null,
    decimals         int not null default 0,
    stable           boolean not null default false,
    price_a_fact_id  bigint references steward.fact (id),
    price_b_fact_id  bigint references steward.fact (id),
    amount_fact_id   bigint references steward.fact (id),
    value_fact_id    bigint references steward.fact (id),
    price_usd        numeric,
    value_usd        numeric,
    share            numeric,
    flag             text not null check (flag in ('ok', 'prices_disagree', 'one_source', 'unpriced'))
);

create table steward."check" (
    id                bigint generated always as identity primary key,
    treasury_id       bigint not null references steward.treasury (id),
    policy_id         bigint references steward.policy (id),
    trigger           text not null check (trigger in ('scheduled', 'manual', 'post_execution', 'boot', 'price_move')),
    status            text not null check (status in ('running', 'done', 'failed', 'skipped_killed', 'skipped_paused')),
    vault_snapshot_id bigint references steward.vault_snapshot (id),
    started_at        timestamptz not null default now(),
    finished_at       timestamptz,
    error             text
);

create table steward.reading (
    id             bigint generated always as identity primary key,
    check_id       bigint not null references steward."check" (id),
    policy_line_id bigint not null references steward.policy_line (id),
    value          numeric,
    unit           text not null default '',
    state          text not null,
    compared       boolean not null,
    counted        boolean not null,
    trip_count     int not null default 0,
    reason         text,
    fact_ids       bigint[] not null default '{}',
    sentence       text not null,
    at             timestamptz not null default now()
);
create index reading_line on steward.reading (policy_line_id, at desc);
