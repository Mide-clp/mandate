-- The workflow runtime. A workflow is one definition version
-- (by hash of its YAML), materialised into stages; a run is a resumable
-- state machine over stage runs with a budget, gates the console decides,
-- and proposals the improve workflow turns into pull requests. Every
-- transition the driver makes is a guarded single update keyed on the
-- expected prior status, so a crash between two ticks loses nothing and a
-- restarted driver never creates a second stage run for the same attempt.

create table if not exists workflows (
    id          uuid primary key default gen_random_uuid(),
    name        text not null,
    version     int not null default 1,
    hash        text not null,                        -- sha256 of the embedded YAML
    definition  jsonb not null,                       -- the parsed definition, for the console
    budget_usd  numeric(10, 4) not null default 0,
    created_at  timestamptz not null default now(),
    unique (name, hash)
);
create index if not exists workflows_name on workflows (name, created_at desc);

create table if not exists stages (
    id           uuid primary key default gen_random_uuid(),
    workflow_id  uuid not null references workflows (id) on delete cascade,
    name         text not null,
    position     int not null,
    type         text not null check (type in ('agent', 'model_call', 'fan_out', 'gate', 'builtin', 'code', 'github_pr')),
    depends_on   text[] not null default '{}',
    agent        text,
    budget_usd   numeric(10, 4),
    config       jsonb not null default '{}',         -- the rest of the stage definition
    unique (workflow_id, name)
);

create table if not exists workflow_runs (
    id           uuid primary key default gen_random_uuid(),
    workflow_id  uuid not null references workflows (id),
    name         text not null,                       -- the workflow name, denormalised for listing
    subject      jsonb,                               -- research: the subject record
    subject_id   uuid references subjects (id),
    proposal_id  uuid,                                -- improve: the proposal being implemented
    status       text not null default 'running'
                 check (status in ('running', 'waiting_gate', 'budget_exhausted', 'done', 'failed', 'rejected')),
    state        jsonb not null default '{}',         -- the merge of stage outputs, keyed by stage name
    budget_usd   numeric(10, 4) not null default 0,
    spent_usd    numeric(14, 8) not null default 0,
    pinned       jsonb not null default '{}',         -- prompts (agent versions), model policy, score version, sdk, image
    error        text,
    started_at   timestamptz not null default now(),
    finished_at  timestamptz,
    updated_at   timestamptz not null default now()
);
create index if not exists workflow_runs_active on workflow_runs (status, started_at) where status in ('running', 'waiting_gate', 'budget_exhausted');
create index if not exists workflow_runs_list on workflow_runs (started_at desc);

create table if not exists stage_runs (
    id           uuid primary key default gen_random_uuid(),
    run_id       uuid not null references workflow_runs (id) on delete cascade,
    stage        text not null,
    fan_index    int not null default 0,
    attempt      int not null default 1,
    status       text not null default 'pending'
                 check (status in ('pending', 'running', 'waiting', 'done', 'failed', 'skipped')),
    job_id       uuid references jobs (id),           -- the jobs row the worker claims, for agent and model_call stages
    agent_run_id uuid references runs (id),           -- the runs row the worker wrote, once known
    command_id   uuid,                                -- codeworker_commands row, for code stages
    input        jsonb,
    output       jsonb,
    cost_usd     numeric(14, 8) not null default 0,
    checkpoint   jsonb,                               -- handler scratch that survives a restart
    not_before   timestamptz,                         -- retry backoff
    error        text,
    started_at   timestamptz,
    finished_at  timestamptz,
    created_at   timestamptz not null default now(),
    unique (run_id, stage, fan_index, attempt)
);
create index if not exists stage_runs_run on stage_runs (run_id, created_at);
create index if not exists stage_runs_open on stage_runs (status) where status in ('pending', 'running', 'waiting');

