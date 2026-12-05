-- Watch puts the coin on Mandate picks, and a list can research what is
-- added to it. Before this, Watch (PUT /api/subjects/{id}/status to
-- watchlist) only changed the lifecycle status, so a watched coin never
-- reached the Watchlists page, which shows watchlist_items.
--
-- The Watch ticket carries the entry price quoted the moment the operator
-- pressed Watch; when the ticket settles the status change and the Mandate
-- picks row land in one transaction, and the row's id is written back on the
-- ticket. Undo inside the window cancels both, so nothing is left behind.
-- Every statement is re-runnable.

alter table undo_tickets add column if not exists pick_price     numeric;
alter table undo_tickets add column if not exists pick_price_at  timestamptz;
alter table undo_tickets add column if not exists pick_source    text;
alter table undo_tickets add column if not exists pick_item_id   uuid;

-- The per list switch "Research coins I add to this list": off by default.
alter table watchlists add column if not exists research_on_add boolean not null default false;

-- Why an add was not researched by the switch (today's budget spent, the
-- kill switch, a deep dive already queued), so the card can say so.
alter table watchlist_items add column if not exists research_note text;
