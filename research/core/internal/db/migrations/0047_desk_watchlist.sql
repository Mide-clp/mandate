-- The desk's own list is called the desk watchlist ("Mandate picks" to
-- "Desk watchlist", as in the domain-language glossary). The list
-- is found by its owner everywhere (watchlists_one_mandate), never by its
-- name, so only the word on screen changes. A list the user renamed
-- is left alone.
--
-- No budget, spend or schedule changes. Nothing is deleted. Re-runnable.
--
-- Rollback:
--   update watchlists set name = 'Mandate picks' where owner = 'mandate' and name = 'Desk watchlist';

update watchlists set name = 'Desk watchlist' where owner = 'mandate' and name = 'Mandate picks';
