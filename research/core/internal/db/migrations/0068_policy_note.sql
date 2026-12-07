-- The note on the cheaper-dive policy version (0065) is reworded on
-- databases that ran 0065 before its note was: it says what it is.
update model_policy_versions
set note = 'A cheaper deep dive: cheaper models for the attacker, the final review and the social and story researchers.'
where note like 'A deep dive at the %''s cost: cheaper models%';
