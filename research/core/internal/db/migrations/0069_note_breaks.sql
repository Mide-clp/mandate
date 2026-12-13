-- A coin's daily note is written and checked by Mandate, outside this
-- database. When one of its conditions goes from holding to broken, Mandate
-- says so here (PUT /api/note-breaks), and the re-research trigger treats it
-- like a breached thesis condition: the coin is researched again, inside the
-- same limits. One row per time a condition broke; cleared_at is set once
-- Mandate reads it as holding again, and a cleared row starts nothing.
create table if not exists note_breaks (
    id            bigserial primary key,
    subject_id    uuid not null references subjects (id) on delete cascade,
    condition_id  bigint not null,             -- Mandate's id of the note condition
    sentence      text not null,               -- the condition as the note states it
    limit_text    text not null default '',    -- its limit, as shown
    reading       text not null default '',    -- the number read when it broke, as shown
    broke_at      timestamptz not null,
    cleared_at    timestamptz,
    created_at    timestamptz not null default now(),
    unique (subject_id, condition_id, broke_at)
);
create index if not exists note_breaks_open on note_breaks (subject_id) where cleared_at is null;

-- How a re-research ended, written by the worker when its final review is
-- done: unchanged (the earlier conclusions stand), changed (each change
-- rests on a fact newer than the earlier research) or refused (it changed a
-- conclusion without such a fact, so the earlier report stands).
alter table rerearch_log add column if not exists outcome text check (outcome in ('unchanged', 'changed', 'refused'));
alter table rerearch_log add column if not exists outcome_detail jsonb;
alter table rerearch_log add column if not exists finished_at timestamptz;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on note_breaks to research_worker;
        grant update (outcome, outcome_detail, finished_at) on rerearch_log to research_worker;
    end if;
end
$$;
