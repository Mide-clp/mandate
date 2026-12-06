-- Mandate's whole AI spend has one ceiling of $5 a day, shared with the
-- notes. Deep dives take at most $2 of it, and a dive sets aside $1, about
-- twice what one costs, where it set aside $3.20 and so held every dive
-- once a little of the day was spent.
update budgets set daily_usd = least(daily_usd, 2.00), per_bundle_usd = least(coalesce(per_bundle_usd, 1.00), 1.00), updated_at = now() where id = 1;
