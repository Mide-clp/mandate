-- Whose question each question to the research engine is. A question and
-- its answer are shown to the wallet that asked, and to nobody else.
create table if not exists mandate.research_ask (
  ask_id      text primary key,
  subject_id  text not null,
  wallet_hash text not null,
  asked_at    timestamptz not null default now()
);
create index if not exists research_ask_wallet on mandate.research_ask (wallet_hash, subject_id);
