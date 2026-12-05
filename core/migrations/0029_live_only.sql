-- Live only (5 Dec): Mandate no longer seeds a made-up team or loads a
-- no-keys snapshot, so their marks go. A team still marked as the made-up
-- one is set aside the way a deleted team is (its rows stay until removed
-- by hand); the snapshot's rows, its table and the columns that marked
-- them are removed. Copies that never loaded a snapshot have none of these
-- rows.

update mandate.team set status = 'deleted', deleted_at = now(), multisig = multisig || ':deleted:' || id
    where is_demo and status <> 'deleted';
alter table mandate.team drop column if exists is_demo;
delete from mandate.team_setting where key = 'sample_story';

delete from mandate.analyst_note where snapshot;
delete from mandate.analyst_fact where snapshot;
delete from mandate.watchset where snapshot;
delete from mandate.watchset_coin where snapshot;
delete from mandate.watchset_dropped where snapshot;
delete from mandate.watchset_batch where snapshot;
delete from mandate.response r where r.snapshot
    and not exists (select 1 from mandate.fact f where f.response_hash = r.hash)
    and not exists (select 1 from mandate.analyst_fact f where f.response_hash = r.hash)
    and not exists (select 1 from mandate.collect_reading c where c.response_hash = r.hash)
    and not exists (select 1 from mandate.analyst_grade g where g.token_response_hash = r.hash or g.bench_response_hash = r.hash);

alter table mandate.analyst_note drop column if exists snapshot;
alter table mandate.analyst_fact drop column if exists snapshot;
alter table mandate.response drop column if exists snapshot;
alter table mandate.watchset drop column if exists snapshot;
alter table mandate.watchset_coin drop column if exists snapshot;
alter table mandate.watchset_dropped drop column if exists snapshot;
alter table mandate.watchset_batch drop column if exists snapshot;
drop table if exists mandate.snapshot;
