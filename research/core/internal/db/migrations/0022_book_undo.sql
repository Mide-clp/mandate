-- Soft state for the book and the watchlists, so a removal is an Undo
-- toast rather than a confirm dialog. A removal (a watchlist row, one log
-- line, a whole position) happens at once and the removed rows are kept here
-- as JSON for a short window; POST /api/portfolio/undo/{token} puts them back
-- while the window is open. After it closes the ticket is final and nothing
-- more happens: the rows were already gone. Tickets older than a day are
-- pruned on the next removal. Idempotent, like every migration here.

create table if not exists book_undo (
    token       text primary key,
    kind        text not null check (kind in ('watch_remove', 'log_undo', 'position_remove')),
    snapshot    jsonb not null,
    label       text not null default '',
    acted_at    timestamptz not null default now(),
    undo_until  timestamptz not null,
    state       text not null default 'pending' check (state in ('pending', 'undone')),
    settled_at  timestamptz
);
create index if not exists book_undo_acted on book_undo (acted_at);

