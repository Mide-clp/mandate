"""The fact pack's social block reads the core's stored daily readings,
never Telegram or Discord, and a social metric needs 5 days of them."""
from mandate_worker.facts import book, cache, pack, registry


class Core:
    def __init__(self, rows):
        self.rows = rows
        self.asked = []

    def social(self, coin_id, days=30):
        self.asked.append(coin_id)
        return self.rows


def _bound(rows):
    cache.reset_memo()
    core = Core(rows)
    tok = book.bind(book.Book(core, [{"mint": "M1nt", "symbol": "JUP", "coin_id": "jupiter-exchange-solana"}]))
    return core, tok


def _tg(day, subs, err=None):
    return {"day": day, "source": "telegram", "subscribers": subs, "posts_7d": 9, "posts_30d": 30, "median_views": 4100,
            "url": "https://t.me/s/example", "fetched_at": day + "T18:01:00Z", "error": err or ""}


def test_social_block_from_stored_readings():
    rows = [_tg("2026-12-05", 1200),
            {"day": "2026-12-05", "source": "discord", "members": 1000, "online": 250, "url": "https://discord.com/invite/x",
             "fetched_at": "2026-12-05T18:02:00Z", "error": ""}]
    core, tok = _bound(rows)
    try:
        failures = []
        facts = pack._social_facts({"coingecko_id": "jupiter-exchange-solana"}, failures)
    finally:
        book.unbind(tok)
    assert core.asked == ["jupiter-exchange-solana"] and not failures
    assert facts["telegram_subscribers"]["value"] == 1200
    assert facts["discord_online_pct"]["value"] == 25.0
    assert facts["telegram_days_read"]["value"] == 1


def test_no_channel_keeps_why():
    core, tok = _bound([{"day": "2026-12-05", "source": "telegram", "error": "the coin lists no Telegram channel"}])
    try:
        facts = pack._social_facts({"coingecko_id": "jupiter-exchange-solana"}, [])
    finally:
        book.unbind(tok)
    assert facts["telegram_subscribers"]["value"] is None
    assert facts["telegram_subscribers"]["reason"] == "the coin lists no Telegram channel"
    assert "no reading yet" in facts["discord_members"]["reason"]


def test_social_metric_needs_five_days():
    ctx = {"ticker": "JUP", "asset_type": "crypto", "coingecko_id": "jupiter-exchange-solana"}
    days = [f"2026-12-0{d}" for d in range(9, 0, -1)]
    core, tok = _bound([_tg(d, 1000 + i) for i, d in enumerate(days[:4])])
    try:
        r = registry.evaluate_metric("social.telegram_subscribers", "JUP", {}, ctx)
        assert not r["ok"] and "only 4 day(s)" in r["error"]
    finally:
        book.unbind(tok)
    core, tok = _bound([_tg(d, 1000 + i) for i, d in enumerate(days[:5])])
    try:
        r = registry.evaluate_metric("social.telegram_subscribers", "JUP", {}, ctx)
        assert r["ok"] and r["value"] == 1000.0
    finally:
        book.unbind(tok)
