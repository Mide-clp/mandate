-- Uniswap V4 and Derive V3 Options are priced by their tokens, UNI and DRV,
-- chosen by the operator (20 Oct 2026: "go ahead with your question and
-- proposed solution"). The resolver had refused both on purpose: the
-- protocol names differ from the coin names, and its own token match was a
-- DexScreener search below the trading floor.
--
--   Uniswap V4         CoinGecko uniswap, CoinMarketCap 7083 (uniswap)
--   Derive V3 Options  CoinGecko derive,  CoinMarketCap 35014 (derive)
--
-- Attributes only: subject ids, theses, positions and history are untouched.
-- Both choices are source 'operator' and cmc_source 'operator', which the
-- token resolver (tokens.Due) and the CoinMarketCap pass (cmc.Due) never
-- overwrite. The rows' earlier values are kept in protocol_token_choices_0049.
--
-- Re-runnable. Rollback:
--   update subject_tokens t set coingecko_id = b.coingecko_id, source = b.source, confidence = b.confidence,
--          note = b.note, cmc_id = b.cmc_id, cmc_slug = b.cmc_slug, cmc_source = b.cmc_source, cmc_note = b.cmc_note
--   from protocol_token_choices_0049 b where b.subject_id = t.subject_id;
--   drop table protocol_token_choices_0049;

create table if not exists protocol_token_choices_0049 as
select subject_id, coingecko_id, source, confidence, note, cmc_id, cmc_slug, cmc_source, cmc_note
from subject_tokens where false;

insert into protocol_token_choices_0049
select t.subject_id, t.coingecko_id, t.source, t.confidence, t.note, t.cmc_id, t.cmc_slug, t.cmc_source, t.cmc_note
from subject_tokens t
join subjects s on s.id = t.subject_id
where s.kind = 'protocol' and s.identifier in ('uniswap-v4', 'derive-v3-options')
  and coalesce(t.source, '') <> 'operator'
  and not exists (select 1 from protocol_token_choices_0049 b where b.subject_id = t.subject_id);

update subject_tokens t set
    coingecko_id = c.cg, symbol = c.sym, source = 'operator', confidence = 1,
    note = 'The operator chose ' || c.sym || ' (CoinGecko ' || c.cg || ') for this protocol (20 Oct 2026)',
    cmc_id = c.cmc, cmc_slug = c.slug, cmc_source = 'operator',
    cmc_note = 'The operator chose ' || c.sym || ' on CoinMarketCap (20 Oct 2026)',
    cmc_checked_at = now(), resolved_at = now(), checked_at = now()
from subjects s,
     (values ('uniswap-v4', 'uniswap', 'UNI', 7083, 'uniswap'),
             ('derive-v3-options', 'derive', 'DRV', 35014, 'derive')) as c (ident, cg, sym, cmc, slug)
where s.id = t.subject_id and s.kind = 'protocol' and s.identifier = c.ident;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select on protocol_token_choices_0049 to research_core;
    end if;
end
$$;
