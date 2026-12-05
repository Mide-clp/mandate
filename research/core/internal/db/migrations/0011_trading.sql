-- The trading service. A policy version with parameters, an
-- authorization row for every decision including no and manual, orders the
-- trader claims, fills as the truth of what landed, positions the risk loop
-- manages, risk events, a daily profit view, and the trading halt setting
-- (separate from the research kill switch; the kill switch script sets both).

create table if not exists policy_versions (
    id            uuid primary key default gen_random_uuid(),
    version       text not null,                      -- registry key in core/internal/trading/policy, e.g. v1
    params        jsonb not null,                     -- policy.Params
    mode          text not null default 'paper' check (mode in ('paper', 'live')),
    active        boolean not null default false,
    activated_at  timestamptz,
    live_since    timestamptz,                        -- when live mode was accepted, null in paper
    paper_gate    jsonb,                              -- the gate evaluation recorded when live was accepted
    author        text not null default 'mandate',
    note          text,
    created_at    timestamptz not null default now()
);
create unique index if not exists policy_versions_one_active on policy_versions (active) where active;

create table if not exists positions (
    id                 uuid primary key default gen_random_uuid(),
    subject_id         uuid references subjects (id),
    mint               text not null,
    symbol             text,
    mode               text not null check (mode in ('paper', 'live')),
    policy_version_id  uuid references policy_versions (id),
    venue              text,
    quantity           numeric(38, 0) not null default 0,   -- raw token units
    decimals           int not null default 6,
    cost_sol           numeric(18, 9) not null default 0,   -- SOL still invested in the remaining quantity
    average_cost_sol   numeric(38, 18),                     -- SOL per whole token
    highest_price_sol  numeric(38, 18),
    last_price_sol     numeric(38, 18),
    last_checked_at    timestamptz,
    tp_stage           int not null default 0,
    realised_sol       numeric(18, 9) not null default 0,
    glitch_count       int not null default 0,
    status             text not null default 'opening' check (status in ('opening', 'open', 'closing', 'closed')),
    exit_reason        text,
    opened_at          timestamptz not null default now(),
    first_fill_at      timestamptz,
    closed_at          timestamptz,
    updated_at         timestamptz not null default now()
);
create index if not exists positions_open on positions (mode, status) where status <> 'closed';
create index if not exists positions_subject on positions (subject_id);

create table if not exists authorizations (
    id                 uuid primary key default gen_random_uuid(),
    policy_version_id  uuid references policy_versions (id),
    policy_code        text not null,                      -- v1
    report_id          uuid references reports (id),
    subject_id         uuid references subjects (id),
    decision           text not null check (decision in ('promote', 'no', 'veto')),
    manual             boolean not null default false,
    actor              text not null default 'mandate',
    mode               text,
    size_sol           numeric(18, 9),
    score_total        numeric(5, 1),
    components         jsonb,
    confidence         numeric(4, 3),
    gates              jsonb,                              -- [{name, passed, overridden, detail}]
    inputs             jsonb,                              -- the policy inputs as given
    evidence_ids       bigint[],
    quote              jsonb,
    reasons            text[],
    veto               boolean not null default false,
    veto_reason        text,
    vetoed_at          timestamptz,
    created_at         timestamptz not null default now()
);
-- The promoter decides each report once; manual decisions may repeat.
create unique index if not exists authorizations_report_auto on authorizations (report_id) where not manual;
create index if not exists authorizations_created on authorizations (created_at desc);
create index if not exists authorizations_subject on authorizations (subject_id, created_at desc);

