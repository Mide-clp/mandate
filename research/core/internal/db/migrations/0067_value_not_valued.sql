-- value-v2 (7 Dec 2026): a coin's fair value is the probability-weighted
-- price target of its cases, each resting on a basis computed in code; when
-- there is none the value axis says "not valued" rather than a direction
-- word drawn from a fair value that was only the price.
alter table reports drop constraint if exists reports_value_word_check;
alter table reports add constraint reports_value_word_check check (value_word is null or value_word = any (array[
  'strongly undervalued', 'undervalued', 'neutral', 'overvalued', 'strongly overvalued', 'not valued']));
