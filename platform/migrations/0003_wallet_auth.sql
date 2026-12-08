-- Sign in with a Solana wallet (go/auth wallet.go). You can run this file again.
--
-- console_sessions gets an owner:
--   subject  the wallet address of a wallet sign-in.
--            '' is a sign-in with the operator token, or a session older than this migration.
--   role     'user' or 'admin'. A wallet is always a user, whatever this column says.
--            For the operator ('' subject), this column gives the role.
-- All sessions older than this migration came from the operator token, so they get admin.
--
-- wallet_nonces keeps the sign-in messages that the app gives.
-- It keeps the SHA-256 of the nonce, never the nonce.
-- It also keeps the address, issued-at and expiry.
-- used_at is set one time, when a signed message uses the nonce.
-- A daily task deletes expired rows.

alter table console_sessions add column if not exists subject text not null default '';
alter table console_sessions add column if not exists role text;
update console_sessions set role = 'admin' where role is null and subject = '';
update console_sessions set role = 'user' where role is null;
alter table console_sessions alter column role set default 'user';
alter table console_sessions alter column role set not null;
do $$
begin
    if not exists (select 1 from pg_constraint where conname = 'console_sessions_role_check') then
        alter table console_sessions add constraint console_sessions_role_check check (role in ('user', 'admin'));
    end if;
end $$;
create index if not exists console_sessions_subject on console_sessions (subject) where subject <> '';

create table if not exists wallet_nonces (
    nonce_hash bytea primary key,
    address    text not null,
    issued_at  timestamptz not null,
    expires_at timestamptz not null,
    used_at    timestamptz
);
create index if not exists wallet_nonces_expires on wallet_nonces (expires_at);
create index if not exists wallet_nonces_address on wallet_nonces (address);
