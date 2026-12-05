-- Disk and speed: indexes for the queries that run every few seconds.
--   jobs_candidate        the scout loop's "already scouted this candidate"
--                         check (scheduler/discovery.go), every 30 s
--   jobs_subject          fact packs, subject detail and the workflow driver
--                         look jobs up by subject_id
--   runs_status_started   the reaper's "running and older than the wall"
--                         sweep (scheduler/scheduler.go), every minute
--   candidates_subject    subject detail joins candidates by subject_id
-- Plain create index inside the migration transaction: these tables are
-- small enough that the brief write lock is not noticed. Rollback: drop the
-- four indexes.
create index if not exists jobs_candidate on jobs (kind, (subject->>'candidate_id'));
create index if not exists jobs_subject on jobs (subject_id) where subject_id is not null;
create index if not exists runs_status_started on runs (status, started_at);
create index if not exists candidates_subject on candidates (subject_id) where subject_id is not null;
