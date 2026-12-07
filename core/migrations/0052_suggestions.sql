-- Mandate holds no key, so it no longer files proposals in a team's Squads.
-- When a rule breaks it stores a suggestion in the same table: what to
-- change, why, the exact values and the steps a member takes in Squads.
-- A suggestion is open until Solana shows the change (done) or a member
-- dismisses it. Rows written before this stay as they are.
alter table mandate.proposal drop constraint if exists proposal_status_check;
alter table mandate.proposal add constraint proposal_status_check check (status in ('drafted', 'guard_failed', 'held', 'not_filed',
    'filed', 'approved', 'rejected', 'executed', 'cancelled', 'expired', 'failed', 'open', 'done', 'dismissed'));

-- A threshold suggestion answers no rule and cites no fact.
alter table mandate.proposal drop constraint if exists proposal_evidence_check;
alter table mandate.proposal add constraint proposal_evidence_check check (cardinality(evidence) > 0 or status in ('open', 'done', 'dismissed'));

-- sell or threshold; the card (values and steps); when and by whom it ended.
alter table mandate.proposal add column if not exists kind text;
alter table mandate.proposal add column if not exists card jsonb;
alter table mandate.proposal add column if not exists ended_at timestamptz;
alter table mandate.proposal add column if not exists ended_by text;

create unique index if not exists suggestion_one_open_per_breach on mandate.proposal (breach_id) where status = 'open' and breach_id is not null;
create unique index if not exists suggestion_one_open_threshold on mandate.proposal (team_id) where status = 'open' and kind = 'threshold';
