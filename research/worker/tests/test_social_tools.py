"""The social tools (worker/worker/data/social.py), the grounded search fix
and the social guards, on recorded responses. Nothing here reaches a social
site, a data API or an AI service.

Fixtures: tests/testinputs/data. The keyless calls (Telegram previews, a
Discord invite, CoinGecko links for Jupiter) were recorded live on 11 Oct
2026 by `python -m tests.record_data_fixtures social`; the files named
synthetic-social-* are a made-up coin ("Fixture Social") and a Reddit
listing in the Data API's documented shape, since no Reddit app exists yet.

The 11 Oct 2026 social sessions this answers: 7 of 8 ended "no usable data
after 4 turns" with 0 evidence. Every old.reddit.com request was redirected
to a login wall (327 KB), syndication.twitter.com returned nothing usable,
and grounded search answered without sources and cut off."""
from __future__ import annotations

import asyncio
import json
import os
import re
from decimal import Decimal
from pathlib import Path
from typing import Any
from unittest import mock

from tests.spend_sim import _client_for, price_usages
from tests.test_data_tools import FIX, DataTestCase, Turns

SOCIAL_KEYS = ("REDDIT_CLIENT_ID", "REDDIT_CLIENT_SECRET", "YOUTUBE_API_KEY")


def gemini_key(value):
    from worker.config import SETTINGS
    return mock.patch.object(type(SETTINGS), "gemini_api_key", new_callable=mock.PropertyMock, return_value=value)


class SocialTestCase(DataTestCase):
    def setUp(self):
        super().setUp()
        from worker.data import social
        social._reddit_token.clear()
        for name in SOCIAL_KEYS:
            os.environ.pop(name, None)
            os.environ.pop(name + "_FILE", None)

    def tearDown(self):
        from worker.data import social
        social._reddit_token.clear()
        for name in SOCIAL_KEYS:
            os.environ.pop(name, None)
        super().tearDown()

    def reddit_keys(self):
        os.environ["REDDIT_CLIENT_ID"] = "placeholder-reddit-id"
        os.environ["REDDIT_CLIENT_SECRET"] = "placeholder-reddit-secret"


class ParserTests(SocialTestCase):
    def test_counts_and_names(self):
        from worker.data import DataUnavailable
        from worker.data.social import discord_code, parse_count, tg_handle
        self.assertEqual(parse_count("5.01K"), 5010)
        self.assertEqual(parse_count("9.36M"), 9_360_000)
        self.assertEqual(parse_count("5 005"), 5005)
        self.assertEqual(parse_count("1,234"), 1234)
        self.assertIsNone(parse_count("many"))
        for raw in ("@jup_marketing", "https://t.me/s/jup_marketing", "t.me/jup_marketing/123", "jup_marketing"):
            self.assertEqual(tg_handle(raw), "jup_marketing", raw)
        with self.assertRaises(DataUnavailable) as e:
            tg_handle("https://t.me/+AbCdEf123")
        self.assertIn("private", str(e.exception))
        self.assertEqual(discord_code("https://discord.gg/jup"), "jup")
        self.assertEqual(discord_code("discord.com/invite/jup"), "jup")

    def test_telegram_pages(self):
        from worker.data.social import parse_tg_page, parse_tg_preview
        by_url = {json.loads(f.read_text())["url"]: json.loads(f.read_text()) for f in FIX.glob("*.json")}
        page = parse_tg_page(by_url["https://t.me/jup_marketing"]["text"])
        self.assertEqual(page["subscribers"], 5005)
        prev = parse_tg_preview(by_url["https://t.me/s/jup_marketing"]["text"])
        self.assertEqual(prev["counters"]["subscribers"], 5010)       # the preview's abbreviated 5.01K
        self.assertEqual(len(prev["posts"]), 8)
        self.assertTrue(all(p["date"] and p["post"].startswith("jup_marketing/") for p in prev["posts"]))
        self.assertTrue(any(p["views"] for p in prev["posts"]))
        group = parse_tg_page(by_url["https://t.me/jupiterexchange"]["text"])
        self.assertGreater(group["members"], 1000)
        self.assertIn("online", group)


