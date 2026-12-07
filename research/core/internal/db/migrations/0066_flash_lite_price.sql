-- Gemini 3.1 Flash-Lite price (7 Dec 2026). 0065 moved the social and story
-- researchers and the devil's advocate's fallback onto gemini-3.1-flash-lite,
-- but the engine's price table had no row for it, so every Flash-Lite call
-- was written unpriced (no_price_row) and counted at the rough estimate,
-- about eight times its real cost, against the day's limit. The rates are
-- the main app's price table 2026-12-03.1 (checked against Google's price
-- page on 3 Dec 2026): 0.25 USD a million new input tokens, 0.025 cached,
-- 1.50 output, and grounding with Google Search at 14 USD per 1,000 queries
-- like the other Gemini 3 models (0030).
--
-- Rows already written stay unpriced until "Price unpriced rows"
-- (POST /api/money/price_unpriced) prices them from this row.
--
-- Re-runnable: nothing is added when a Flash-Lite row exists. Rollback:
-- delete the row whose note names this migration.

insert into model_prices (provider, model, tier, input_per_m, output_per_m, cache_write_per_m, cache_read_per_m,
                          web_search_per_1000, tiers, effective_from, note, author)
select 'google', 'gemini-3.1-flash-lite', 'le_200k', 0.25, 1.50, null, 0.025, 14.00,
       '{"le_200k": {"uncached_input": "0.25", "cache_read": "0.025", "output": "1.50"}}'::jsonb,
       '2026-12-03 00:00:00+00', 'Gemini 3.1 Flash-Lite, from price table 2026-12-03.1 (migration 0066)', 'mandate'
where not exists (select 1 from model_prices where provider = 'google' and model = 'gemini-3.1-flash-lite');
