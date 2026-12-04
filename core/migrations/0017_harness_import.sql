-- Rows imported read-only from the research system Mandate is built on
-- (crypto-research-harness), by the method in PLAN-v3 "Importing from the
-- harness": one CSV a table, loaded by internal/harness. Every row here was
-- made before 1 December 2026 by that system, never by Mandate, and is
-- always shown with that label (PLAN-v3 rule 7). Only the Record feature
-- reads these tables (rule 1).
--
-- imports records each file loaded: its name, SHA-256, row count and when.
-- The same file with the same SHA-256 is never loaded twice; a file with a
-- new SHA-256 replaces the rows its table got from the earlier one.
create table if not exists mandate.imports (
    id        bigint generated always as identity primary key,
    folder    text not null,
    file      text not null,
    sha256    text not null check (sha256 ~ '^[0-9a-f]{64}$'),
    rows      int not null check (rows >= 0),
    loaded_at timestamptz not null default now(),
    unique (folder, file, sha256)
);

-- made_by and made_before say who made the row and by when, on every row;
-- the checks keep anything else out.
create table if not exists mandate.harness_subject (
    id          uuid primary key,
    kind        text not null check (kind in ('coin', 'token', 'protocol')),
    chain       text,
    identifier  text,
    name        text,
    symbol      text,
    import_id   bigint not null references mandate.imports (id),
    made_by     text not null default 'harness' check (made_by = 'harness'),
    made_before date not null default '2026-12-01' check (made_before = '2026-12-01')
);

create table if not exists mandate.harness_report (
    id             uuid primary key,
    subject_id     uuid not null,
    created_at     timestamptz not null check (created_at < '2026-12-01T00:00:00Z'),
    summary        text,
    thesis         text,
    counter_thesis text,
    confidence     numeric,
    unknowns       jsonb,
    risks          jsonb,
    direction      text,
    horizon_days   int,
    score_total    numeric,
    score_version  text,
    import_id      bigint not null references mandate.imports (id),
    made_by        text not null default 'harness' check (made_by = 'harness'),
    made_before    date not null default '2026-12-01' check (made_before = '2026-12-01')
);
create index if not exists harness_report_subject on mandate.harness_report (subject_id, created_at desc);

-- The harness's grade of a report after 7 or 30 days (retro_outcomes).
-- direction_correct is the harness's verdict: the excess return over the
-- benchmark against the report's band (internal/harness, Figures).
create table if not exists mandate.harness_outcome (
    id                   bigint primary key,
    report_id            uuid not null,
    horizon_days         int not null,
    benchmark            text,
    price_start_usd      double precision,
    price_end_usd        double precision,
    return_pct           double precision,
    benchmark_return_pct double precision,
    excess_return_pct    double precision,
    max_drawdown_pct     double precision,
    liquidity_change_pct double precision,
    volume_change_pct    double precision,
    sources_alive        int,
    sources_changed      int,
    sources_gone         int,
    risks_materialised   int,
    risks_total          int,
    direction_correct    boolean,
    brier                double precision,
    cost_usd             double precision,
    price_days           int,
    graded_at            timestamptz,
    risk_grades          jsonb,
    direction_prob       double precision,
    brier_direction      double precision,
    neutral_band_pct     double precision,
    volatility_pct       double precision,
    import_id            bigint not null references mandate.imports (id),
    made_by              text not null default 'harness' check (made_by = 'harness'),
    made_before          date not null default '2026-12-01' check (made_before = '2026-12-01'),
    unique (report_id, horizon_days)
);

-- Evidence: the claim, its source and when it was read, nothing more.
create table if not exists mandate.harness_evidence (
    id           bigint primary key,
    subject_id   uuid not null,
    claim        text not null,
    source_url   text,
    retrieved_at text,
    reliability  text,
    import_id    bigint not null references mandate.imports (id),
    made_by      text not null default 'harness' check (made_by = 'harness'),
    made_before  date not null default '2026-12-01' check (made_before = '2026-12-01')
);
create index if not exists harness_evidence_subject on mandate.harness_evidence (subject_id);

-- Theses with no portfolio only (the import query filters the rest out).
create table if not exists mandate.harness_thesis (
    id          uuid primary key,
    subject_id  uuid not null,
    report_id   uuid,
    version     int not null,
    status      text not null,
    stance      text not null,
    headline    text not null,
    body        text not null,
    created_at  timestamptz not null check (created_at < '2026-12-01T00:00:00Z'),
    import_id   bigint not null references mandate.imports (id),
    made_by     text not null default 'harness' check (made_by = 'harness'),
    made_before date not null default '2026-12-01' check (made_before = '2026-12-01')
);

-- A thesis's conditions (thesis_predicate) and what happened to them
-- (thesis_event).
create table if not exists mandate.harness_condition (
    id              bigint primary key,
    thesis_id       uuid not null,
    predicate_id    text not null,
    kind            text not null,
    claim           text not null,
    spec            jsonb not null,
    severity        text not null,
    state           text not null,
    trip_count      int not null default 0,
    first_trip_at   timestamptz,
    last_checked_at timestamptz,
    last_value      text,
    legacy_id       int,
    import_id       bigint not null references mandate.imports (id),
    made_by         text not null default 'harness' check (made_by = 'harness'),
    made_before     date not null default '2026-12-01' check (made_before = '2026-12-01')
);
create index if not exists harness_condition_thesis on mandate.harness_condition (thesis_id);

create table if not exists mandate.harness_condition_event (
    id           bigint primary key,
    thesis_id    uuid not null,
    predicate_id text,
    kind         text not null,
    detail       jsonb not null default '{}',
    created_at   timestamptz not null,
    legacy_id    int,
    import_id    bigint not null references mandate.imports (id),
    made_by      text not null default 'harness' check (made_by = 'harness'),
    made_before  date not null default '2026-12-01' check (made_before = '2026-12-01')
);
create index if not exists harness_condition_event_thesis on mandate.harness_condition_event (thesis_id, created_at);
