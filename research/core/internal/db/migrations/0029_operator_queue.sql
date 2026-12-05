-- Operator first (11 Oct 2026). The operator queued a final review again for
-- a coin on NEAR and it sat fourth in line for half an hour behind the
-- Mandate's own deep dives, with nothing on screen saying why. From here a
-- job the operator queues (Try this step again, Research this coin, a list's
-- research on add, POST /api/jobs from the console, Move to front) carries
-- priority 3, above Mandate's own 1 and 2, and queued_by 'you'. The
-- worker's claim order is unchanged (priority, then age), so operator work
-- simply goes first. Existing queued rows are left as they are: nothing here
-- reorders work that is already waiting.
--
-- Every statement is re-runnable. Rollback: drop the queue_actions table,
-- null the verb on 'reordered' rows and put the 0023 constraint back, then
-- drop jobs.queued_by.

alter table jobs add column if not exists queued_by text;
alter table jobs drop constraint if exists jobs_queued_by_check;
alter table jobs add constraint jobs_queued_by_check check (queued_by is null or queued_by in ('you', 'mandate'));

-- The queue page's own writes: Move to front and Cancel, each with what the
-- job looked like before, so Undo can put it back while the job has not
-- started. Core only: the worker never reads it.
create table if not exists queue_actions (
    id          uuid primary key default gen_random_uuid(),
    job_id      uuid not null references jobs (id),
    action      text not null check (action in ('front', 'cancel')),
    prev        jsonb not null default '{}'::jsonb,
    created_at  timestamptz not null default now(),
    undone_at   timestamptz
);
create index if not exists queue_actions_job on queue_actions (job_id, created_at desc);

-- The queue reads running, ready and waiting jobs by state and claim order.
create index if not exists jobs_claim_order on jobs (priority desc, created_at) where status = 'queued';

-- One verb joins the closed enum of 0007 and 0023: reordered, the operator
-- moved a queued job (to the front, or back where it was). The list here
-- must equal core/internal/events/verbs.go and VERBS in worker/worker/db.py.
alter table events drop constraint if exists events_verb_check;
alter table events add constraint events_verb_check check (verb is null or verb in (
    'sighted', 'passed_gate', 'failed_gate', 'scouted', 'started', 'finished', 'attacked', 'synthesised',
    'promoted', 'vetoed', 'cooled_down', 'released', 'retried', 'errored', 'cancelled', 'topped_up',
    'stopped', 'resumed',
    'gated', 'approved', 'rejected', 'proposed', 'paused', 'opened_pr',
    'reordered'
));
