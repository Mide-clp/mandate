"""Carried from crypto-research-harness worker/worker/facts/book.py.

The book a job reads, bound for its duration. In the harness it was the
operator's portfolio in Postgres; in Mandate there is no portfolio: the
book is the coins being researched (the watch set's and the notes'), each
known by its Solana mint, symbol, name and CoinGecko id, and the core's
stored theses, read over its internal routes. Nothing is ever held, so every
pack is a watchlist pack (no position, no log).
"""
from __future__ import annotations

import contextvars
from typing import Any, Optional

_CURRENT: contextvars.ContextVar[Optional["Book"]] = contextvars.ContextVar("facts_book", default=None)


class Book:
    """The coins of one job and the core client that reads for it."""

    def __init__(self, core: Any, coins: Optional[list[dict]] = None):
        self.core = core
        self._assets: dict[str, dict] = {}
        for c in coins or []:
            self.add(c)

    def add(self, coin: dict) -> dict:
        """Register a coin: {mint, symbol, name, coin_id}."""
        mint = str(coin.get("mint") or "")
        sym = str(coin.get("symbol") or "").upper()
        meta = {"subject_id": mint, "ticker": sym or mint, "name": coin.get("name") or sym or mint,
                "kind": "token", "asset_type": "crypto", "coingecko_id": coin.get("coin_id") or coin.get("coingecko_id") or None,
                "mint": mint}
        for key in {mint, sym, mint.lower()}:
            if key:
                self._assets[key] = meta
        return meta

    def get_asset(self, ticker: str) -> Optional[dict]:
        t = (ticker or "").strip()
        return self._assets.get(t) or self._assets.get(t.upper())

    def list_portfolios(self) -> list[dict]:
        return []

    def holdings(self, portfolio_id: Any) -> list[dict]:
        return []

    def position_log(self, portfolio_id: Any, ticker: str) -> list[dict]:
        return []

    def get_position_notes(self, portfolio_id: Any) -> dict:
        return {}


def bind(book: Optional[Book]):
    return _CURRENT.set(book)


def unbind(token) -> None:
    _CURRENT.reset(token)


def current() -> Book:
    b = _CURRENT.get()
    if b is None:
        raise RuntimeError("no book bound; the fact pack runs inside a worker job")
    return b
