-- Who switched which part of the service on or off, and when (the admin
-- wallets' switches on Running Mandate). The wallet is kept in its short form.
create table if not exists mandate.admin_event (
    id   bigint generated always as identity primary key,
    part text not null,
    is_on boolean not null,
    by   text not null,
    at   timestamptz not null default now()
);
create index if not exists admin_event_part on mandate.admin_event (part, at desc);
