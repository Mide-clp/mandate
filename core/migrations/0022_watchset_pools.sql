-- The watch set keeps only coins that trade on Solana (internal/watchset,
-- MinPoolUSD): each coin's money in its Solana pools when it was chosen.
alter table mandate.watchset_coin add column if not exists pool_usd numeric;
