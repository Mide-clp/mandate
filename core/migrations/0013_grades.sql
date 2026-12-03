-- F29 Did the advice hold up: the grade's sentence, built by code when it is
-- graded or when a missing price sends it back to wait for tomorrow.
alter table mandate.grade add column if not exists sentence text not null default '';
create index if not exists grade_due on mandate.grade (status, due_on);