class SocialToolTests(SocialTestCase):
    def test_telegram_channel(self):
        out, ok, ctx = self.call("telegram_channel", {"handle": "https://t.me/s/jup_marketing"})
        self.assertTrue(ok, out)
        f = self.facts(out)
        self.assertEqual(f["telegram_subscribers"]["value"], 5005)
        self.assertEqual(f["telegram_subscribers"]["source_url"], "https://t.me/jup_marketing")
        self.assertEqual(f["telegram_posts_in_preview"]["value"], 8)
        self.assertIn("telegram_median_views", f)
        self.assertIn("telegram_views_to_subscribers", f)
        d = json.loads(out)
        urls = [d["sources"][r["src"]]["url"] for r in d["rows"]]
        self.assertTrue(all(u.startswith("https://t.me/jup_marketing/") for u in urls))
        self.assertIn("https://t.me/s/jup_marketing", ctx.snapshots)   # what the facts came from is kept
        self.assertLess(len(out), 5000)

    def test_telegram_group_without_preview(self):
        out, ok, _ = self.call("telegram_channel", {"handle": "@jupiterexchange"})
        self.assertTrue(ok, out)
        f = self.facts(out)
        self.assertIn("telegram_members", f)
        self.assertIn("telegram_online_share", f)
        self.assertIn("no public post preview", out)

    def test_discord_invite_and_an_invalid_one(self):
        out, ok, _ = self.call("discord_invite", {"code": "https://discord.gg/jup"})
        f = self.facts(out)
        self.assertEqual(f["discord_members"]["value"], 173642)
        self.assertGreater(f["discord_online"]["value"], 0)
        self.assertIn("discord_online_share", f)
        out, ok, _ = self.call("discord_invite", {"code": "zz-expired-invite-0"})
        self.assertEqual(out, "unavailable: Discord invite zz-expired-invite-0 is invalid or expired")

    def test_community_stats_follows_the_linked_venues(self):
        out, ok, _ = self.call("community_stats", {"coingecko_id": "jupiter-exchange-solana"})
        self.assertTrue(ok, out)
        f = self.facts(out)
        self.assertEqual(f["telegram_link"]["value"], "jup_marketing")
        self.assertEqual(f["x_account"]["value"], "JupiterExchange")
        self.assertEqual(f["telegram_subscribers"]["value"], 5005)
        self.assertEqual(f["discord_members"]["value"], 173642)
        self.assertIn("coingecko_watchlist_users", f)
        self.assertIn("removed community_data", out)
        self.assertEqual(self.transport.misses, [])
        self.assertLess(len(out), 5000)

    def test_not_configured_sentences(self):
        out, _, _ = self.call("reddit_search", {"query": "jupiter"})
        self.assertIn("Reddit needs OAuth app credentials", out)
        self.assertIn("not configured", out)
        out, _, _ = self.call("reddit_community", {"subreddit": "r/solana"})
        self.assertIn("not configured", out)
        out, _, _ = self.call("youtube_search", {"query": "jupiter"})
        self.assertIn("YouTube needs a free YouTube Data API v3 key", out)
        with gemini_key(None):
            out, _, _ = self.call("x_search", {"query": "jupiter"})
        self.assertIn("X needs a paid API plan", out)
        self.assertEqual(self.transport.calls, [])

    def test_reddit_search_through_oauth_never_shows_the_token(self):
        self.reddit_keys()
        out, ok, ctx = self.call("reddit_search", {"query": '"Fixture Social"', "period": "month"})
        self.assertTrue(ok, out)
        f = self.facts(out)
        self.assertEqual(f["reddit_posts_found"]["value"], 5)
        self.assertEqual(f["reddit_unique_authors"]["value"], 4)
        self.assertEqual(f["reddit_top3_author_share"]["value"], 80)       # u1 twice, then two singles, of 5
        self.assertEqual(f["reddit_promo_sub_share"]["value"], 20)         # one post in r/CryptoMoonShots
        self.assertEqual(f["reddit_neutral_sub_share"]["value"], 40)       # r/CryptoCurrency and r/defi
        self.assertEqual(self.transport.calls[0], "POST https://www.reddit.com/api/v1/access_token")
        for text in [out] + [p.read_text() for p in (ctx.run_dir / "snapshots").glob("*.txt")]:
            self.assertNotIn("SYNTHETIC-TOKEN-NOT-REAL", text)
            self.assertNotIn("placeholder-reddit-secret", text)
        self.assertNotIn('"u1"', out)                                           # author names are not shown to the model
        d = json.loads(out)
        self.assertTrue(all(d["sources"][r["src"]]["url"].startswith("https://www.reddit.com/r/") for r in d["rows"]))
        # the token is reused, not asked for again
        self.call("reddit_search", {"query": '"Fixture Social"', "period": "month"})
        self.assertEqual(sum(1 for c in self.transport.calls if "access_token" in c), 1)

    def test_youtube_key_never_leaves_the_request(self):
        from worker import data
        os.environ["YOUTUBE_API_KEY"] = "placeholder-youtube-key"
        seen = []

        async def yt(method, url, headers, body):
            seen.append(url)
            if "/search?" in url:
                return 200, {}, json.dumps({"items": [{"id": {"videoId": "v1"}, "snippet": {"channelId": "c1", "channelTitle": "Chan",
                                                                                           "title": "Fixture Social review",
                                                                                           "publishedAt": "2026-10-01T00:00:00Z"}}]}).encode()
            return 200, {}, json.dumps({"items": [{"id": "v1", "statistics": {"viewCount": "1200"}}]}).encode()

        with mock.patch.object(data, "TRANSPORT", yt):
            out, ok, ctx = self.call("youtube_search", {"query": "Fixture Social"})
        self.assertTrue(ok, out)
        self.assertIn("key=placeholder-youtube-key", seen[0])               # sent
        self.assertNotIn("placeholder-youtube-key", out)                    # never shown or stored
        for p in (ctx.run_dir / "snapshots").glob("*.txt"):
            self.assertNotIn("placeholder-youtube-key", p.read_text())
        self.assertEqual(self.facts(out)["youtube_median_views"]["value"], 1200)

    def test_no_secret_in_any_social_fixture(self):
        pat = re.compile(r"authorization|client_secret|Basic [A-Za-z0-9+/=]{8,}|bearer [A-Za-z0-9._-]{12,}|key=[A-Za-z0-9_-]{12,}", re.I)
        files = [f for f in FIX.glob("*.json") if "t.me" in f.read_text()[:200] or "social" in f.name or "discord" in f.read_text()[:200]]
        self.assertGreaterEqual(len(files), 8)
        for f in files:
            self.assertIsNone(pat.search(f.read_text()), f.name)
        token = json.loads((FIX / "synthetic-social-reddit-token.json").read_text())
        self.assertTrue(token["synthetic"])


