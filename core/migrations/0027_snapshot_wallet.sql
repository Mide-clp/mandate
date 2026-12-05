-- The no-keys snapshot's sample wallet (coordinator, 5 Dec): the demo
-- wallet's latest Holdings as the snapshot carries it, each holding's coin,
-- amount, value and note, its short form only and the time it was read.
-- Never its full address and never its wallet hash. A keyless copy serves
-- it as the sample wallet, read-only and never refreshed; it goes with the
-- snapshot row when the snapshot is removed. Null: the snapshot has none.
alter table mandate.snapshot add column if not exists sample_wallet jsonb;
