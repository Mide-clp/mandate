-- Home's rung 1 verbs and Later (buttons skill undo flow, narration skill
-- snooze): a Promote or Veto is held as a pending ticket for 7 s before it
-- touches the subject, and Later hides a Needs you row for a while without
-- deciding it.

create table if not exists undo_tickets (
    token       text primary key,
    subject_id  uuid not null references subjects(id) on delete cascade,
    from_status text not null,
    to_status   text not null,
    reason      text not null default '',
    acted_at    timestamptz not null default now(),
    undo_until  timestamptz not null,
    state       text not null default 'pending' check (state in ('pending', 'final', 'undone')),
    settled_at  timestamptz
);
create index if not exists undo_tickets_pending on undo_tickets (undo_until) where state = 'pending';

create table if not exists needs_later (
    kind       text not null,
    entity_id  text not null,
    until      timestamptz not null,
    created_at timestamptz not null default now(),
    primary key (kind, entity_id)
);
