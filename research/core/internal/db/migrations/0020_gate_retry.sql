-- Gate correctness: a hard check that could not run is retried later,
-- never passed. gate_attempts counts the retries, gate_retry_at holds the
-- candidate back until then, and gating_since lets the discovery tick
-- reclaim a candidate a crashed gate left in 'gating'.
alter table candidates
    add column if not exists gate_attempts int not null default 0,
    add column if not exists gate_retry_at timestamptz,
    add column if not exists gating_since  timestamptz;
-- status: new, gating, gated, dropped, scouted, picked, promoted
create index if not exists candidates_gating on candidates (gating_since) where status = 'gating';
