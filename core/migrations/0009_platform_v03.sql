-- Platform v0.3 brings wallet sign-in (wallet_nonces, console_sessions.subject
-- and role): Mandate's own nonce and session tables are not used.
drop table if exists mandate.sign_nonce;
drop table if exists mandate.wallet_session;

-- What the Vault page shows per holding beyond the price: the gap between
-- the two prices, the flag's sentence and the token's safety.
alter table mandate.holding add column if not exists gap_pct numeric;
alter table mandate.holding add column if not exists flag_sentence text;
alter table mandate.holding add column if not exists safety jsonb;
alter table mandate.vault_snapshot add column if not exists total_note text;
alter table mandate.vault_snapshot add column if not exists total_fact_id bigint references mandate.fact (id);

-- The worker reads controls per team.
grant select on mandate.team_setting, mandate.team_usage to mandate_worker;
