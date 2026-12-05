-- The coins Mandate has sent to the research engine (internal/research):
-- one row a coin, written once, when a person looked the coin up or held it
-- in a wallet. The engine's own subject and list item ids are kept so its
-- report can be read back for the coin page.
create table if not exists mandate.research_subject (
  mint       text primary key,
  subject_id text not null,
  item_id    text not null,
  via        text not null check (via in ('coin', 'wallet')),
  added_at   timestamptz not null default now()
);