class SocialGuardTests(SocialTestCase):
    REFUSED = {
        "https://old.reddit.com/r/optimism/search.json?q=kaia&restrict_sr=1": "reddit_search",
        "https://www.reddit.com/r/solana/about.json": "reddit_community",
        "https://x.com/kaiachain": "x_search",
        "https://twitter.com/kaiachain/status/1": "x_search",
        "https://syndication.twitter.com/srv/timeline-profile/screen-name/kaiachain": "x_search",
        "https://publish.twitter.com/oembed?url=https://x.com/a/status/1": "x_search",
        "https://cdn.syndication.twimg.com/tweet-result?id=1": "x_search",
        "https://t.me/s/jup_marketing": "telegram_channel",
        "https://discord.gg/jup": "discord_invite",
    }

    def test_fetch_refuses_social_hosts_with_the_tool_to_use(self):
        from worker import tools

        async def never(url, ua):
            raise AssertionError("a refused host was fetched")

        with mock.patch.object(tools, "_get", never):
            for url, tool in self.REFUSED.items():
                out, ok, _ = self.call("fetch", {"url": url})
                self.assertFalse(ok, url)
                self.assertIn(tool, out, url)
        out, _, _ = self.call("fetch", {"url": "https://old.reddit.com/r/x/new.json"})
        self.assertIn("login wall", out)

    def test_webfetch_guard_refuses_social_hosts(self):
        from worker.policy import make_guard
        guard = make_guard(self.tmp)
        for url, tool in self.REFUSED.items():
            r = asyncio.run(guard("WebFetch", {"url": url}, None))
            self.assertEqual(type(r).__name__, "PermissionResultDeny", url)
            self.assertIn(tool, r.message, url)
        r = asyncio.run(guard("mcp__data__telegram_channel", {}, None))
        self.assertEqual(type(r).__name__, "PermissionResultAllow")


