-- Social readings for a coin outside the watch set, while someone holds it
-- or has it on their list: the coin's address beside its channels.
alter table mandate.social_channel add column if not exists mint text;
create index if not exists social_channel_mint on mandate.social_channel (mint) where mint is not null;

-- News on a coin, read on Mandate's own schedule and shared by everyone.
create table if not exists mandate.coin_news (
    mint         text not null,
    title_key    text not null,
    title        text not null,
    url          text not null,
    publisher    text not null default '',
    source       text not null,
    published_at timestamptz,
    read_at      timestamptz not null default now(),
    primary key (mint, title_key)
);
create index if not exists coin_news_latest on mandate.coin_news (mint, published_at desc nulls last);

create table if not exists mandate.coin_news_read (
    mint    text primary key,
    read_at timestamptz not null,
    found   integer not null default 0,
    error   text not null default ''
);
