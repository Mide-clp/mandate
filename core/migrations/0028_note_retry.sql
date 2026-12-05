-- Automatic retries of notes the AI provider turned away (audit S2, 5 Dec).
-- When the provider answers again, Mandate tries each of the day's notes
-- that failed this way once more, through the same path as a new note.
-- retried_at marks a failed note as tried again (never twice); retry_note_id
-- is the note that try started, when it started one. A note that is itself
-- a retry is never retried.
alter table mandate.analyst_note add column if not exists retried_at timestamptz;
alter table mandate.analyst_note add column if not exists retry_note_id bigint;
create index if not exists analyst_note_retry_of on mandate.analyst_note (retry_note_id) where retry_note_id is not null;