# --- grounded search -----------------------------------------------------------

def gemini_answer(chunks: int, queries: int = 2, finish: str = "STOP", text: str = "Line one (reddit.com, 2026-10-01).") -> dict[str, Any]:
    return {"candidates": [{"content": {"parts": [{"text": text}]}, "finishReason": finish,
                            "groundingMetadata": {"webSearchQueries": [f"q{i}" for i in range(queries)],
                                                  "groundingChunks": [{"web": {"uri": f"https://vertexaisearch.cloud.google.com/grounding-api-redirect/r{i}",
                                                                               "title": "reddit.com"}} for i in range(chunks)]}}],
            "usageMetadata": {"promptTokenCount": 120, "candidatesTokenCount": 300, "totalTokenCount": 420}}


class FakeLedger:
    """A connection that answers the month's grounded query count."""

    def __init__(self, used: int):
        self.used = used
        self.sql: list[str] = []

    def execute(self, sql, args=None):
        self.sql.append(sql)
        used = self.used

        class R:
            def fetchone(self_inner):
                return {"n": used} if "web_searches" in sql else None
        return R()


class GroundedBase(SocialTestCase):
    def setUp(self):
        super().setUp()
        from worker import prices
        prices.set_table(prices.embedded())
        self.p = [gemini_key("placeholder-gemini-key"),
                  mock.patch("worker.live.guard", lambda p: None),
                  mock.patch("worker.live.skip_reason", lambda conn, p: None),
                  mock.patch("worker.tools._resolve_sources", self.resolve)]
        for p in self.p:
            p.start()

    def tearDown(self):
        for p in self.p:
            p.stop()
        super().tearDown()

    @staticmethod
    async def resolve(urls):
        return {u: f"https://www.reddit.com/r/fixturesocial/comments/{u[-2:]}/" for u in urls}

    def run_search(self, answer, ctx=None, query="Fixture Social concerns site:reddit.com"):
        async def call(model, q):
            return 200, answer, ""
        with mock.patch("worker.tools._grounded_call", call):
            return self.call("search", {"query": query}, ctx)


