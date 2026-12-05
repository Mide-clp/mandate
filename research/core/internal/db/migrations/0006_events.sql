-- The events table every Tape row and SSE message comes from.
create table if not exists events (
    seq        bigserial primary key,
    ts         timestamptz not null default now(),
    topic      text not null,
    entity     text not null,
    entity_id  text not null,
    payload    jsonb not null default '{}'
);
create index if not exists events_ts on events (ts desc);
create index if not exists events_topic on events (topic, seq desc);

create table if not exists subject_events (
    id          bigserial primary key,
    subject_id  uuid not null references subjects (id),
    from_status text,
    to_status   text not null,
    reason      text,
    actor       text not null default 'mandate',
    ts          timestamptz not null default now()
);
