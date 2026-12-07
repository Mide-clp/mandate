"""A holder count the scan cut short ("4993+") makes no claim; a full one does."""
import asyncio

from worker.data import solana_facts as SF


def _run(count):
    async def fake(ctx, tool, args):
        if tool is SF.T.token_holders:
            return {"facts": [{"fact": "holders_count", "value": count, "src": "s"}],
                    "sources": {"s": {"url": "https://solscan.io/token/x", "retrieved_at": "2026-12-07T10:00:00Z"}}}
        return None
    orig = SF._call
    SF._call = fake
    try:
        out, _ = asyncio.run(SF.claims(None, {"identifier": "Mint111", "chain": "solana", "kind": "token", "symbol": "JUP"}))
    finally:
        SF._call = orig
    return [c["claim"] for c in out]


def test_capped_count_makes_no_claim():
    assert not any("wallets hold" in c for c in _run("4993+"))


def test_full_count_is_a_claim():
    assert "825,000 wallets hold JUP." in _run(825000)
