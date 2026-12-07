-- A view-only sign-in the operator opens as a wallet for local testing
-- (POST /api/operator/view-as, MANDATE_DEV_VIEW_AS=1). Each row marks one
-- session in console_sessions by the same hash; a session marked here can
-- read but never sign, save or delete.
create table if not exists mandate.view_as_session (
    id_hash    bytea primary key,
    wallet     text not null,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null
);
