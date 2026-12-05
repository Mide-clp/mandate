-- Try this step again: the operator queues one failed or stopped step a
-- second time from the console (POST /api/bundles/{id}/retry and
-- POST /api/runs/{id}/retry), so a good coin does not end up marked failed
-- because one step broke. Each row is one such retry: which step, the job
-- that redoes it (a new job, or the deep dive's own job queued again), and
-- the state the bundle, job or candidate had before, so Undo can put it
-- back while the job has not started. Core only: the worker never reads it.
-- Every statement is re-runnable.

create table if not exists step_retries (
    id            uuid primary key default gen_random_uuid(),
    step          text not null check (step in ('synthesis', 'failed_roles', 'scout', 'gate')),
    role          text,
    bundle_id     uuid references run_bundles (id),
    run_id        uuid,
    candidate_id  uuid,
    subject_id    uuid,
    job_id        uuid,
    new_job       boolean not null default false,
    prev          jsonb not null default '{}'::jsonb,
    expected_usd  numeric(14, 8),
    created_at    timestamptz not null default now(),
    undone_at     timestamptz
);
create index if not exists step_retries_job on step_retries (job_id);
create index if not exists step_retries_bundle on step_retries (bundle_id, created_at desc);
