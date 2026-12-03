-- Daily use per subject (user, team or IP) and resource, for go/fairuse
-- PGCounter: the service's shared keys are split fairly among many users.
-- Re-runnable.
create table if not exists usage_daily (
    day        date not null,
    subject    text not null,
    resource   text not null,
    calls      int not null default 0,
    updated_at timestamptz not null default now(),
    primary key (day, subject, resource)
);
create index if not exists usage_daily_subject on usage_daily (subject, day);
