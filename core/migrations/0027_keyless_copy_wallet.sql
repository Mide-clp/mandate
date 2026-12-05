-- A wallet column for the retired read-only copy. 0029 drops it. Kept so
-- a database migrated before stays in step.
alter table mandate.snapshot add column if not exists sample_wallet jsonb;
