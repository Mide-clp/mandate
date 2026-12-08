-- A Squads its owner hid from their switcher and team list. Only theirs:
-- the team's rules and checks are unchanged.
alter table mandate.user_squads add column if not exists hidden boolean not null default false;
