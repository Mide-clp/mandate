-- Social activity, read once a day for every watch-set coin: the project's
-- public Telegram channel (t.me) and Discord server (its invite's counts).
-- Both give only today's numbers, so a trend exists only from our own daily
-- readings, which start here.

-- Where each coin's channels are, from CoinGecko's coin links; looked up
-- again after a week.
create table if not exists mandate.social_channel (
    coin_id    text primary key,
    telegram   text,          -- public channel name, or null
    discord    text,          -- invite code, or null
    found_at   timestamptz not null,
    response_hash text
);

-- One reading a coin, a source and a UTC day. A failed read keeps its row
-- with why, so a coin with no channel reads "could not check", never quiet.
create table if not exists mandate.social_reading (
    day          date not null,
    coin_id      text not null,
    source       text not null check (source in ('telegram', 'discord')),
    handle       text,
    subscribers  bigint,       -- Telegram channel subscribers
    members      bigint,       -- Telegram group or Discord server members
    online       bigint,       -- members online now
    posts_in_preview int,
    posts_7d     int,
    posts_30d    int,          -- a lower bound when the preview is shorter
    median_views numeric,
    newest_post  timestamptz,
    server_flags text,         -- Discord: VERIFIED, PARTNERED, COMMUNITY, DISCOVERABLE
    url          text not null default '',
    fetched_at   timestamptz not null,
    error        text,         -- why nothing was read, when nothing was
    primary key (day, coin_id, source)
);

create index if not exists social_reading_coin on mandate.social_reading (coin_id, source, day desc);
