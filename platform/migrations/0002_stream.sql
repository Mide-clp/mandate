-- Rows of the app-neutral server-sent stream (go/stream PGStore). Re-runnable.
create table if not exists stream_rows (
    id    bigserial primary key,
    topic text not null,
    data  jsonb not null,
    at    timestamptz not null default now()
);
create index if not exists stream_rows_at on stream_rows (at);
