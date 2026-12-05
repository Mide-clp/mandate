-- validated(subject): one rule, in the database, that the core and the
-- worker both call. The heavier analysis (the history card, the asset_history tool,
-- analogues, the sentiment trend) runs only for a validated asset;
-- discoveries (Find new, the scout, gate candidates, fresh Portfolio ideas)
-- stay light and cheap.
--
-- A subject is validated when it is, in this order (the first that holds
-- is the reason returned):
--   held, promoted or exited (subjects.status position, promoted, exited,
--     or any portfolio_positions row);
--   on a watchlist the operator keeps (any list without a purpose: the
--     operator's own lists and the Desk watchlist; Mandate-owned
--     Portfolio ideas list does not count until the operator moves the
--     idea to another list or buys it, which is how an idea is accepted);
--   approved at sign-off (candidates.signoff_decision approved, set only by
--     the operator in core/internal/signoff Decide; a scout pick with
--     sign-off off is not);
--   a member of an adopted theme (adopted_at set, status active or
--     weakening, not removed, not excluded), matched by subject or by its
--     CoinGecko id;
--   at status watchlist or theme (the operator's list of statuses), except
--     a watchlist status that only a Portfolio idea gave it.
--
-- subject_validation returns the reason in words, or null when the subject
-- is not validated; subject_validated is the boolean.
--
-- Re-runnable. Rollback:
--   drop function if exists subject_validated(uuid); drop function if exists subject_validation(uuid);

create or replace function subject_validation(sid uuid) returns text
language sql stable as $$
    select case
        when s.status in ('position', 'promoted', 'exited') then 'status ' || s.status
        when exists (select 1 from portfolio_positions p where p.subject_id = s.id) then 'held in the book'
        when exists (select 1 from watchlist_items w join watchlists l on l.id = w.watchlist_id
                     where w.subject_id = s.id and l.purpose is null) then 'on a watchlist'
        when exists (select 1 from candidates c where c.subject_id = s.id and c.signoff_decision = 'approved') then 'approved at sign-off'
        when exists (select 1 from theme_members m join themes t on t.id = m.theme_id
                     where m.removed_at is null and m.role <> 'excluded' and t.adopted_at is not null
                       and t.status in ('active', 'weakening')
                       and (m.subject_id = s.id
                            or m.coingecko_id = coalesce((select k.coingecko_id from subject_tokens k where k.subject_id = s.id),
                                                         case when s.kind = 'coin' then s.identifier end)
                            or (s.kind = 'stock' and m.coingecko_id = 'us:' || upper(s.identifier))))
            then 'member of an adopted theme'
        when s.status = 'theme' then 'status theme'
        when s.status = 'watchlist' and not exists (select 1 from portfolio_ideas i where i.subject_id = s.id) then 'status watchlist'
    end
    from subjects s where s.id = sid
$$;

create or replace function subject_validated(sid uuid) returns boolean
language sql stable as $$
    select subject_validation(sid) is not null
$$;

-- The worker reads these to decide validated and to build the history card
-- (worker/worker/history), and why a deep dive runs now
-- (worker/worker/research_context.py). Read only; a no-op where the
-- least-privilege roles are not in use.
do $$
begin
    if exists (select 1 from pg_roles where rolname = 'research_worker') then
        grant select on subjects, subject_tokens, watchlists, watchlist_items, candidates, candidate_sightings, themes, theme_members,
            portfolio_ideas, portfolio_positions, theme_member_daily, price_history, market_snapshots, reports, retro_outcomes,
            thesis, thesis_event, thesis_predicate, theme_review_items, trend_radar, category_snapshots, cmc_category_daily,
            cmc_quote_daily, cmc_asset_info, cmc_regime_daily, rerearch_log, portfolio_escalations, evidence, theme_news_daily,
            theme_news_reads to research_worker;
        grant execute on function subject_validation(uuid), subject_validated(uuid) to research_worker;
    end if;
end
$$;
