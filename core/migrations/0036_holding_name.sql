-- A holding keeps its coin's name as CoinGecko onchain gives it, so a
-- coin with no note yet is shown by name.
alter table mandate.analyst_holding add column if not exists name text not null default '';
