-- F10 swap proposals: what the fix does, beside the proposal row. A swap
-- sells sell_amount of sell_symbol for at least min_received of
-- buy_symbol through a Jupiter route; a transfer moves sell_amount to the
-- trading account. rung is the route ladder's step that was used
-- (max_accounts_40, max_accounts_30, direct_routes, two_transactions,
-- transfer) and ladder lists every step tried with why it was passed over.
-- price holds the swap price check's figures. One row per proposal.
create table if not exists mandate.proposal_fix (
    proposal_id   bigint primary key references mandate.proposal (id) on delete cascade,
    team_id       bigint not null references mandate.team (id) on delete cascade,
    kind          text not null check (kind in ('swap', 'transfer')),
    sell_mint     text not null default '',
    sell_symbol   text not null default '',
    sell_amount   numeric,
    buy_mint      text not null default '',
    buy_symbol    text not null default '',
    min_received  numeric,
    expected_out  numeric,
    rung          text not null default '',
    rung_reason   text not null default '',
    ladder        jsonb not null default '[]',
    price         jsonb,
    route         jsonb,
    created_at    timestamptz not null default now()
);
create index if not exists proposal_fix_team on mandate.proposal_fix (team_id);
-- Like the proposal tables (0007), the worker cannot read or touch it.
revoke all on mandate.proposal_fix from mandate_worker;
