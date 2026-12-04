-- No harness data in Mandate (operator, 4 Dec 2026): the record starts
-- fresh from Mandate's own notes. 0017's tables are dropped, with any rows.
drop table if exists mandate.harness_condition_event;
drop table if exists mandate.harness_condition;
drop table if exists mandate.harness_thesis;
drop table if exists mandate.harness_evidence;
drop table if exists mandate.harness_outcome;
drop table if exists mandate.harness_report;
drop table if exists mandate.harness_subject;
drop table if exists mandate.imports;
