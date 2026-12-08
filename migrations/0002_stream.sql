-- Rows of the server-sent stream (go/stream PGStore). You can run this file again.
create table if not exists stream_rows (
    id    bigserial primary key,
    topic text not null,
    data  jsonb not null,
    at    timestamptz not null default now()
);
create index if not exists stream_rows_at on stream_rows (at);
