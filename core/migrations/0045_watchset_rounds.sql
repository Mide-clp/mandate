-- The watch set's batches go round: day 4 covers the ranks of day 1, and
-- so on, so a batch day may be any day from 1.
alter table mandate.watchset_batch drop constraint if exists watchset_batch_day_check;
alter table mandate.watchset_batch add constraint watchset_batch_day_check check (day >= 1);
