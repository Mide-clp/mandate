-- A condition's trip streak, so the daily check can count "3 checks in a
-- row" across days and name each check's time when it breaks: when the
-- streak began and the time of every counted check.
alter table mandate.thesis_predicate add column if not exists first_trip_at timestamptz;
alter table mandate.thesis_predicate add column if not exists trip_at jsonb not null default '[]';
