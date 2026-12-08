"""Moving to another AI service when one reaches its cap (13 Oct 2026).

The 13 Oct morning is the case: DeepSeek over its own $2.00 cap, Anthropic
turned off by the operator, Gemini on with room, the daily cap and Deep
research's budget with room, and six signed-off deep dives waiting because
agent_research listed only DeepSeek and Anthropic. With the automatic
fallback the deep dives run on Gemini 3.8 Flash; a service turned off is
never used; a dearer fallback that does not fit what is left waits; a
service that reaches its own cap mid dive hands the rest of the role to the
next one with room; Gemini runs the native research loop with tool calls
(recorded replies, no network). Fictional data; nothing reaches an AI
service. The database tests need a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN,
never Mandate)."""
from __future__ import annotations

import asyncio
import contextlib
import io
import json
import tempfile
import os
import unittest
import uuid
from pathlib import Path
from unittest import mock

from tests import scripted as replay

DSN = replay.safe_dsn()
CASES = Path(__file__).resolve().parents[2] / "core" / "internal" / "controls" / "testdata" / "fallback_cases.json"


def _providers(spec: dict) -> dict:
    from worker.live import ProviderLive
    return {p: ProviderLive(enabled=v.get("enabled", True), daily_cap_usd=v.get("daily_cap"), spent_today=v.get("spent_today", 0.0))
            for p, v in spec.items()}


def _table():
    from worker import prices
    return prices.embedded()


@unittest.skipUnless(CASES.exists(), "core tree not checked out here")
class SharedCasesTests(unittest.TestCase):
    """The same answers as the core (core/internal/controls/fallback_test.go)."""

    def test_every_case(self):
        from worker import fallback
        from worker.models import load_policy
        from worker.services import plan
        doc = json.loads(CASES.read_text())
        for case in doc["cases"]:
            with self.subTest(case=case["name"]):
                raw = doc[case["policy"]] if isinstance(case["policy"], str) else case["policy"]
                policy = load_policy(override=raw)
                p = plan(policy, _providers(case["services"]), fallback=case["fallback"], table=_table())
                self.assertEqual(sorted(p.blocks), case["blocked"])
                for kind, want in case.get("blocked_services", {}).items():
                    self.assertEqual((list(p.blocks[kind].capped), list(p.blocks[kind].off)), (want["capped"], want["off"]))
                self.assertEqual({k: s.sentence() for k, s in p.switches.items()}, case["switches"])
                for task, want in case["chains"].items():
                    got = [f"{c.provider}/{c.model}" + ("*" if c.auto else "")
                           for c in fallback.chain(task, policy, enabled=case["fallback"], table=_table())]
                    self.assertEqual(got, want, task)


