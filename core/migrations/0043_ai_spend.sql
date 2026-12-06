-- What the research engine spent on AI in a UTC day, copied here every
-- minute by the core so that every service counts one ceiling for the day.
create table if not exists mandate.ai_spend_other (
    day     date not null,
    source  text not null,
    usd     numeric not null default 0,
    read_at timestamptz not null default now(),
    primary key (day, source)
);
