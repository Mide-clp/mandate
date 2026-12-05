-- The held PUMP (subject a04c3a43, recorded by its ticker) on CoinMarketCap
-- is Pump.fun, id 36507 (slug pump-fun), the same coin the operator chose
-- on CoinGecko on 15 Oct 2026 (0045). The CoinMarketCap pass refused to
-- guess: two coins tie on the ticker and the name (pump-fun and
-- pump-solana). This records the operator's choice as cmc_source
-- 'operator', which the pass never overwrites, so the asset card, the data
-- snapshot and the history backfill describe Pump.fun.
--
-- Attributes only. Re-runnable. Rollback: update subject_tokens set
-- cmc_id = null, cmc_slug = null, cmc_source = null, cmc_note = null where
-- subject_id = 'a04c3a43-d79b-4a39-8327-b51512fa83d2' and cmc_source = 'operator'.

update subject_tokens set
    cmc_id = 36507, cmc_slug = 'pump-fun', cmc_source = 'operator',
    cmc_note = 'The operator chose Pump.fun on CoinMarketCap, as on CoinGecko (21 Oct 2026)',
    cmc_checked_at = now()
where subject_id = 'a04c3a43-d79b-4a39-8327-b51512fa83d2'
  and coingecko_id = 'pump-fun'
  and coalesce(cmc_source, '') <> 'operator';
