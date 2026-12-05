-- A batch row written before 0029 still names a wallet in its ranks text;
-- that wallet's notes were removed by 0029, so the row now names only the
-- coins it covered.
update mandate.watchset_batch
   set ranks = regexp_replace(ranks, ' and the [a-z]+ wallet''s holdings$', ''),
       wallet_notes = 0
 where ranks ~ ' and the [a-z]+ wallet''s holdings$';
