-- Named pauses for go/controls: a user or team pauses its own work
-- ("user:<address>", "team:<id>"), the service operator pauses a loop for
-- everyone ("loop:<name>"). The kill_switch settings row stays the
-- operator's stop for everything. Re-runnable.
create table if not exists pauses (
    scope     text primary key,
    paused_by text not null,
    reason    text not null default '',
    at        timestamptz not null default now()
);
