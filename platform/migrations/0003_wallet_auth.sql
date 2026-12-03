-- Sign in with a Solana wallet (go/auth wallet.go). Re-runnable.
--
-- console_sessions gains an owner:
--   subject  the wallet address of a wallet sign-in; '' is the operator's
--            token sign-in (or a session from before this migration)
--   role     'user' or 'admin'. For a wallet the app's admin set decides at
--            each request; this column records the role at sign-in. For the
--            operator ('' subject) it is the role.
-- Every session that exists before this migration came from the operator's
-- token, so those rows are marked admin.
--
-- wallet_nonces keeps issued sign-in messages: the SHA-256 of the nonce (never
-- the nonce), the address it was issued to, issued-at and expiry. used_at is
-- set once, when a signed message spends it. Expired rows are pruned daily.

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
