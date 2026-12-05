-- PUMP in the Stock book is priced by the pump.fun token (15 Oct 2026). The
-- position's subject was recorded by its ticker (coin/PUMP), so CoinGecko
-- answered 404 and the book showed a 13 hour old manual price; four CoinGecko
-- coins use the ticker PUMP, so Mandate would not guess. The operator
-- chose pump-fun ("yes do the two above"), whose price sat close to the
-- entry ($0.00428 against $0.00474).
--
-- Attributes only: the subject's id, identifier, positions, theses and
-- history are untouched. The row's source is 'operator', which the token
-- resolver never overwrites (tokens.Due).
--
-- Re-runnable. Rollback: delete from subject_tokens where subject_id =
-- 'a04c3a43-d79b-4a39-8327-b51512fa83d2' and source = 'operator'.

insert into subject_tokens (subject_id, coingecko_id, symbol, source, confidence, note)
select s.id, 'pump-fun', 'PUMP', 'operator', 1, 'The operator chose CoinGecko pump-fun for this position (15 Oct 2026)'
from subjects s
where s.id = 'a04c3a43-d79b-4a39-8327-b51512fa83d2' and s.kind = 'coin' and s.identifier = 'PUMP'
on conflict (subject_id) do update set coingecko_id = excluded.coingecko_id, symbol = excluded.symbol, source = excluded.source,
    confidence = excluded.confidence, note = excluded.note, resolved_at = now(), checked_at = now();
