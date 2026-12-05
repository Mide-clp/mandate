-- Moving to another AI service when one reaches its cap while the daily cap
-- still has room. When a
-- stage moves to another service because the one before it in a step's
-- list is at its own cap, the tape says so once per stage, per move, per
-- budget day, with its own verb:
--
--   events.verb 'switched'   "Budget moved Deep research to Gemini 3.8 Flash
--                             (DeepSeek reached its cap)"
--
-- The setting ai_fallback ("Move to another AI service when one reaches its
-- cap") reads its default (on) from the core's registry until first saved,
-- so it needs no row here. The policy itself is filled to one model from
-- each AI service per step by the core at start (settings.FillThreePolicy),
-- as a new policy version through the usual versioning and audit, never by
-- editing a version in place.
--
-- Re-runnable. Rollback: null the verb on 'switched' events and put the
-- 0031 verb constraint back.

-- The list here must equal core/internal/events/verbs.go and VERBS in
-- worker/worker/db.py.
alter table events drop constraint if exists events_verb_check;
alter table events add constraint events_verb_check check (verb is null or verb in (
    'sighted', 'passed_gate', 'failed_gate', 'scouted', 'started', 'finished', 'attacked', 'synthesised',
    'promoted', 'vetoed', 'cooled_down', 'released', 'retried', 'errored', 'cancelled', 'topped_up',
    'stopped', 'resumed',
    'gated', 'approved', 'rejected', 'proposed', 'paused', 'opened_pr',
    'reordered',
    'interrupted',
    'switched'
));
