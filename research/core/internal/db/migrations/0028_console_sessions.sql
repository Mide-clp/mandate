-- Console sign-in: one row per signed-in browser (POST /api/session). The
-- session id lives only in the browser's HttpOnly mandate_research_session cookie;
-- this table keeps its SHA-256, so a copy of the database cannot be used to
-- sign in. A session lasts 7 days from sign-in (expires_at never moves);
-- writes refresh last_used_at only. Expired rows are pruned daily by the
-- core. Core only: the worker never reads it. Re-runnable.

create table if not exists console_sessions (
    id_hash       bytea primary key,
    created_at    timestamptz not null default now(),
    expires_at    timestamptz not null,
    last_used_at  timestamptz not null default now(),
    user_agent    text not null default ''
);
create index if not exists console_sessions_expires on console_sessions (expires_at);
