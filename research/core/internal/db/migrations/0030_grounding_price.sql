-- Grounded search price (11 Oct 2026). The research tool `search` (Gemini
-- with the google_search tool) now writes a cost_ledger row per call, with
-- the number of search queries the model ran in web_searches. Google bills
-- grounding on Gemini 3 and later per search query: 5,000 a month free on
-- the paid tier, shared across Gemini 3 models, then 14 USD per 1,000
-- (ai.google.dev/gemini-api/docs/pricing, read 11 Oct 2026). The seeded
-- Gemini rows (0016) carry no web search price, so this adds a new price row
-- for each Gemini model whose newest row lacks one: the same rates, the
-- grounding price set. Prices are versioned by row, so ledger rows already
-- written keep the price they were charged at.
--
-- The worker records queries inside the free allowance (as the ledger counts
-- them) at 0 USD and every later one at this price
-- (worker/worker/tools/__init__.py, grounding_row).
--
-- Re-runnable: a model whose newest row already has a web search price is
-- left alone. Rollback: delete the rows whose note names this migration.

insert into model_prices (provider, model, tier, input_per_m, output_per_m, cache_write_per_m, cache_read_per_m,
                          web_search_per_1000, tiers, effective_from, note, author)
select p.provider, p.model, p.tier, p.input_per_m, p.output_per_m, p.cache_write_per_m, p.cache_read_per_m,
       14.00, p.tiers, now(), 'grounding with Google Search, 14 USD per 1,000 queries (migration 0030)', 'mandate'
from (select distinct on (provider, model) *
      from model_prices
      where provider = 'google' and model like 'gemini-3%'
      order by provider, model, effective_from desc, id desc) p
where p.web_search_per_1000 is null;