class TierMappingTests(unittest.TestCase):
    """Each role's fallback model is its service's model of the role's tier,
    when the service can do the role."""

    def _auto(self, task: str, tier: str):
        from worker import fallback
        from worker.models import load_policy
        policy = load_policy(override={task: [{"provider": "deepseek", "model": fallback.model_for("deepseek", tier), "tier": tier}]})
        return [(c.provider, c.model, c.tier) for c in fallback.auto_entries(task, policy, _table())]

    def test_research_roles_take_the_tier_model_with_tool_use(self):
        # Haiku is cheaper than Gemini at the research mix, so it comes first when the policy names neither
        self.assertEqual(self._auto("agent_research", "cheap"), [("anthropic", "claude-haiku-5-5", "cheap"), ("google", "gemini-3.8-flash", "cheap")])
        self.assertEqual(self._auto("contrarian", "standard"), [("google", "gemini-3.8-flash", "cheap"), ("anthropic", "claude-sonnet-5-5", "standard")])
        self.assertEqual(self._auto("agent_research", "deep"), [("google", "gemini-3.8-flash", "cheap"), ("anthropic", "claude-opus-5-5", "deep")])

    def test_single_shots_and_the_report(self):
        self.assertEqual(self._auto("classify", "cheap"), [("anthropic", "claude-haiku-5-5", "cheap"), ("google", "gemini-3.8-flash", "cheap")])
        self.assertEqual(self._auto("extract", "cheap"), [("anthropic", "claude-haiku-5-5", "cheap"), ("google", "gemini-3.8-flash", "cheap")])
        self.assertEqual(self._auto("compile", "standard"), [("google", "gemini-3.8-flash", "cheap"), ("anthropic", "claude-sonnet-5-5", "standard")])

    def test_grounded_search_is_gemini_only_with_a_reason(self):
        from worker import fallback
        # only Gemini is ever added to web search, whatever the list holds
        self.assertEqual(self._auto("grounded_search", "standard"), [("google", "gemini-3.8-flash", "cheap")])
        self.assertEqual(fallback.cannot("grounded_search", "deepseek"), "has no grounded web search here (only Gemini does)")
        self.assertEqual(fallback.cannot("grounded_search", "anthropic"), "has no grounded web search here (only Gemini does)")
        self.assertIsNone(fallback.cannot("grounded_search", "google"))
        # Gemini can do every role here: tools through the native loop, JSON, the report
        for task in fallback.NEEDS:
            self.assertIsNone(fallback.cannot(task, "google"), task)

    def test_policy_preference_orders_before_price(self):
        from worker import fallback
        from worker.models import load_policy
        policy = load_policy(override={
            "agent_research": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "cheap"}],
            "classify": [{"provider": "google", "model": "gemini-3.8-flash", "tier": "cheap"}]})
        # Gemini is named elsewhere in the policy, so it comes before the cheaper Haiku
        self.assertEqual([c.provider for c in fallback.auto_entries("agent_research", policy, _table())], ["google", "anthropic"])


def _kw(providers: dict, policy, *, fallback_on: bool = True, share_left: float = 1.0):
    from worker import fallback

    def skip(p):
        pl = providers.get(p)
        if pl is None:
            return None
        if not pl.enabled:
            return "turned off by you"
        if pl.over_cap():
            return fallback.CAP_STOP
        return None
    return dict(share_left=share_left, usable=lambda p: True, has_key=lambda p: True, skip=skip,
                auto=fallback.auto_for(policy, enabled=fallback_on, table=_table()))


class ResolveTests(unittest.TestCase):
    def setUp(self):
        from worker.models import load_policy
        self.raw = json.loads(CASES.read_text())["policy_13_oct"] if CASES.exists() else {
            "agent_research": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "cheap"},
                               {"provider": "anthropic", "model": "claude-haiku-5-5", "tier": "cheap"}]}
        self.policy = load_policy(override=self.raw)
        self.providers = _providers({"deepseek": {"enabled": True, "daily_cap": 2.0, "spent_today": 2.09},
                                     "anthropic": {"enabled": False}, "google": {"enabled": True, "daily_cap": 2.0, "spent_today": 0.11}})

    def test_the_deep_dive_runs_on_gemini(self):
        from worker.models import choose
        c = choose("agent_research", self.policy, **_kw(self.providers, self.policy))
        self.assertEqual((c.provider, c.model, c.auto), ("google", "gemini-3.8-flash", True))

    def test_a_service_turned_off_is_never_used(self):
        from worker.models import ProviderUnavailable, choose, resolve
        providers = dict(self.providers)
        providers["google"] = _providers({"google": {"enabled": False}})["google"]
        with self.assertRaises(ProviderUnavailable) as cm:
            choose("agent_research", self.policy, **_kw(providers, self.policy))
        self.assertIn("google/gemini-3.8-flash: turned off by you", str(cm.exception))
        _, skipped = resolve("agent_research", self.policy, **_kw(providers, self.policy))
        self.assertEqual([(s.choice.provider, s.reason) for s in skipped],
                         [("deepseek", "service over its own cap"), ("anthropic", "turned off by you"), ("google", "turned off by you")])

    def test_the_setting_off_keeps_the_steps_own_list(self):
        from worker.models import ProviderUnavailable, choose
        with self.assertRaises(ProviderUnavailable):
            choose("agent_research", self.policy, **_kw(self.providers, self.policy, fallback_on=False))

    def test_a_row_turned_off_is_skipped_and_keeps_its_service_out(self):
        from worker.models import ProviderUnavailable, choose, load_policy
        raw = dict(self.raw)
        raw["agent_research"] = raw["agent_research"] + [{"provider": "google", "model": "gemini-3.8-flash", "tier": "cheap", "off": True}]
        policy = load_policy(override=raw)
        with self.assertRaises(ProviderUnavailable) as cm:
            choose("agent_research", policy, **_kw(self.providers, policy))
        self.assertIn("turned off for this step by you", str(cm.exception))

    def test_next_cheaper_after_an_outage_reaches_the_fallback(self):
        from worker.models import next_cheaper
        providers = _providers({"deepseek": {"enabled": True}, "anthropic": {"enabled": False}, "google": {"enabled": True}})
        first = self.policy["agent_research"][0]
        nxt = next_cheaper("agent_research", self.policy, first, **_kw(providers, self.policy))
        self.assertEqual((nxt.provider, nxt.auto), ("google", True))

    def test_research_single_runs_on_anthropic_only(self):
        from worker.models import ProviderUnavailable, choose
        with self.assertRaises(ProviderUnavailable):
            choose("agent_research", self.policy, only=frozenset({"anthropic"}), **_kw(self.providers, self.policy))


