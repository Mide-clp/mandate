-- The desk's own list is called the desk watchlist (the asset page
-- redesign, 18 Oct 2026: the operator approved every rename in the
-- domain-language glossary, "Mandate picks" to "Desk watchlist"). The list
-- is found by its owner everywhere (watchlists_one_mandate), never by its
-- name, so only the word on screen changes. A list the operator renamed
-- himself is left alone.
--
-- No budget, spend or schedule changes. Nothing is deleted. Re-runnable.
--
-- Rollback:
--   update watchlists set name = 'Mandate picks' where owner = 'mandate' and name = 'Desk watchlist';

update watchlists set name = 'Desk watchlist' where owner = 'mandate' and name = 'Mandate picks';
