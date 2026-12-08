"""The model gateway of the platform.

Modules: the model policy walker (models), the automatic fallback with its switch
for each task class (fallback), call limits (calls), deadlines (deadline), the
single shot (oneshot), the native tool loop and the Claude Agent SDK runner
(loops), the agent registry and its version lock (agents), and the price table
(prices).

Nothing here imports an app. The app gives its dependencies as a Host (host.py):
one time at start, or for each call. These dependencies are its settings, live
guard, shutdown, database helpers, tool registry, output schemas and sandbox
policy. portable.py has the portable schema form, its copies for each provider
and its local check. A caller opts in to it, as to the provider schema and
cache fields. This package imports nothing at load time.
"""