class FitTests(unittest.TestCase):
    """A dearer fallback is priced at its own rates before a deep dive starts."""

    def _decision(self, deep_dive: float, spent: float = 1.96):
        from worker.budgets import decide
        return decide(3.0, {"research": 2.65, "scout": 0.10}, {"research": spent}, 0.0, deep_dive_need=deep_dive, session_need=0.10)

    def _switch(self):
        from worker.models import Choice
        from worker.services import Switch
        from worker import fallback
        first, to = Choice("deepseek", "deepseek-flash", "cheap"), Choice("google", "gemini-3.8-flash", "cheap", auto=True)
        r = fallback.ratio(first, to, _table())
        self.assertGreater(r, 1.0, "Gemini 3.8 Flash costs more than DeepSeek Flash at the research mix")
        return Switch("research", "agent_research", ("deepseek",), ("anthropic",), to, r)

    def test_the_13_oct_numbers_fit(self):
        from worker.services import fit
        # $0.69 left; a deep dive usually $0.14, about $0.40 on Gemini at most (the per case cap)
        self.assertIsNone(fit(self._switch(), self._decision(0.138), 0.40))

    def test_a_dearer_fallback_that_does_not_fit_waits(self):
        from worker.services import fit
        why = fit(self._switch(), self._decision(0.40), 6.0)
        self.assertIsNotNone(why)
        self.assertRegex(why, r"^a deep dive on Gemini 3\.8 Flash costs about \$\d+\.\d\d at its rates, more than the \$0\.69 left$")

    def test_the_holder_holds_it_with_those_words(self):
        from worker.live import Live
        from worker.services import Holder
        doc = json.loads(CASES.read_text()) if CASES.exists() else None
        if doc is None:
            self.skipTest("core tree not checked out here")
        current = Live(providers=_providers(doc["cases"][0]["services"]), policy=doc["policy_13_oct"], budget=self._decision(0.40),
                       bundle_budget_usd=6.0)
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            held = Holder().update(_FakeConn(), current, now=1.0)
        self.assertIn("research", held)
        self.assertIn("Deep research waits for an AI service (research: a deep dive on Gemini 3.8 Flash costs about", out.getvalue())
        current.budget = self._decision(0.138)
        current.bundle_budget_usd = 0.40
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            held = Holder().update(_FakeConn(), current, now=1.0)
        self.assertNotIn("research", held)
        self.assertIn("Deep research moved to another AI service: DeepSeek reached its cap and Anthropic is off; deep dives now run on "
                      "Gemini 3.8 Flash.", out.getvalue())


class _FakeConn:
    def __init__(self):
        self.sql: list = []

    def execute(self, sql, args=None):
        self.sql.append((sql, args))

        class R:
            def fetchall(self_inner):
                return []

            def fetchone(self_inner):
                return {"n": 6, "seq": 1, "value": None}
        return R()


