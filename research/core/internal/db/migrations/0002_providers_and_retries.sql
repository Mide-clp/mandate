-- Provider availability and job retries, so a rate-limited or out-of-credit
-- provider parks jobs instead of failing them.
alter table jobs add column if not exists not_before timestamptz;
alter table jobs add column if not exists attempts int not null default 0;
create index if not exists jobs_not_before on jobs (not_before);

create table if not exists provider_status (
    provider       text primary key,
    available      boolean not null default true,
    reason         text,
    cooldown_until timestamptz,
    updated_at     timestamptz not null default now()
);
insert into provider_status (provider) values ('anthropic'), ('google'), ('deepseek')
on conflict (provider) do nothing;
