"""The fact pack, in parts: cache (HTTP and disk
cache), series (Yahoo chart bars and Wilder RSI in place of yfinance history
and pandas_ta), sources (CoinGecko, DefiLlama, Alpha Vantage, SEC), registry
(the metric registry), pack (build_fact_pack), corpus (the news corpus),
hash (fact_hash and trigger_hash), identity (the CoinGecko identity check),
book (the operator's book read from Postgres) and llm (the model call door).

Public surface:
    build_fact_pack, evaluate_metric, registry_for_prompt, metrics_for_asset,
    METRIC_REGISTRY, build_corpus, fact_hash, trigger_hash, trigger_diff
"""
from .hash import fact_hash, trigger_diff, trigger_hash  # noqa: F401


def __getattr__(name):
    # The heavy modules load on first use so the hash and replay can be
    # imported (and unit tested) without the network layer.
    if name in ("build_fact_pack",):
        from .pack import build_fact_pack
        return build_fact_pack
    if name in ("evaluate_metric", "registry_for_prompt", "metrics_for_asset", "METRIC_REGISTRY", "peer_valuation",
                "source_unavailable", "retired_reason"):
        from . import registry
        return getattr(registry, name)
    if name == "build_corpus":
        from .corpus import build_corpus
        return build_corpus
    raise AttributeError(name)