class GroundedSearchTests(GroundedBase):
    def test_zero_sources_is_a_failure_and_still_a_ledger_row(self):
        out, ok, ctx = self.run_search(gemini_answer(0, finish="MAX_TOKENS", text=".    - Community members and leadership"))
        self.assertTrue(out.startswith("unavailable: grounded search returned no sources"), out)
        self.assertIn("not evidence", out)
        self.assertEqual(ctx.failures and list(ctx.failures.values())[0][0], 1)   # the failure memory counts it
        self.assertEqual(len(ctx.side_rows), 1)
        row = ctx.side_rows[0]
        self.assertEqual(row.provider, "google")
        self.assertEqual(row.web_searches, 2)
        self.assertEqual(row.cost_tools, Decimal("0.028"))                   # 2 queries at 14 USD per 1,000, no ledger to count
        self.assertFalse((ctx.run_dir / "snapshots").exists() and list((ctx.run_dir / "snapshots").glob("*")))

    def test_sources_are_snapshotted_for_evidence(self):
        out, ok, ctx = self.run_search(gemini_answer(3))
        self.assertTrue(ok, out)
        self.assertIn("grounded search, 3 sources", out)
        self.assertIn("not opened", out)
        self.assertIn("https://www.reddit.com/r/fixturesocial/comments/r0/", out)
        search_url = "https://www.google.com/search?q=q0"
        self.assertIn(search_url, ctx.snapshots)
        digest = ctx.snapshots[search_url]
        self.assertEqual(ctx.snapshots["https://www.reddit.com/r/fixturesocial/comments/r1/"], digest)
        snap = (ctx.run_dir / "snapshots" / f"{digest}.txt").read_text()
        self.assertIn("the sources were not opened", snap)
        self.assertIn("Line one", snap)
        self.assertNotIn("placeholder-gemini-key", snap + out)

    def test_free_allowance_counted_from_the_ledger(self):
        ctx = self.ctx()
        ctx.conn = FakeLedger(used=120)
        self.run_search(gemini_answer(2), ctx)
        row = ctx.side_rows[0]
        self.assertEqual(row.cost_tools, Decimal(0))
        self.assertTrue(row.usage_raw["grounding"]["inside_free_allowance"])
        self.assertGreater(row.cost_usd, Decimal(0))                         # the tokens are still paid
        ctx2 = self.ctx()
        ctx2.conn = FakeLedger(used=3999)
        self.run_search(gemini_answer(2), ctx2)
        self.assertEqual(ctx2.side_rows[0].cost_tools, Decimal("0.028"))

    def test_session_cap_and_switch(self):
        from worker import live
        ctx = self.ctx()
        for _ in range(2):
            self.run_search(gemini_answer(1), ctx, query=f"q{_}")
        out, ok, _ = self.run_search(gemini_answer(1), ctx, query="third")
        self.assertFalse(ok)
        self.assertIn("used its 2 grounded searches", out)

        def off(p):
            raise live.ProviderOff(p)
        with mock.patch("worker.live.guard", off):
            out, ok, _ = self.run_search(gemini_answer(1))
        self.assertIn("turned off by the operator", out)
        with mock.patch("worker.live.skip_reason", lambda conn, p: "service over its own cap"):
            out, ok, _ = self.run_search(gemini_answer(1))
        self.assertIn("over its own cap", out)

    def test_request_turns_thinking_down_and_leaves_room(self):
        from worker import tools
        sent = {}

        class Client:
            def __init__(self, *a, **k):
                pass

            async def __aenter__(self):
                return self

            async def __aexit__(self, *a):
                return False

            async def post(self, url, headers=None, json=None):
                sent.update(url=url, body=json, headers=headers)
                import httpx
                return httpx.Response(200, json=gemini_answer(1))

        with mock.patch.object(tools.httpx, "AsyncClient", Client):
            status, data, _ = asyncio.run(tools._grounded_call("gemini-3.8-flash", "q"))
        cfg = sent["body"]["generationConfig"]
        self.assertEqual(cfg["thinkingConfig"], {"thinkingLevel": "low"})
        self.assertGreaterEqual(cfg["maxOutputTokens"], 4096)
        self.assertEqual(sent["body"]["tools"], [{"google_search": {}}])
        self.assertNotIn("key=", sent["url"])                                 # the key is a header

    def test_x_search_is_labelled_indirect(self):
        async def call(model, q):
            self.assertIn("site:x.com", q)
            return 200, gemini_answer(2), ""
        with mock.patch("worker.tools._grounded_call", call):
            out, ok, _ = self.call("x_search", {"query": '"Fixture Social"'})
        self.assertTrue(ok, out)
        self.assertTrue(out.startswith("[X needs a paid API plan"))
        self.assertIn("INDIRECT", out)


# --- a replayed social session ---------------------------------------------------------