class AnnounceTests(unittest.TestCase):
    def test_one_tape_line_names_the_move(self):
        from worker.models import Choice, Skipped
        from worker.services import announce_switch
        conn = _FakeConn()
        skipped = [Skipped(Choice("deepseek", "deepseek-flash", "cheap"), "service over its own cap"),
                   Skipped(Choice("anthropic", "claude-haiku-5-5", "cheap"), "turned off by you")]
        with mock.patch("worker.budgets.next_reset", lambda conn: __import__("datetime").datetime(2026, 10, 14, tzinfo=__import__("datetime").timezone.utc)):
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                self.assertTrue(announce_switch(conn, "research", "agent_research", {}, Choice("google", "gemini-3.8-flash", "cheap", auto=True), skipped))
        sql, args = next((s, a) for s, a in conn.sql if "controls.fallback" in s)
        self.assertIn("'switched'", sql)
        self.assertIn("payload->>'key'", sql, "once per stage per move per budget day")
        payload = json.loads(args[1])
        self.assertEqual(payload["sentence"], "DeepSeek reached its cap and Anthropic is off; deep dives now run on Gemini 3.8 Flash.")
        self.assertEqual((payload["stage"], payload["from"], payload["to"], payload["key"], payload["auto"]),
                         ("research", ["deepseek"], "google", "deepseek>google", True))
        self.assertIn("Deep research: DeepSeek reached its cap", out.getvalue())

    def test_no_line_when_nothing_was_capped(self):
        from worker.models import Choice, Skipped
        from worker.services import announce_switch
        conn = _FakeConn()
        skipped = [Skipped(Choice("anthropic", "claude-haiku-5-5", "cheap"), "turned off by you")]
        self.assertFalse(announce_switch(conn, "research", "agent_research", {}, Choice("google", "gemini-3.8-flash", "cheap"), skipped))
        self.assertEqual(conn.sql, [])


# --- the native loop on Gemini, recorded replies -----------------------------

class _Resp:
    def __init__(self, body: dict, status: int = 200):
        self.status_code = status
        self._body = body
        self.text = json.dumps(body)

    def json(self):
        return self._body


CLAIM = {"claim_id": "project-1", "claim": "The protocol's docs name an audit by a fictional firm.", "component": "project_quality",
         "source_url": "https://example.com/docs", "retrieved_at": "2026-10-13T10:00:00Z", "excerpt": "Audited by Example Audits.",
         "supports": True, "reliability": "primary"}
# Gemini's OpenAI compatible endpoint, as it answers a tool call: an empty
# id and the thought signature in extra_content (both must survive the next turn)
TURN_TOOL = {"id": "gem-1", "choices": [{"finish_reason": "tool_calls", "message": {"role": "assistant", "content": None, "tool_calls": [
    {"id": "", "type": "function", "function": {"name": "evidence_append", "arguments": json.dumps({"claim": CLAIM})},
     "extra_content": {"google": {"thought_signature": "c2lnLTE="}}}]}}],
    "usage": {"prompt_tokens": 1200, "completion_tokens": 80, "total_tokens": 1500}}
FINAL = {"role": "project", "summary": "One audited claim.", "claims": [CLAIM], "unknowns": ["team"]}
TURN_FINAL = {"id": "gem-2", "choices": [{"finish_reason": "stop", "message": {"role": "assistant", "content": json.dumps(FINAL)}}],
              "usage": {"prompt_tokens": 1500, "completion_tokens": 300, "total_tokens": 1800,
                        "prompt_tokens_details": {"cached_tokens": 1000}}}


