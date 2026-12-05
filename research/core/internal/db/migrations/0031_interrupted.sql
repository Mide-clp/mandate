-- Interrupted by a restart (11 Oct 2026). Every "worker lost (reaped)"
-- session in a day had started minutes before a deploy: the deploy recreated
-- the worker mid-session, the session died with it, and the reaper failed it
-- about 22 minutes later. The worker now stops gracefully (SIGTERM: finish
-- the call in flight, then put the job back in line) and, on start, puts
-- back what a previous instance left running. Such a session is not a
-- failure, so it gets its own status, and its row on the tape its own verb:
--
--   runs.status 'interrupted'   the session a restart stopped; its ledger
--                               rows stay; the job is queued again, no
--                               attempt counted, and a deep dive resumes
--                               with the roles that finished reused
--   events.verb 'interrupted'   "Interrupted by a restart, picked up again"
--
-- runs.status was free text until now (0001's comment: running, done,
-- failed; 0012 added skipped in the worker). This writes the set down as a
-- check constraint so a typo cannot invent a status the console has no word
-- for. Every value the code writes today is in it.
--
-- Re-runnable. Rollback: set 'interrupted' runs to 'failed', null the verb
-- on 'interrupted' events, drop runs_status_check and put the 0029 verb
-- constraint back.

alter table runs drop constraint if exists runs_status_check;
alter table runs add constraint runs_status_check
    check (status in ('running', 'done', 'failed', 'skipped', 'interrupted'));

-- The list here must equal core/internal/events/verbs.go and VERBS in
-- worker/worker/db.py.
alter table events drop constraint if exists events_verb_check;
alter table events add constraint events_verb_check check (verb is null or verb in (
    'sighted', 'passed_gate', 'failed_gate', 'scouted', 'started', 'finished', 'attacked', 'synthesised',
    'promoted', 'vetoed', 'cooled_down', 'released', 'retried', 'errored', 'cancelled', 'topped_up',
    'stopped', 'resumed',
    'gated', 'approved', 'rejected', 'proposed', 'paused', 'opened_pr',
    'reordered',
    'interrupted'
));
