-- F18 Live triggers: a sharp move on a holding starts a check with the
-- trigger "live".
alter table mandate."check" drop constraint if exists check_trigger_check;
alter table mandate."check" add constraint check_trigger_check
    check (trigger in ('scheduled', 'manual', 'post_execution', 'boot', 'price_move', 'live'));