class GeminiNativeLoopTests(unittest.TestCase):
    def _run(self, replies, *, stop=lambda p: None):
        from worker import prices
        from worker.loops import native
        from worker.models import Choice
        from worker.tools import ToolContext
        prices.set_table(prices.embedded())
        sent: list = []
        queue = list(replies)

        async def apost(client, url, *, seconds, provider="", model="", **kw):
            sent.append((url, json.loads(json.dumps(kw["json"]))))
            return _Resp(queue.pop(0))
        d = Path(tempfile.mkdtemp(prefix="gemini-native-"))
        ctx = ToolContext("run-gemini", d, None, [], replay=True, snapshots={}, market="crypto")
        with mock.patch.object(native.db, "kill_switch_on", lambda conn: False), \
                mock.patch.object(native, "_stop_reason", stop), \
                mock.patch.object(native.call_limits, "apost", apost):
            res = asyncio.run(native.run(Choice("google", "gemini-3.8-flash", "cheap", auto=True), "system", "task",
                                         ("evidence_append",), "RoleReport", ctx, max_turns=6, wall_seconds=120, budget_usd=0.40,
                                         audit=mock.Mock(), role="project", limits=native.Limits()))
        return res, sent, d

    def test_tool_calls_round_trip_and_the_report_validates(self):
        from worker.loops import native
        res, sent, d = self._run([TURN_TOOL, TURN_FINAL])
        self.assertIsNone(res.error)
        self.assertEqual(res.output["role"], "project")
        self.assertEqual(res.output["claims"][0]["claim_id"], "project-1")
        self.assertEqual(sent[0][0], native.ENDPOINTS["google"])
        claim_schema = sent[0][1]["tools"][0]["function"]["parameters"]["properties"]["claim"]
        self.assertIn("source_url", claim_schema["properties"], "Gemini refuses an object with no properties")
        second = sent[1][1]["messages"]
        assistant = next(m for m in second if m["role"] == "assistant")
        call = assistant["tool_calls"][0]
        self.assertEqual(call["id"], "call_1_0", "an empty id is named")
        self.assertEqual(call["extra_content"], {"google": {"thought_signature": "c2lnLTE="}}, "the thought signature goes back")
        tool = next(m for m in second if m["role"] == "tool")
        self.assertEqual(tool["tool_call_id"], "call_1_0")
        self.assertTrue(tool["content"].startswith("recorded project-1"))
        self.assertEqual(len((d / "evidence.jsonl").read_text().splitlines()), 1)
        # every response is a google row; thinking left out of completion_tokens is counted as output
        self.assertEqual([(r.provider, r.model) for r in res.rows], [("google", "gemini-3.8-flash")] * 2)
        self.assertEqual((res.rows[0].output, res.rows[0].thoughts), (300, 220))
        self.assertEqual((res.rows[1].uncached_input, res.rows[1].cache_read, res.rows[1].output), (500, 1000, 300))
        self.assertTrue(all(r.cost_usd is not None for r in res.rows), "priced at Gemini 3.8 Flash's rates")

    def test_its_own_cap_mid_session_stops_it_for_the_next_service(self):
        from worker import fallback
        calls = {"n": 0}

        def stop(provider):
            calls["n"] += 1
            return fallback.CAP_STOP if calls["n"] > 1 else None
        res, sent, d = self._run([TURN_TOOL], stop=stop)
        self.assertEqual(len(sent), 1, "no call after the cap")
        self.assertTrue(res.hard_stop)
        self.assertEqual(res.error, "google: service over its own cap")
        self.assertTrue(res.output["partial"], "the claim it recorded is kept for the next session")


class GeminiOneShotTests(unittest.TestCase):
    def test_room_to_think_and_a_plain_error_when_it_thinks_it_all_away(self):
        from worker import oneshot
        seen = {}

        def post(url, *, seconds, provider, model, headers, json):
            seen.update(json)
            return _Resp({"candidates": [{"finishReason": "MAX_TOKENS", "content": {"parts": [{"text": "", "thought": True}]}}],
                          "usageMetadata": {"promptTokenCount": 100, "candidatesTokenCount": 0, "thoughtsTokenCount": 24000}})
        with mock.patch.object(oneshot.calls, "post", post), mock.patch("worker.live.guard", lambda p: None):
            with self.assertRaises(oneshot.OneShotError) as cm:
                oneshot._complete_once(__import__("worker.models", fromlist=["Choice"]).Choice("google", "gemini-3.8-flash", "cheap"),
                                       "system", "user", 8000, 30, None, True)
        self.assertEqual(seen["generationConfig"]["maxOutputTokens"], 24000)
        self.assertIn("ran out of tokens while reasoning", str(cm.exception))
        self.assertIsNotNone(cm.exception.usage, "the thinking it did is still billed")


