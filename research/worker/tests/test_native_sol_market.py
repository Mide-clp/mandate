"""SOL's token address is the wrapped-SOL mint: the market lookup reads the
coin (coins/solana), not CoinGecko's contract entry for the wrapper."""
import asyncio
from unittest import mock

from worker.data import tools


class _Got:
    def __init__(self, url):
        self.data, self.url = {"id": "solana"}, url


def _urls(address):
    seen = []

    async def fake(ctx, url, **kw):
        seen.append(url)
        return _Got(url)
    with mock.patch.object(tools, "get_json", fake), mock.patch.object(tools.S, "coin_facts", lambda d, g: []), \
            mock.patch.object(tools, "result", lambda *a, **k: "ok"):
        asyncio.run(tools.token_market(None, {"address": address, "chain": "solana", "tickers": False}))
    return seen


def test_sol_reads_the_coin():
    (url,) = _urls("So11111111111111111111111111111111111111112")
    assert "/coins/solana?" in url and "/contract/" not in url


def test_a_token_reads_its_contract():
    (url,) = _urls("JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN")
    assert "/contract/JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN" in url