class SocialSessionReplayTests(GroundedBase):
    """The social researcher on a synthetic coin, scripted model turns on
    deepseek-flash: community_stats (Telegram and Discord counts in one
    call), reddit_search with the app configured, one grounded search for
    critics, evidence recorded as it goes, and a final report."""

    TASK = "Research subject: Fixture Social (kind: token). CoinGecko id: fixture-social-coin.\n"

    def test_social_session_records_evidence_under_two_cents(self):
        from worker import prices
        from worker.agents import load_registry
        from worker.loops import native
        from worker.loops.native import Limits
        from worker.models import Choice
        self.reddit_keys()
        spec = load_registry(overrides=False)["social"]
        self.assertIn("community", spec.data_needs)
        for t in ("community_stats", "telegram_channel", "discord_invite", "reddit_search", "x_search"):
            self.assertIn(t, spec.tools)
        cs, _, _ = self.call("community_stats", {"coingecko_id": "fixture-social-coin"})
        rs, _, _ = self.call("reddit_search", {"query": '"Fixture Social"'})
        from worker.data import social
        social._reddit_token.clear()
        tg = fact_claim(1, "attention", cs, "telegram_subscribers")
        dc = fact_claim(2, "attention", cs, "discord_members")
        rd = fact_claim(3, "social", rs, "reddit_neutral_sub_share")
        crit = {"claim": {"claim_id": "social-4", "claim": "A r/defi thread questions the bridge's admin keys", "component": "social",
                          "source_url": "https://www.reddit.com/r/fixturesocial/comments/r0/", "retrieved_at": "2026-10-11T10:00:00Z",
                          "excerpt": "Concerns about admin keys", "supports": True, "reliability": "social"}}
        turns = [[("workspace_write", {"path": "questions.md", "content": "# Questions\n"}),
                  ("community_stats", {"coingecko_id": "fixture-social-coin"})],
                 [("evidence_append", tg), ("evidence_append", dc), ("reddit_search", {"query": '"Fixture Social"'})],
                 [("evidence_append", rd), ("search", {"query": '"Fixture Social" scam OR rug OR exploit OR concerns'})],
                 [("evidence_append", crit)]]
        final = json.dumps({"role": "social", "summary": "Fixture Social has an active Telegram (18,240) and Discord (9,400, 6.5 percent "
                            "online); Reddit discussion reaches r/CryptoCurrency and r/defi; one critic thread on admin keys.",
                            "claims": [tg["claim"], dc["claim"], rd["claim"], crit["claim"]],
                            "unknowns": ["X read only indirectly (no free X API)"], "blocked_fetches": [], "questions_answered": []})
        script = Turns(turns, final)
        ctx = self.ctx()
        ctx.conn = FakeLedger(used=40)   # inside this month's free grounding allowance
        task = self.TASK + f"Your role: {spec.role}.\nYour workspace is {ctx.run_dir}."

        async def grounded(model, q):
            return 200, gemini_answer(2, text="r/defi, 2026-10-09: 'Concerns about admin keys' on the Fixture Social bridge."), ""
        prices.set_table(prices.embedded())
        with mock.patch.object(native.httpx, "AsyncClient", _client_for(script)), mock.patch("worker.tools._grounded_call", grounded), \
                mock.patch.object(native.db, "kill_switch_on", lambda conn: False), mock.patch("worker.loops.emit_row", lambda r: r):
            res = asyncio.run(native.run(Choice("deepseek", "deepseek-flash", "cheap"), spec.system_prompt, task, spec.tools,
                                         "RoleReport", ctx, max_turns=spec.max_turns, wall_seconds=600, budget_usd=0.5,
                                         audit=mock.MagicMock(), role="social", limits=Limits(15, 3, 6000, 4)))
        self.assertTrue(res.ok, res.error)
        self.assertFalse(res.partial)
        self.assertEqual(len(res.output["claims"]), 4)
        ev = [json.loads(x) for x in (ctx.run_dir / "evidence.jsonl").read_text().splitlines()]
        self.assertEqual([e["source_url"] for e in ev[:3]],
                         ["https://t.me/fixturesocialhq", "https://discord.com/api/v10/invites/fixturesocial?with_counts=true&with_expiration=true",
                          ev[2]["source_url"]])
        self.assertTrue(ev[2]["source_url"].startswith("https://oauth.reddit.com/search?"))
        self.assertIn("18240", json.dumps(ev[0]))
        self.assertEqual(self.transport.misses, [])
        self.assertTrue(all("old.reddit.com" not in c and "twitter" not in c for c in self.transport.calls))
        grounding = [r for r in res.rows if r.provider == "google"]
        self.assertEqual(len(grounding), 1)                                   # the grounded call is in the session's rows
        model_cost = price_usages(script.usages, "deepseek", "deepseek-flash")
        total = model_cost + grounding[0].cost_usd
        at_list = total + Decimal(2) * Decimal("0.014")
        self.assertLess(total, Decimal("0.02"), total)
        print(f"\nsocial session replay: {len(script.requests)} model calls, deepseek-flash {model_cost:.4f} USD, grounded search "
              f"{grounding[0].cost_usd:.4f} USD inside the free allowance; total {total:.4f} USD ({at_list:.4f} USD once the "
              "month's free grounding is used up)")


def fact_claim(n: int, component: str, out: str, name: str) -> dict[str, Any]:
    d = json.loads(out)
    f = next(x for x in d["facts"] if x["fact"] == name)
    src = d["sources"][f["src"]]
    return {"claim": {"claim_id": f"social-{n}", "claim": f"{name} is {f['value']}", "component": component, "source_url": src["url"],
                      "retrieved_at": src["retrieved_at"], "as_of": f.get("as_of"), "source_opened": True,
                      "excerpt": json.dumps(f)[:200], "supports": True, "reliability": "primary"}}


if __name__ == "__main__":
    import unittest
    unittest.main()