# --- a deep dive's role moves on when its service reaches its own cap --------

class MidDiveTests(unittest.TestCase):
    def test_the_role_moves_to_the_next_service_with_its_evidence(self):
        from worker import fallback, live, pipeline
        from worker.agents import load_registry
        from worker.loops import LedgerRow, LoopResult
        from worker.models import load_policy
        from worker.config import SETTINGS
        from datetime import datetime, timezone
        from decimal import Decimal
        SETTINGS.workspace = Path(tempfile.mkdtemp(prefix="mid-dive-"))
        raw = json.loads(CASES.read_text())["policy_13_oct"] if CASES.exists() else None
        if raw is None:
            self.skipTest("core tree not checked out here")
        policy = load_policy(override=raw)
        providers = _providers({"deepseek": {"enabled": True, "daily_cap": 2.0, "spent_today": 1.95}, "anthropic": {"enabled": False},
                                "google": {"enabled": True, "daily_cap": 2.0, "spent_today": 0.11}})
        live.CURRENT = live.Live(providers=providers, bundle_budget_usd=0.40, run_budget_usd=0.10)
        runs: list = []
        finished: list = []
        sessions: list = []

        def start_run(conn, job_id, model, version, subject_id, **kw):
            runs.append((kw["provider"], model))
            return f"run-{len(runs)}"

        def finish_run(conn, run_id, job_id, status, rows, turns, report, error, **kw):
            finished.append((run_id, status, error, [(r.provider, r.model) for r in rows]))

        async def native_run(choice, system, task, tools, schema, ctx, *, budget_usd, **kw):
            sessions.append((choice.provider, budget_usd, task))
            row = LedgerRow(choice.provider, choice.model, datetime.now(timezone.utc), {}, cost_usd=Decimal("0.03"))
            if choice.provider == "deepseek":
                (ctx.run_dir / "evidence.jsonl").write_text(json.dumps(CLAIM) + "\n")
                providers["deepseek"].spent_today = 2.01   # its own cap, reached mid dive
                return LoopResult({"role": "project", "summary": "", "claims": [CLAIM], "partial": True}, 3,
                                  f"deepseek: {fallback.CAP_STOP}", [row], partial=True, hard_stop=True)
            self.assertEqual((ctx.run_dir / "evidence.jsonl").read_text().strip(), json.dumps(CLAIM), "the claim came over")
            return LoopResult(FINAL, 2, None, [row])

        _, kw = _resolution(providers, policy)
        with mock.patch.object(pipeline.db, "start_run", start_run), mock.patch.object(pipeline.db, "finish_run", finish_run), \
                mock.patch.object(pipeline.db, "cool_provider", lambda *a: self.fail("a cap is not an outage")), \
                mock.patch.object(pipeline, "ledger_sink", lambda *a: contextlib.nullcontext()), \
                mock.patch.object(pipeline, "Audit", mock.Mock()), \
                mock.patch.object(pipeline.live, "resolution", lambda conn: (policy, dict(kw))), \
                mock.patch.object(pipeline.native_loop, "run", native_run), contextlib.redirect_stdout(io.StringIO()):
            spec = load_registry(overrides=False)["project"]
            run_id, res, _ = asyncio.run(pipeline._run_role(None, "b-1", "j-1", {"name": "Fictional"}, None, spec, policy, 1.0))
        self.assertEqual(runs, [("deepseek", "deepseek-flash"), ("google", "gemini-3.8-flash")], "each part is its own run with its own model")
        self.assertEqual(run_id, "run-2")
        self.assertTrue(res.ok)
        self.assertEqual(finished[0][1:3], ("failed", "deepseek: service over its own cap; the role moves to the next AI service with room"))
        self.assertEqual([f[3] for f in finished], [[("deepseek", "deepseek-flash")], [("google", "gemini-3.8-flash")]], "the ledger names each model")
        self.assertAlmostEqual(sessions[1][1], sessions[0][1] - 0.03, places=6, msg="the role's budget less what the first session spent")
        self.assertIn("stopped when DeepSeek reached its own daily cap", sessions[1][2])
        self.assertIn("[moved]", (SETTINGS.workspace / "runs" / "run-2" / "transcript.log").read_text())

    def test_with_no_service_left_the_bundle_waits(self):
        from worker import pipeline
        calls: list = []
        with mock.patch.object(pipeline.db, "finish_bundle", lambda *a, **k: calls.append(("bundle",) + a[2:])), \
                mock.patch.object(pipeline.db, "requeue_job", lambda *a, **k: calls.append(("requeue",) + a[1:])), \
                mock.patch.object(pipeline.db, "park_job", lambda *a, **k: self.fail("a cap is not a bill")):
            self.assertTrue(pipeline.provider_stop(None, "j-1", "b-1", "google: service over its own cap", "research"))
        self.assertEqual(calls[0][:2], ("bundle", "waiting"))
        self.assertTrue(calls[1][3].startswith("waiting: research: google: service over its own cap"))


