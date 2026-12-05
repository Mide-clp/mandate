-- Both ends of a 7-day result from one history (PLAN-v3 M1, coordinator's
-- decision of 5 Dec): the token's and the benchmark's prices nearest the
-- note's writing come from the same stored answer as their prices 7 days
-- later (token_response_hash and bench_response_hash), never mixed.
-- source names that history: coingecko_market (CoinGecko's hourly market
-- prices, by coin id) or onchain_ohlcv (on-chain hourly candles, by mint).
-- token_start_usd and bench_start_usd stay the prices the note itself
-- stated when it was written. Additive: rows stored before this have the
-- new columns empty.

alter table mandate.analyst_grade add column if not exists source text check (source in ('coingecko_market', 'onchain_ohlcv'));
alter table mandate.analyst_grade add column if not exists token_then_usd numeric;
alter table mandate.analyst_grade add column if not exists token_then_at timestamptz;
alter table mandate.analyst_grade add column if not exists token_then_json_path text;
alter table mandate.analyst_grade add column if not exists bench_then_usd numeric;
alter table mandate.analyst_grade add column if not exists bench_then_at timestamptz;
alter table mandate.analyst_grade add column if not exists bench_then_json_path text;
