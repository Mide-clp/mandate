-- Research quality and scoring.
-- Every statement is re-runnable.

-- Mint resolution: where a researched subject (a project, protocol or coin)
-- trades on Solana, and its CoinGecko id for pricing. One row per subject,
-- with where the answer came from and how sure the resolver is (0 to 1).
-- The trader only uses a mint at or above trading.MinMintConfidence.
create table if not exists subject_tokens (
    subject_id    uuid primary key references subjects (id) on delete cascade,
    solana_mint   text,
    coingecko_id  text,
    symbol        text,
    source        text not null,             -- identity, defillama, coingecko, dexscreener, or a + joined list when they agree
    confidence    numeric(4, 3) not null default 0,
    alternatives  jsonb not null default '[]', -- other mints a search found, with liquidity, for the operator to check
    note          text,
    resolved_at   timestamptz not null default now(),
    checked_at    timestamptz not null default now()
);
create index if not exists subject_tokens_mint on subject_tokens (solana_mint) where solana_mint is not null;

-- The dead token rule: when a token last had a DexScreener pair. Checked
-- by the core for watched and candidate tokens; nothing is deleted.
create table if not exists token_liveness (
    chain            text not null,
    address          text not null,
    first_checked_at timestamptz not null default now(),
    last_checked_at  timestamptz not null default now(),
    last_pair_at     timestamptz,
    pairs            int not null default 0,
    primary key (chain, address)
);
alter table candidates add column if not exists drop_reason text;
alter table candidates add column if not exists dropped_at timestamptz;

-- Daily feed counts: per feed and UTC day, the new candidates it found,
-- how many of its candidates the gate judged, and how many passed.
create table if not exists feed_daily (
    day     date not null,
    feed    text not null,
    found   int not null default 0,
    gated   int not null default 0,
    passed  int not null default 0,
    primary key (day, feed)
);
-- Seed from what candidates already record (first sighting per feed; the
-- latest gate per candidate, history before this file is not kept).
insert into feed_daily (day, feed, found)
select (first_seen at time zone 'utc')::date, feed, count(*)
from (select c.id, s.feed, min(s.seen_at) as first_seen from candidates c join candidate_sightings s on s.candidate_id = c.id group by c.id, s.feed) x
group by 1, 2
on conflict (day, feed) do nothing;
insert into feed_daily (day, feed, gated, passed)
select (c.gate_at at time zone 'utc')::date, f, count(*), count(*) filter (where c.gate_passed)
from candidates c, unnest(c.feeds) as f
where c.gate_at is not null
group by 1, 2
on conflict (day, feed) do update set gated = excluded.gated, passed = excluded.passed
where feed_daily.gated = 0 and feed_daily.passed = 0;

-- The two-axis score. score_total stays the evidence axis (how well the
-- case is researched; the coverage scorer, named evidence-v1 from now on,
-- the same arithmetic as the stored score-v2 rows, which keep their label).
-- The value axis (how attractive) is computed in code from the stored
-- report: the expected gap to fair value in percent, the band around it,
-- the valuation confidence, one of five direction words, and a 0 to 100
-- figure where 50 is fairly priced. value_anchor_usd is the price when the
-- report was written, so a fair value price can be shown and compared.
alter table reports add column if not exists value_score      numeric(5, 1);
alter table reports add column if not exists value_word       text;
alter table reports add column if not exists value_gap_pct    double precision;
alter table reports add column if not exists value_low_pct    double precision;
alter table reports add column if not exists value_high_pct   double precision;
alter table reports add column if not exists value_confidence numeric(4, 3);
alter table reports add column if not exists value_band       text;     -- very likely, likely, as likely as not, unlikely, unrated
alter table reports add column if not exists value_anchor_usd double precision;
alter table reports add column if not exists value_components jsonb;
alter table reports add column if not exists value_version    text;
alter table reports drop constraint if exists reports_value_word_check;
alter table reports add constraint reports_value_word_check check (value_word is null or value_word in
    ('strongly undervalued', 'undervalued', 'neutral', 'overvalued', 'strongly overvalued'));
create index if not exists reports_value_pending on reports (created_at) where value_version is null;

-- The risk grader: one verdict per listed risk (materialised, not, or
-- not judged) beside the count in risks_materialised.
alter table retro_outcomes add column if not exists risk_grades jsonb;

-- The re-research trigger: one row per research run it queued, so the
-- daily cap and the gap are counted from facts, and the console can say why.
create table if not exists rerearch_log (
    id          bigserial primary key,
    subject_id  uuid not null references subjects (id),
    job_id      uuid references jobs (id),
    reason      text not null,              -- thesis_breach, facts_changed
    detail      jsonb not null default '{}',
    created_at  timestamptz not null default now()
);
create index if not exists rerearch_log_created on rerearch_log (created_at desc);
create index if not exists rerearch_log_subject on rerearch_log (subject_id, created_at desc);

-- The worker writes eval_runs and eval_cases (the eval_replay job) and may
-- read subject_tokens; grant by name when the 0019 roles exist.
do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select, insert on public.eval_runs to research_worker;
        grant select, insert, update on public.eval_cases to research_worker;
        grant select on public.subject_tokens to research_worker;
    end if;
end
$$;
