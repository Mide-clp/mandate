-- Sign-off before deep research, so the operator has the final say on which
-- finds get it, and pause controls for everything or for one section (Find
-- new, research and the rest).
--
-- Sign-off. While the knob deep_dive_signoff is on (the default), a find the
-- Scout rates priority 2 or more no longer queues its deep dive: it waits in
-- candidates.status 'awaiting_signoff' until the operator says Research this
-- (status 'picked', the research job queued by you) or Not worth it (status
-- 'signoff_rejected', which stays listed with the date and who). A rejection
-- can be undone (back to 'awaiting_signoff'). The columns:
--
--   signoff_at            when it began waiting for sign-off
--   signoff_announced_at  when the core narrated it on the tape (with the
--                         deep dive's estimated cost, which only the core
--                         can price)
--   signoff_decision      approved or rejected, null while it waits
--   signoff_by            who decided ('you')
--   signoff_decided_at    when
--
-- candidates.status is free text (0004 lists new, gated, dropped, scouted,
-- picked, promoted); this adds awaiting_signoff and signoff_rejected.
--
-- Nothing here moves a candidate. A find already 'picked' with no research
-- job is left as it is: with sign-off on, the core no longer backfills its
-- research automatically, and the sign-off list shows it as waiting so the
-- operator decides; with sign-off off, the old backfill runs again.
--
-- Pauses. Each section of the pipeline can be paused on its own, and
-- everything at once, as settings rows written by POST
-- /api/controls/{stage}/pause and /resume with who and when:
--
--   pause_all        nothing new starts anywhere; running work finishes
--   pause_screen     the safety check loop
--   pause_scout      the scout loop and the worker's scout jobs
--   pause_research   research, research_single and synthesis jobs
--   pause_verdict    the scorer that rates finished reports
--   pause_portfolio  fact_pack, predicate_check, thesis_build, book_review
--
-- value: {"paused": bool, "by": "you", "at": rfc3339, "note": text}.
-- Find new is the existing knob feeds_enabled (its history is in
-- settings_audit). Until now feeds_enabled also switched the safety check
-- and scout loops; they get their own pauses here, so where it is off today
-- they are carried over as paused, and nothing starts that did not before.
--
-- Re-runnable. Rollback: delete the pause_* settings rows, set
-- awaiting_signoff and signoff_rejected candidates back to 'picked' (their
-- research is then backfilled while an AI service is on) and drop the five
-- columns and the index.

alter table candidates add column if not exists signoff_at timestamptz;
alter table candidates add column if not exists signoff_announced_at timestamptz;
alter table candidates add column if not exists signoff_decision text;
alter table candidates add column if not exists signoff_by text;
alter table candidates add column if not exists signoff_decided_at timestamptz;
alter table candidates drop constraint if exists candidates_signoff_decision_check;
alter table candidates add constraint candidates_signoff_decision_check
    check (signoff_decision is null or signoff_decision in ('approved', 'rejected'));

-- The sign-off list reads waiting and rejected finds by when they began waiting.
create index if not exists candidates_signoff on candidates (status, signoff_at)
    where status in ('awaiting_signoff', 'signoff_rejected');

-- Find new off today keeps the safety check and scout loops off too.
insert into settings (key, value)
select k, jsonb_build_object('paused', true, 'by', 'mandate', 'at', now(),
       'note', 'Carried over: Look for new coins was off, which also stopped this before.')
from (values ('pause_screen'), ('pause_scout')) as p (k)
where exists (select 1 from settings where key = 'feeds_enabled' and value = 'false'::jsonb)
on conflict (key) do nothing;
