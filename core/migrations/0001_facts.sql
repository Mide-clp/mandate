create table steward.response (
    hash       text primary key,
    source     text not null check (source in ('coingecko', 'solana_rpc', 'jupiter')),
    url        text not null,
    status     int not null,
    fetched_at timestamptz not null,
    bytes      int not null,
    path       text not null,
    body       bytea,
    recorded   boolean not null default false
);
create index response_fetched on steward.response (fetched_at desc);

create table steward.fact (
    id            bigint generated always as identity primary key,
    name          text not null,
    subject       text not null,
    value         numeric,
    text_value    text,
    unit          text not null default '',
    as_of         timestamptz not null,
    response_hash text references steward.response (hash),
    json_path     text,
    derived_from  bigint[],
    formula       text,
    check_id      bigint,
    run_id        bigint,
    created_at    timestamptz not null default now()
);
create index fact_run on steward.fact (run_id);
create index fact_check on steward.fact (check_id);
create index fact_subject on steward.fact (subject, name, as_of desc);
