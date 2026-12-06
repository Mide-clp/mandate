-- How much of a coin a wallet or treasury held at a read (whole coins),
-- beside its value; null for reads stored before this.
alter table mandate.analyst_holding add column if not exists amount numeric;
