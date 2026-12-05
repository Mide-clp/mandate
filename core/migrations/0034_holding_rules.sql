-- Which holdings get research: each stored holding keeps the rule that left
-- it out of research (empty when researched), and the market figures the
-- rules read.
alter table mandate.analyst_holding
  add column if not exists rule text not null default '',
  add column if not exists trades_24h integer,
  add column if not exists pool_usd numeric;
