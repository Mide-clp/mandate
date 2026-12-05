-- Labels and a reason on every find, labels on every asset.
--
-- candidates.labels  the find's labels (core/internal/labels: Meme,
--                    Protocol, Project, Layer 1, ...), set by rules when a
--                    feed lists it and replaced by the Scout's when it reads
--                    the find (worker/worker/scout.py)
-- candidates.reason  why a feed listed it, one plain line ("Trending on
--                    GeckoTerminal (Base): $1.2M 24h volume, +34% in 24h");
--                    null means not labelled yet
-- subjects.labels    the asset's labels, carried from its find (the safety
--                    check, the Scout) or derived for a stock or a coin, so
--                    watched and researched assets have them too
--
-- Columns rather than a key in an existing jsonb: they are filtered and
-- grouped on (Find new, the stage pages, the watchlist), text[] takes a GIN
-- index, and subjects.meta is the operator's own validated block. The
-- Scout's one-line thesis lives in candidates.scout (its JSON) beside its
-- other words.
--
-- The rows already there are labelled by a one-off core job at start
-- (feeds.Backfill: the same rules over what each feed stored, no AI), not
-- here, so the rules stay in one place.
alter table candidates add column if not exists labels text[] not null default '{}';
alter table candidates add column if not exists reason text;
alter table subjects add column if not exists labels text[] not null default '{}';

create index if not exists candidates_labels on candidates using gin (labels);
create index if not exists candidates_unlabelled on candidates (first_seen) where reason is null;
create index if not exists subjects_labels on subjects using gin (labels);
