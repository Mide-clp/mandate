-- Narration. Every event names who did it (actor) and which
-- closed-enum verb it is; the topic column stays for routing, the verb
-- drives rendering in core/internal/narrate. The operator read marker is one
-- settings row. The verb list here must equal the constants in
-- core/internal/events/verbs.go; TestVerbEnumMatchesSchema checks it.
alter table events add column if not exists actor text not null default 'mandate';
alter table events add column if not exists verb text;
alter table events drop constraint if exists events_verb_check;
alter table events add constraint events_verb_check check (verb is null or verb in (
    'sighted', 'passed_gate', 'failed_gate', 'scouted', 'started', 'finished', 'attacked', 'synthesised',
    'promoted', 'vetoed', 'cooled_down', 'released', 'retried', 'errored', 'cancelled', 'topped_up',
    'stopped', 'resumed'
));
create index if not exists events_verb on events (verb, ts desc) where verb is not null;

insert into settings (key, value) values ('last_read_at', 'null') on conflict (key) do nothing;

-- Backfill the rows written before this migration from their topics, so the
-- tape and the digest read the same history the console already showed.
update events set
    verb = case
        when topic = 'gate.decided' and (payload->>'passed')::boolean then 'passed_gate'
        when topic = 'gate.decided' then 'failed_gate'
        when topic = 'scout.verdict' then 'scouted'
        when topic = 'report.scored' then 'synthesised'
        when topic = 'subject.status' and payload->>'to' in ('watchlist', 'promoted', 'position') then 'promoted'
        when topic = 'subject.status' and payload->>'to' in ('dropped', 'exited') then 'vetoed'
        when topic = 'provider.cooldown' and not (payload->>'available')::boolean then 'cooled_down'
        when topic = 'provider.cooldown' then 'released'
        when topic = 'kill_switch' and payload->>'value' = 'true' then 'stopped'
        when topic = 'kill_switch' and payload->>'value' = 'false' then 'resumed'
        when topic = 'bundle.started' then 'started'
        when topic = 'bundle.finished' and payload->>'status' = 'done' then 'finished'
        when topic = 'bundle.finished' and payload->>'status' = 'failed' then 'errored'
        when topic = 'run.finished' and payload->>'status' = 'failed' and payload->>'role' is not null then 'errored'
        when topic = 'job.finished' and payload->>'status' = 'cancelled' then 'cancelled'
        else null
    end,
    actor = case
        when topic = 'gate.decided' then 'Gate'
        when topic = 'scout.verdict' then 'Scout'
        when topic = 'report.scored' then 'Synthesis'
        when topic = 'subject.status' then 'You'
        when topic = 'kill_switch' then 'You'
        when topic = 'provider.cooldown' and not (payload->>'available')::boolean then initcap(entity_id)
        when topic = 'provider.cooldown' and payload->>'actor' = 'console' then 'You'
        when topic = 'provider.cooldown' then 'Scheduler'
        when topic = 'bundle.started' then 'Scheduler'
        when topic = 'bundle.finished' then 'Bundle #' || left(entity_id, 7) || ' on ' || coalesce(nullif(payload->>'subject_name', ''), 'n/a')
        when topic = 'run.finished' and payload->>'role' is not null then initcap(replace(payload->>'role', '_', ' '))
        when topic in ('job.claimed', 'job.finished') then 'Scheduler'
        else actor
    end
where verb is null and actor = 'mandate';
