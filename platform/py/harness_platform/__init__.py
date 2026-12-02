"""The platform's model gateway (TECHNICAL 7.2 and 7.5), moved from the
research worker in P1b: the model policy walker (models), the automatic
fallback with its per task class switch (fallback), call limits (calls),
deadlines (deadline), the single shot (oneshot), the native tool loop and the
Claude Agent SDK runner (loops), the agent registry and its version lock
(agents), the price table (prices) and the eval replay (evals).

Nothing here imports an app. What the modules once took from the research
worker (its settings, live guard, shutdown, database helpers, tool registry,
output schemas and sandbox policy) the app now passes in as a Host (host.py,
the M5 platform seam): installed once at start, or given per call. The
portable schema form, its per provider copies and its local check are in
portable.py, opt in per caller like the provider schema and cache fields.
This package imports nothing at load time.
"""
