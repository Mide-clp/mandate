-- Theme peers: a theme finds the coins that belong to it. An operator theme
-- with no CoinGecko categories (coin_categories holds only the 13 label
-- categories) would otherwise have nothing to give it peers.
--
--   theme_categories   the CoinGecko categories a theme maps to and how each
--                      was found: seed (a seed coin's own CoinGecko
--                      categories), name (the theme's name against the
--                      category list), draft (the theme_draft's merge
--                      advice), detector (the category the scan opened it
--                      on) or operator (added on the theme page). A category
--                      the operator removed keeps its row with removed_at
--                      set, so the mapping never adds it back.
--   theme_peers        coins that move with a theme's seeds against BTC
--                      (correlation over 30 and 90 days) but are not members:
--                      candidates until a category or the operator confirms
--                      them.
--   coingecko_reads    a day's cache of the CoinGecko reads the themes make
--                      on demand (a category's members, a coin's categories),
--                      so a theme page's "Find related coins" and the nightly
--                      scan never pay twice for the same answer.
--
-- coin_categories (0034) now also holds the members of the categories a
-- theme uses, not only the 13 label categories; nothing else changes there.
--
-- Re-runnable. Rollback: drop table theme_peers, theme_categories,
-- coingecko_reads; delete from coin_categories where category_id not in the
-- 13 label categories (labels.CGTagCategories). themes.category_ids keeps
-- what was mapped, which the 0037 code reads as before.

create table if not exists theme_categories (
    theme_id     uuid not null references themes (id) on delete cascade,
    category_id  text not null,
    name         text,
    how          text not null check (how in ('seed', 'name', 'draft', 'detector', 'operator')),
    detail       jsonb not null default '{}',
    set_by       text not null default 'mandate' check (set_by in ('mandate', 'operator')),
    added_at     timestamptz not null default now(),
    removed_at   timestamptz,
    primary key (theme_id, category_id)
);

create table if not exists theme_peers (
    theme_id      uuid not null references themes (id) on delete cascade,
    coingecko_id  text not null,
    kind          text not null default 'moves_with' check (kind in ('moves_with')),
    symbol        text,
    name          text,
    numbers       jsonb not null default '{}',
    seen_at       timestamptz not null default now(),
    primary key (theme_id, coingecko_id, kind)
);

create table if not exists coingecko_reads (
    kind     text not null check (kind in ('category_members', 'coin_categories', 'theme_map')),
    key      text not null,
    read_at  timestamptz not null default now(),
    body     jsonb not null default '{}',
    primary key (kind, key)
);

-- Existing themes: their category_ids become detector rows (an operator
-- theme has none, and is mapped on the core's first tick after deploy).
insert into theme_categories (theme_id, category_id, how, set_by)
select t.id, c, case when t.source = 'operator' then 'operator' else 'detector' end, case when t.source = 'operator' then 'operator' else 'mandate' end
from themes t cross join lateral unnest(t.category_ids) as c
where t.market = 'crypto'
on conflict do nothing;

do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_core') then
        grant select, insert, update, delete on theme_categories, theme_peers, coingecko_reads to research_core;
    end if;
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on theme_categories, theme_peers to research_worker;
    end if;
end
$$;