create table if not exists orders (
    id                 uuid primary key default gen_random_uuid(),
    authorization_id   uuid references authorizations (id),
    position_id        uuid references positions (id),
    side               text not null check (side in ('buy', 'sell')),
    venue              text not null check (venue in ('paper', 'jupiter', 'pumpportal')),
    mode               text not null check (mode in ('paper', 'live')),
    mint               text not null,
    decimals           int,
    amount_in          numeric(38, 0) not null,           -- raw units of the input (lamports for a buy, tokens for a sell)
    amount_in_sol      numeric(18, 9),                    -- buys: the SOL spent
    sell_pct           numeric(6, 2),                     -- sells: share of the position at claim time
    expected_out       numeric(38, 0),
    min_out            numeric(38, 0),
    slippage_bps       int not null default 100,
    reason             text not null default 'open',      -- open, manual, trailing_stop, take_profit_N, stop_loss, veto
    status             text not null default 'queued' check (status in ('queued', 'claimed', 'submitted', 'filled', 'failed', 'cancelled', 'blocked', 'rejected')),
    request_id         text,
    signature          text,
    error              text,
    attempts           int not null default 0,
    context            jsonb,                             -- trader scratch: balances before send, venue quote
    claimed_by         text,
    claimed_at         timestamptz,
    submitted_at       timestamptz,
    filled_at          timestamptz,
    created_at         timestamptz not null default now(),
    updated_at         timestamptz not null default now()
);
create index if not exists orders_queue on orders (status, created_at) where status in ('queued', 'claimed', 'submitted');
create index if not exists orders_position on orders (position_id, created_at desc);

create table if not exists fills (
    id                     bigserial primary key,
    order_id               uuid not null references orders (id),
    position_id            uuid references positions (id),
    mode                   text not null check (mode in ('paper', 'live')),
    side                   text not null check (side in ('buy', 'sell')),
    mint                   text not null,
    amount_in              numeric(38, 0) not null,
    amount_out             numeric(38, 0) not null,
    amount_in_sol          numeric(18, 9),                -- buys: SOL spent, from the delta
    amount_out_sol         numeric(18, 9),                -- sells: SOL received, from the delta
    price_sol              numeric(38, 18),               -- SOL per whole token at the fill
    fee_sol                numeric(18, 9) not null default 0,
    realised_sol           numeric(18, 9),                -- sells: proceeds minus average cost of the sold quantity
    slot                   bigint,
    signature              text,
    source                 text not null check (source in ('onchain_delta', 'execute_response', 'paper')),
    modelled_slippage_bps  int,                           -- paper: the slippage the fill model applied
    quoted_out             numeric(38, 0),                -- paper: what the live quote said
    reconciled_at          timestamptz,                   -- paper: when a later live quote was compared
    reconciled_out         numeric(38, 0),
    reconciled_within      boolean,                       -- paper: within twice the modelled slippage
    filled_at              timestamptz not null default now()
);
create index if not exists fills_day on fills (mode, filled_at);
create index if not exists fills_unreconciled on fills (filled_at) where source = 'paper' and reconciled_at is null;

create table if not exists risk_events (
    id                 bigserial primary key,
    position_id        uuid not null references positions (id),
    order_id           uuid references orders (id),
    kind               text not null,                     -- trailing_stop, take_profit, stop_loss, glitch_ignored, grace_skip, halt_blocked, balance_sync, exit_queued
    pnl_pct            numeric(10, 2),
    price_sol          numeric(38, 18),
    highest_price_sol  numeric(38, 18),
    stage              int,
    detail             jsonb,
    ts                 timestamptz not null default now()
);
create index if not exists risk_events_position on risk_events (position_id, ts desc);
create index if not exists risk_events_kind on risk_events (kind, ts desc);

-- Realised profit per mode per UTC day: sells carry realised_sol against the
-- average cost; every fill carries its fee. The daily loss cap reads today's row.
create or replace view trading_daily_profit as
select mode,
       (filled_at at time zone 'utc')::date as day,
       coalesce(sum(realised_sol), 0) - coalesce(sum(fee_sol), 0) as profit_sol,
       coalesce(sum(realised_sol), 0) as realised_sol,
       coalesce(sum(fee_sol), 0) as fees_sol,
       count(*) filter (where side = 'buy') as buys,
       count(*) filter (where side = 'sell') as sells
from fills
group by mode, (filled_at at time zone 'utc')::date;

insert into settings (key, value) values ('trading_halt', 'false') on conflict (key) do nothing;
