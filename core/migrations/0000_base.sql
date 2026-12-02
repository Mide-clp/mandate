-- The platform's base folder (platform/migrations, applied first) creates
-- public.settings, loop_runs, api_calls and console_sessions. Steward adds its
-- own switch rows: the three pauses (pick H32) and the approval amount (F25).
insert into public.settings (key, value) values
    ('pause_watch', 'false'),
    ('pause_investigate', 'false'),
    ('pause_propose', 'false'),
    ('approval_usd', '{"on": true, "usd": 1.50}')
on conflict (key) do nothing;
