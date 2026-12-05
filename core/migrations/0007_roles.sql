-- Once made a separate login role for the worker. The worker reaches core
-- over HTTP and never logs in to the database, so no role is made: the
-- migrations need only ownership of the database (hosted Postgres often
-- grants no CREATEROLE). A database migrated before keeps its unused role.
select 1;
