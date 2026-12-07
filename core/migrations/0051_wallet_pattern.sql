-- A signed-in wallet's pattern: the exit that would have made it the most
-- on its own trades of the last 6 months, with the buys and sells it was
-- found from (to tell when a held coin meets it). Shown only to that wallet;
-- found again after a day; DELETE /api/me removes it.
create table if not exists mandate.wallet_pattern (
  wallet_hash text primary key,
  found_at    timestamptz not null,
  body        jsonb not null
);

-- Activity lists to the wallet alone when Mandate found its pattern and
-- each sale it prepared that follows it.
alter table mandate.user_event drop constraint if exists user_event_kind_check;
alter table mandate.user_event add constraint user_event_kind_check
  check (kind in ('dive', 'list_add', 'list_remove', 'pattern', 'sale'));
