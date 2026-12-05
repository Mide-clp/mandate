-- The workflow verbs. The workflow engine wrote its gate,
-- budget, proposal and pull request rows with no verb, so they never reached
-- the tape. Six verbs join the closed enum of migration 0007:
--
--   gated      a gate opened and waits for a person
--   approved   a gate was approved (by a person, or by its auto expression)
--   rejected   a gate was rejected
--   proposed   a proposal was written (retro, weekly watch, or by hand)
--   paused     a run ran out of budget and waits for a top up
--   opened_pr  the core opened a pull request (it never merges one)
--
-- The list here must equal the constants in core/internal/events/verbs.go
-- and VERBS in worker/worker/db.py; TestVerbEnumMatchesSchema reads the
-- newest migration that sets events_verb_check. Re-runnable: the constraint
-- is dropped before it is added. Existing rows are untouched (every one is
-- either null or a member of the old list, which this one contains).
--
-- Rollback: null the verb on rows that carry one of the six, then drop the
-- constraint and add it back with the 0007 list.
alter table events drop constraint if exists events_verb_check;
alter table events add constraint events_verb_check check (verb is null or verb in (
    'sighted', 'passed_gate', 'failed_gate', 'scouted', 'started', 'finished', 'attacked', 'synthesised',
    'promoted', 'vetoed', 'cooled_down', 'released', 'retried', 'errored', 'cancelled', 'topped_up',
    'stopped', 'resumed',
    'gated', 'approved', 'rejected', 'proposed', 'paused', 'opened_pr'
));
