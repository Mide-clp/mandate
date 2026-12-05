-- The platform's base folder (platform/migrations, applied first) creates
-- public.settings, loop_runs, api_calls and console_sessions. Mandate adds its
-- own switch rows: the three pauses and the approval amount.
insert into public.settings (key, value) values
    ('pause_watch', 'false'),
    ('pause_investigate', 'false'),
    ('pause_propose', 'false'),
    ('approval_usd', '{"on": true, "usd": 1.50}')
on conflict (key) do nothing;
