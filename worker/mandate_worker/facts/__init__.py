"""Carried from crypto-research-harness worker/worker/facts/__init__.py.

The fact pack: cache (HTTP and disk cache), sources (CoinGecko through the
core, DefiLlama, alternative.me, GitHub), registry (the metric registry),
pack (build_fact_pack), corpus (the RSS news corpus), hash (fact_hash and
trigger_hash), identity (the CoinGecko identity check), book (the core's
side: the coin, its earlier theses) and llm (the model call door).
"""
from .hash import fact_hash, trigger_diff, trigger_hash  # noqa: F401