create table if not exists gates (
    id           uuid primary key default gen_random_uuid(),
    run_id       uuid not null references workflow_runs (id) on delete cascade,
    stage_run_id uuid references stage_runs (id) on delete cascade,
    kind         text not null check (kind in ('approve', 'topup')),
    status       text not null default 'open' check (status in ('open', 'approved', 'rejected', 'expired')),
    payload      jsonb not null default '{}',         -- what the console shows: the scout verdict, the proposal, the budget
    decided_by   text,                                -- auto, console, api
    note         text,
    expires_at   timestamptz,
    created_at   timestamptz not null default now(),
    decided_at   timestamptz
);
create index if not exists gates_open on gates (status, created_at) where status in ('open', 'expired');
create index if not exists gates_run on gates (run_id);

create table if not exists proposals (
    id              uuid primary key default gen_random_uuid(),
    run_id          uuid references workflow_runs (id),   -- the run that proposed it
    source          text not null default 'retro',        -- retro, watch, manual
    title           text not null,
    rationale       text,
    metric          text not null,                        -- spearman, mean_brier, precision_top_decile, direction_accuracy, cost_per_report, risk_recall
    expected_delta  double precision not null,
    change_kind     text not null default 'weights',      -- weights, scorer, prompt, code
    scope           jsonb not null default '{}',          -- files or parameters the proposer expects to touch
    status          text not null default 'proposed'
                    check (status in ('proposed', 'approved', 'rejected', 'implementing', 'pr_opened', 'done', 'failed')),
    improve_run_id  uuid references workflow_runs (id),   -- the improve run working on it
    pr_url          text,
    pr_number       int,
    commit_sha      text,
    eval_run_id     uuid references eval_runs (id),
    eval_verdict    text,                                 -- pass, eval-failed, too-few-items, replay-pending
    created_at      timestamptz not null default now(),
    updated_at      timestamptz not null default now()
);
create index if not exists proposals_status on proposals (status, created_at desc);

-- Code stages are dispatched here. The code worker container (or the small
-- consumer loop in front of it) claims queued rows in order, writes the
-- stage input to <run_dir>/input.json, sends the request line on the
-- entrypoint's stdin, stores the reply line and, when the stage wrote
-- <run_dir>/output.json, that file as output.
create table if not exists codeworker_commands (
    id            uuid primary key default gen_random_uuid(),
    stage_run_id  uuid not null references stage_runs (id) on delete cascade,
    stage         text not null check (stage in ('research', 'plan', 'implement', 'test', 'reset')),
    run_dir       text not null,
    cmd           jsonb not null,                        -- ["prog", "arg", ...]
    input         jsonb not null default '{}',           -- the stage input, including the tool allowlist
    status        text not null default 'queued' check (status in ('queued', 'running', 'done', 'failed')),
    reply         jsonb,                                 -- the entrypoint's reply line
    output        jsonb,                                 -- <run_dir>/output.json, when the stage wrote one
    agent_run_id  uuid references runs (id),             -- the runs row the stage's agent wrote its tool calls under
    worker        text,
    error         text,
    created_at    timestamptz not null default now(),
    started_at    timestamptz,
    finished_at   timestamptz
);
create index if not exists codeworker_commands_queue on codeworker_commands (status, created_at) where status in ('queued', 'running');

-- The weekly watch: one row per watched URL with the last body hash, and
-- one diff row per change seen.
create table if not exists watch_sources (
    url         text primary key,
    label       text,
    last_hash   text,
    last_body   text,
    checked_at  timestamptz,
    changed_at  timestamptz
);
create table if not exists watch_diffs (
    id          bigserial primary key,
    url         text not null references watch_sources (url) on delete cascade,
    run_id      uuid references workflow_runs (id),
    old_hash    text,
    new_hash    text not null,
    diff        text,                                    -- unified-ish line diff, capped
    fetched_at  timestamptz not null default now()
);
create index if not exists watch_diffs_url on watch_diffs (url, fetched_at desc);

alter table eval_runs add column if not exists baseline jsonb;
alter table eval_runs add column if not exists candidate jsonb;

insert into settings (key, value) values ('workflow_auto_priority', '2') on conflict (key) do nothing;
insert into settings (key, value) values ('workflow_gate_hours', '48') on conflict (key) do nothing;
insert into settings (key, value) values ('improve_weekly_budget_usd', '25') on conflict (key) do nothing;
