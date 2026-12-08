-- Pauses with a scope, for go/controls.
-- A user or a team pauses its own work ("user:<address>", "team:<id>").
-- The service operator pauses a loop for all users ("loop:<name>").
-- The kill_switch settings row stops all work. Only the operator uses it.
-- You can run this file again.
create table if not exists pauses (
    scope     text primary key,
    paused_by text not null,
    reason    text not null default '',
    at        timestamptz not null default now()
);