def _resolution(providers, policy):
    kw = _kw(providers, policy)
    return policy, kw


# --- against Postgres: the claim, the tape line ------------------------------

@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="fallback-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)
        cls.raw = json.loads(CASES.read_text())["policy_13_oct"]

    def setUp(self):
        # provider choice only asks whether a key is there; nothing is called,
        # so a stand-in lets these run on a machine with no provider key
        keys = {f"{k}_API_KEY": "fake-provider-key" for k in ("ANTHROPIC", "GEMINI", "DEEPSEEK")}
        keys.update({f"{k}_API_KEY_FILE": "" for k in ("ANTHROPIC", "GEMINI", "DEEPSEEK")})
        stub = mock.patch.dict(os.environ, keys)
        stub.start()
        self.addCleanup(stub.stop)
        self.saved = replay.save_state(self.conn)
        self.caps = {r["provider"]: (r["daily_cap_usd"], r["monthly_cap_usd"])
                     for r in self.conn.execute("select provider, daily_cap_usd, monthly_cap_usd from provider_settings").fetchall()}
        self.tag = uuid.uuid4().hex[:10]
        self._clean()
        self.conn.execute("update budgets set daily_usd = 3, per_session_usd = 0.10, per_bundle_usd = 0.40, at_cap = 'wait' where id = 1")
        self.conn.execute("""insert into settings (key, value) values ('budget_research', '{"usd": 2.65}')
                             on conflict (key) do update set value = excluded.value""")
        for p in ("deepseek", "anthropic", "google"):
            self.conn.execute("insert into provider_settings (provider) values (%s) on conflict do nothing", (p,))
        self.conn.execute("update provider_settings set enabled = true, daily_cap_usd = 2.00, monthly_cap_usd = null where provider = 'deepseek'")
        self.conn.execute("update provider_settings set enabled = false, daily_cap_usd = null, monthly_cap_usd = null where provider = 'anthropic'")
        self.conn.execute("update provider_settings set enabled = true, daily_cap_usd = 2.00, monthly_cap_usd = null where provider = 'google'")
        self.conn.execute("update model_policy_versions set active = false where active")
        self.conn.execute("insert into model_policy_versions (policy, active, author, source) values (%s, true, 'test', 'fallback')",
                          (json.dumps(self.raw),))
        self._spend("research", 1.96, "deepseek")
        self._spend("scout", 0.13, "deepseek")
        self._spend("scout", 0.11, "google")

    def tearDown(self):
        self._clean()
        for p, (d, m) in self.caps.items():
            self.conn.execute("update provider_settings set daily_cap_usd = %s, monthly_cap_usd = %s where provider = %s", (d, m, p))
        self.conn.execute("delete from model_policy_versions where author = 'test' and source = 'fallback'")
        replay.restore_state(self.conn, self.saved)

    def _clean(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key like 'budget!_%' escape '!' or key like 'pause!_%' escape '!' or key = 'ai_fallback'")
        self.conn.execute("delete from cost_ledger where day_utc >= (now() at time zone 'UTC')::date - 2")
        self.conn.execute("delete from events where topic = 'controls.fallback'")

    def _job(self, kind: str, status: str = "queued") -> str:
        return self.conn.execute("""insert into jobs (kind, subject, priority, status, queued_by) values (%s, %s, 3, %s, 'you') returning id::text""",
                                 (kind, json.dumps({"tag": self.tag}), status)).fetchone()["id"]

    def _spend(self, kind: str, usd: float, provider: str) -> None:
        job = self._job(kind, "done")
        self.conn.execute("""insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, cost_usd)
                             values (%s, 'other', %s, 'm', now(), '{}', %s)""", (job, provider, usd))

    def _claim(self, holder):
        from worker import db, live
        current = live.load(self.conn)
        _, held = db.paused(self.conn)
        held = held | current.budget.skip
        with contextlib.redirect_stdout(io.StringIO()):
            held = held | holder.update(self.conn, current, quiet=held)
        return db.claim_job(self.conn, "test", skip=held), current

    def test_the_deep_dive_is_claimed_and_resolves_to_gemini(self):
        from worker import live
        from worker.models import choose
        from worker.services import Holder
        research = self._job("research")
        job, current = self._claim(Holder())
        self.assertEqual(str(job["id"]), research, "Gemini has room: the deep dive is not held")
        current.job_kind = "research"
        policy, kw = live.resolution(self.conn)
        with contextlib.redirect_stdout(io.StringIO()):
            c = choose("agent_research", policy, **kw)
            choose("contrarian", policy, **kw)
        self.assertEqual((c.provider, c.model), ("google", "gemini-3.8-flash"))
        rows = self.conn.execute("select verb, actor, entity_id, payload from events where topic = 'controls.fallback'").fetchall()
        self.assertEqual(len(rows), 1, "one tape line per stage per move per day")
        self.assertEqual((rows[0]["verb"], rows[0]["actor"], rows[0]["entity_id"]), ("switched", "Budget", "research"))
        self.assertEqual(rows[0]["payload"]["sentence"], "DeepSeek reached its cap and Anthropic is off; deep dives now run on Gemini 3.8 Flash.")

    def test_held_when_gemini_reaches_its_cap_too_and_when_the_setting_is_off(self):
        from worker.services import Holder
        self._job("research")
        self.conn.execute("update provider_settings set daily_cap_usd = 0.10 where provider = 'google'")
        job, _ = self._claim(Holder())
        self.assertIsNone(job)
        self.conn.execute("update provider_settings set daily_cap_usd = 2.00 where provider = 'google'")
        self.conn.execute("insert into settings (key, value) values ('ai_fallback', 'false') on conflict (key) do update set value = excluded.value")
        job, _ = self._claim(Holder())
        self.assertIsNone(job, "with the setting off the step's own list alone decides")

    def test_a_dearer_fallback_that_does_not_fit_waits(self):
        from worker.services import Holder
        self._job("research")
        # the research budget has $0.20 left; a deep dive usually costs $0.10
        # on DeepSeek Flash, about three times that on Gemini 3.8 Flash
        self.conn.execute("""update settings set value = '{"usd": 2.16}' where key = 'budget_research'""")
        h = Holder()
        with mock.patch("worker.budgets.deep_dive_need", lambda conn, per_bundle: 0.10):
            job, current = self._claim(h)
        self.assertNotIn("research", current.budget.skip, "at DeepSeek's rates it would fit")
        self.assertIsNone(job, "on Gemini a deep dive would cost more than the $0.20 left")
        self.assertRegex(h.held["research"].fit, r"^a deep dive on Gemini 3\.8 Flash costs about \$0\.3\d at its rates, more than the \$0\.20 left$")
        # a larger budget: it fits at Gemini's rates too
        self.conn.execute("""update settings set value = '{"usd": 2.65}' where key = 'budget_research'""")
        with mock.patch("worker.budgets.deep_dive_need", lambda conn, per_bundle: 0.10):
            job, _ = self._claim(h)
        self.assertIsNotNone(job)
