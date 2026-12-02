-- F40 Vault review: a standing review of the whole vault on a cadence and on
-- wake events, one instruction per holding from a closed set (the meme desk's
-- head trader pattern). The digest the AI saw is stored with its hash.
create table mandate.review (
    id           bigint generated always as identity primary key,
    team_id      bigint not null references mandate.team (id) on delete cascade,
    trigger      text not null check (trigger in ('scheduled', 'wake', 'manual', 'boot')),
    wake         jsonb,
    status       text not null check (status in ('queued', 'running', 'done', 'held', 'failed', 'skipped')),
    step         text not null default 'normal' check (step in ('normal', 'slow', 'wake_only', 'off')),
    digest       jsonb not null,
    digest_hash  text not null,
    model        text not null default '',
    cost_usd     numeric not null default 0,
    summary      text not null default '',
    number_check jsonb,
    error        text,
    claimed_at   timestamptz,
    started_at   timestamptz,
    finished_at  timestamptz,
    created_at   timestamptz not null default now()
);
create index review_team on mandate.review (team_id, created_at desc);

create table mandate.review_item (
    id          bigint generated always as identity primary key,
    team_id     bigint not null references mandate.team (id) on delete cascade,
    review_id   bigint not null references mandate.review (id) on delete cascade,
    mint        text not null,
    symbol      text not null default '',
    instruction text not null check (instruction in ('nothing', 'watch', 'look_closer', 'propose', 'escalate')),
    note        text not null default '',
    fact_ids    bigint[] not null default '{}',
    refused     text,
    breach_id   bigint references mandate.breach (id),
    unique (review_id, mint)
);

-- The last values a wake event compares against, per team and holding.
create table mandate.wake_mark (
    team_id   bigint not null references mandate.team (id) on delete cascade,
    mint      text not null,
    price     numeric,
    depth     numeric,
    authority text,
    at        timestamptz not null default now(),
    primary key (team_id, mint)
);

-- F41 Drafted policy: clauses the agent proposes from the vault's own facts,
-- validated by code (the harness's thesis freeze), adopted by a person.
create table mandate.policy_draft (
    id         bigint generated always as identity primary key,
    team_id    bigint not null references mandate.team (id) on delete cascade,
    status     text not null check (status in ('drafting', 'ready', 'refused', 'adopted', 'rejected', 'failed')),
    source     text not null check (source in ('agent', 'template')),
    digest     jsonb,
    model      text,
    cost_usd   numeric not null default 0,
    sentence   text not null default '',
    error      text,
    claimed_at timestamptz,
    created_at timestamptz not null default now(),
    decided_at timestamptz
);

create table mandate.draft_clause (
    id        bigint generated always as identity primary key,
    team_id   bigint not null references mandate.team (id) on delete cascade,
    draft_id  bigint not null references mandate.policy_draft (id) on delete cascade,
    n         int not null,
    input     jsonb not null,
    sentence  text not null default '',
    rationale text not null default '',
    reading   jsonb,
    accepted  boolean not null,
    refused   text,
    decision  text not null default 'pending' check (decision in ('pending', 'adopted', 'rejected')),
    fact_ids  bigint[] not null default '{}',
    unique (draft_id, n)
);

grant select, update on mandate.review, mandate.policy_draft to mandate_worker;
grant insert on mandate.review_item, mandate.draft_clause, mandate.eval_reply to mandate_worker;
grant select on mandate.message to mandate_worker;
