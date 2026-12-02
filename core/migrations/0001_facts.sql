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
    check_id      bigint,
    run_id        bigint,
    created_at    timestamptz not null default now()
);
create index fact_run on mandate.fact (run_id);
create index fact_check on mandate.fact (check_id);
create index fact_subject on mandate.fact (subject, name, as_of desc);
