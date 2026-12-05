"""The 9 Oct 2026 spend review: about 10 USD in 10 to 20 minutes, most of
it on research sessions that failed and paid anyway. Every model reply here
is scripted (tests/spend_sim.py) or recorded (tests/scripted.py); nothing
reaches an AI service.

Without MANDATE_RESEARCH_TEST_DSN only the pure tests run; the bundle tests (resume
on retry, out of credit parks the job) need a throwaway Postgres."""
from __future__ import annotations

import asyncio
import json
import tempfile
import unittest
import uuid
from decimal import Decimal
from pathlib import Path
from unittest import mock

from tests import scripted as replay
from tests.spend_sim import OFF_PEAK, Scripted, price_usages, simulate

DSN = replay.safe_dsn()


def _limits(session=15, turn=3, chars=12000):
    from worker.loops.native import Limits
    return Limits(session, turn, chars)


def _is_stub(s: str) -> bool:
    from worker.loops.native import STUB_MARK
    m = json.loads(s)
    return m.get("role") == "tool" and (m.get("content") or "").endswith(STUB_MARK)


class PruningTests(unittest.TestCase):
    """Item 5: a 12 turn session, three 12,000 character fetches a turn."""

    def test_input_tokens_stay_bounded_and_far_below_unpruned(self):
        before = simulate(Scripted(), limits=_limits(999, 999, 12000), keep_recent=10 ** 6)
        after = simulate(Scripted(), limits=_limits(15, 3, 12000))
        self.assertEqual(before.dispatched.count("fetch"), 36)
        self.assertEqual(after.dispatched.count("fetch"), 15)
        # measured: 826,509 input tokens before; 99,062 after (12,000
        # characters shown; research ends on the turn whose fetches are all
        # past the cap); 262,209 with the one turn window alone, no caps
        self.assertGreater(before.input_tokens, 800_000)
        self.assertLess(after.input_tokens, 110_000)
        self.assertLess(after.input_tokens, before.input_tokens * 0.15)
        pruned_only = simulate(Scripted(), limits=_limits(999, 999, 12000))
        self.assertEqual(pruned_only.script.research_turns, 12)
        self.assertLess(pruned_only.input_tokens, 280_000)
        # and in money, at the peak tier: cheaper on every model
        for provider, model in (("deepseek", "deepseek-v4-pro"), ("deepseek", "deepseek-flash"), ("anthropic", "claude-haiku-5-5")):
            self.assertLess(after.cost(provider, model), before.cost(provider, model), model)
        self.assertIsNotNone(after.result.output)

    def test_a_two_turn_window_cost_more_than_no_pruning(self):
        """Why the window is one turn: with two, every page was billed
        uncached twice and the cache rarely hit."""
        none = simulate(Scripted(), limits=_limits(999, 999, 12000), keep_recent=10 ** 6)
        two = simulate(Scripted(), limits=_limits(999, 999, 12000), keep_recent=2)
        one = simulate(Scripted(), limits=_limits(999, 999, 12000), keep_recent=1)
        pro = ("deepseek", "deepseek-v4-pro")
        self.assertGreater(two.cost(*pro), none.cost(*pro))
        self.assertLess(one.cost(*pro), none.cost(*pro))

    def test_prompt_cache_prefix_is_byte_identical_up_to_the_new_stubs(self):
        # no fetch cap here, so the session runs all 12 turns
        s = simulate(Scripted(), limits=_limits(999, 999, 12000))
        research = [r for r, b in zip(s.script.requests, s.script.bodies) if "response_format" not in b]
        self.assertEqual(len(research), 13)
        stubbed_somewhere = False
        for prev, cur in zip(research, research[1:]):
            first = next((i for i, (a, b) in enumerate(zip(prev, cur)) if a != b), len(prev))
            self.assertEqual(cur[:first], prev[:first])
            # the only change to what was sent before is that full tool
            # results became stubs; everything after is new
            for k in range(first, len(prev)):
                if cur[k] != prev[k]:
                    self.assertTrue(_is_stub(cur[k]) and not _is_stub(prev[k]), f"message {k} changed and is not a new stub")
                    stubbed_somewhere = True
            # an old stub never changes again
            self.assertTrue(all(cur[k] == prev[k] for k in range(first) if _is_stub(prev[k])))
        self.assertTrue(stubbed_somewhere)
        # so each message is billed uncached about once: the uncached total
        # stays near the size of every distinct message sent (plus the tool
        # definitions on the first call), where a two turn window paid for
        # every page twice
        distinct = sum(len(m) for m in {m for r in research for m in r}) / 4
        uncached = s.input_tokens - s.cached_tokens
        self.assertLess(uncached, distinct * 1.1)
        two = simulate(Scripted(), limits=_limits(999, 999, 12000), keep_recent=2)
        self.assertGreater(two.input_tokens - two.cached_tokens, distinct * 1.5)


class FinalAnswerTests(unittest.TestCase):
    """Item 1: the final answer never wastes the session."""

    def test_reformat_call_is_compact_and_says_json(self):
        from worker.loops.finalize import FINAL_MAX_TOKENS
        s = simulate(Scripted(turns=6, answer_in_loop="prose"), limits=_limits(15, 3, 12000))
        finals = [b for b in s.script.bodies if "response_format" in b]
        self.assertEqual(len(finals), 1)
        body = finals[0]
        self.assertEqual([m["role"] for m in body["messages"]], ["system", "user"])
        self.assertIn("json", body["messages"][1]["content"].lower())
        self.assertEqual(body["max_tokens"], FINAL_MAX_TOKENS)
        self.assertEqual(body["thinking"], {"type": "disabled"})
        for i in range(1, 7):
            self.assertIn(f'"project-{i}"', body["messages"][1]["content"])  # its own evidence
        self.assertNotIn("supply", body["messages"][1]["content"])          # no fetched page
        last_research = len(json.dumps(s.script.bodies[-2]["messages"]))
        self.assertLess(len(json.dumps(body["messages"])), last_research / 1.5)
        self.assertIsNotNone(s.result.output)
        self.assertFalse(s.result.partial)
        self.assertIsNone(s.result.error)

    def test_truncated_answer_is_asked_for_once_more_in_short_form(self):
        s = simulate(Scripted(turns=4, answer_in_loop="prose", final=["truncate", "json"]), limits=_limits())
        finals = [b for b in s.script.bodies if "response_format" in b]
        self.assertEqual(len(finals), 2)
        self.assertIn("SHORT form", finals[1]["messages"][1]["content"])
        self.assertIsNotNone(s.result.output)
        self.assertFalse(s.result.partial)

    def test_a_failed_final_format_keeps_the_evidence_as_a_partial_report(self):
        s = simulate(Scripted(turns=4, answer_in_loop="prose", final=["prose", "prose"]), limits=_limits())
        self.assertEqual(len([b for b in s.script.bodies if "response_format" in b]), 2)
        out = s.result.output
        self.assertIsNotNone(out)
        self.assertTrue(out["partial"] and s.result.partial and s.result.ok)
        self.assertEqual([c["claim_id"] for c in out["claims"]], ["project-1", "project-2", "project-3", "project-4"])
        self.assertIn("no JSON object", out["stopped_because"])
        self.assertTrue(s.result.error.startswith("partial:"))

    def test_long_reports_are_trimmed_not_refused(self):
        from worker.schemas import CLAIM_CHARS, MAX_CLAIMS, SUMMARY_CHARS, RoleReport
        from tests.spend_sim import claim
        long = claim("project", 1) | {"claim": "x" * 5000, "excerpt": "y" * 5000}
        r = RoleReport.model_validate({"role": "project", "summary": "s" * 9000, "claims": [long] * 30, "unknowns": ["u"] * 40})
        self.assertEqual(len(r.claims), MAX_CLAIMS)
        self.assertLessEqual(len(r.summary), SUMMARY_CHARS)
        self.assertLessEqual(len(r.claims[0].claim), CLAIM_CHARS)
        self.assertLessEqual(len(r.unknowns), 8)
        from worker.schemas import json_schema
        self.assertNotIn("partial", json.dumps(json_schema("RoleReport")))  # the model never sets it


class StopTests(unittest.TestCase):
    """Item 3: stop a session before it burns money for nothing."""

    def test_budget_stop_is_checked_before_each_call_and_leaves_room_for_the_report(self):
        from worker.loops import counted
        budget = 0.05
        s = simulate(Scripted(turns=12), limits=_limits(15, 3, 12000), budget_usd=budget)
        self.assertLess(s.script.research_turns, 12)
        self.assertLessEqual(counted(s.result.rows), Decimal(str(budget)))
        self.assertIsNotNone(s.result.output)           # it still wrote its report
        self.assertEqual(len([b for b in s.script.bodies if "response_format" in b]), 1)

    def test_budget_too_small_for_a_final_call_keeps_the_evidence(self):
        from worker.loops import counted
        # 0.025 USD is one research turn and the final answer at DeepSeek's
        # off-peak price; at the peak price it buys no research turn at all,
        # so the clock is pinned to off-peak rather than the time of day
        budget = 0.025
        s = simulate(Scripted(turns=12), limits=_limits(15, 3, 12000), budget_usd=budget, now=OFF_PEAK)
        self.assertLessEqual(counted(s.result.rows), Decimal(str(budget)))
        self.assertIsNotNone(s.result.output)
        self.assertGreaterEqual(s.script.research_turns, 1)

    def test_out_of_credit_ends_the_session_at_once_and_keeps_the_evidence(self):
        s = simulate(Scripted(turns=12, error_at=4), limits=_limits())
        self.assertEqual(len(s.script.bodies), 4)        # nothing after the 402, not even a final answer
        self.assertTrue(s.result.hard_stop)
        self.assertFalse(s.result.ok)
        self.assertIn("402", s.result.error)
        from worker.models import outage_class
        self.assertEqual(outage_class(s.result.error), "billing")
        self.assertTrue(s.result.output["partial"])
        self.assertEqual(len(s.result.output["claims"]), 3)

    def test_calls_without_usage_count_their_estimate_against_the_budget(self):
        from worker.loops import counted
        budget = 0.15
        s = simulate(Scripted(turns=12, no_usage=True), limits=_limits(), budget_usd=budget)
        self.assertTrue(all(r.cost_usd is None and r.estimated_usd > 0 for r in s.result.rows))
        self.assertLess(len(s.script.bodies), 6)
        self.assertLessEqual(counted(s.result.rows), Decimal(str(budget)))

    def test_fetches_are_capped_per_turn_and_per_session(self):
        s = simulate(Scripted(turns=6, fetches=5), limits=_limits(8, 3, 6000))
        self.assertEqual(s.dispatched.count("fetch"), 8)
        # never more than three in one turn: 3, 3, 2, then a turn of only
        # refusals ends research
        per_turn = [len(t.split()) for t in " ".join(s.dispatched).split("evidence_append")][:-1]
        self.assertEqual(per_turn, [3, 3, 2, 0])
        self.assertEqual(s.script.research_turns, 4)
        last = [json.loads(m) for m in s.script.requests[-2] if json.loads(m).get("role") == "tool"]
        self.assertEqual(sum(1 for m in last if (m.get("content") or "").startswith("refused:")), 2 + 2 + 3)

    def test_a_turn_of_only_refused_fetches_ends_research(self):
        s = simulate(Scripted(turns=12, fetches=3), limits=_limits(6, 3, 6000))
        self.assertEqual(s.dispatched.count("fetch"), 6)
        self.assertEqual(s.script.research_turns, 3)     # the third turn's fetches were all refused: research ends
        self.assertIsNotNone(s.result.output)
        self.assertFalse(s.result.partial)

    def test_the_session_is_told_its_allowance(self):
        s = simulate(Scripted(turns=1), limits=_limits(15, 3, 6000))
        first = s.script.bodies[0]["messages"][1]["content"]
        self.assertIn("at most 15 page fetches in all and 3 per turn", first)
        self.assertIn("6000 characters", first)


class JsonWordTests(unittest.TestCase):
    def test_ensure_json_word(self):
        from worker.loops.finalize import ensure_json_word
        msgs = [{"role": "system", "content": "Be brief."}, {"role": "user", "content": "Summarise."}]
        ensure_json_word(msgs)
        self.assertIn("json", msgs[1]["content"].lower())
        kept = [{"role": "system", "content": "Answer in JSON."}, {"role": "user", "content": "Go."}]
        self.assertEqual(ensure_json_word(kept)[1]["content"], "Go.")

    def test_oneshot_deepseek_request_always_says_json(self):
        from worker import oneshot
        seen = {}

        class R:
            status_code = 200
            text = ""

            def json(self):
                return {"id": "x", "choices": [{"message": {"content": "{}"}, "finish_reason": "stop"}], "usage": {}}

        def post(url, headers=None, json=None, timeout=None):  # noqa: A002
            seen["body"] = json
            return R()
        with mock.patch.object(oneshot.httpx, "post", post):
            oneshot._openai_compat("https://api.deepseek.com/chat/completions", "<KEY>", "deepseek-flash",
                                   "You are the synthesis.", "Write the report.", 100, 10)
        body = seen["body"]
        self.assertEqual(body["response_format"], {"type": "json_object"})
        self.assertTrue(any("json" in m["content"].lower() for m in body["messages"]))


class BudgetShareTests(unittest.TestCase):
    def test_a_role_never_gets_more_than_the_per_session_budget(self):
        from worker import live
        from worker.agents import load_registry
        from worker.pipeline import role_budget
        reg = load_registry(overrides=False)
        live.CURRENT.bundle_budget_usd, live.CURRENT.run_budget_usd = 0.40, 0.10
        self.assertAlmostEqual(role_budget(reg["project"]), 0.09)        # 0.22 of 0.40, under 0.10
        live.CURRENT.bundle_budget_usd = 6.0
        self.assertAlmostEqual(role_budget(reg["project"]), 0.10)        # 1.32 share, capped at 0.10

    def test_new_installs_start_at_fifty_cents_a_session(self):
        from worker import live
        self.assertEqual(live.DEFAULT_RUN_BUDGET_USD, "0.50")
        self.assertEqual(live.KNOB_DEFAULTS["research_fetch_cap_session"], 15)
        self.assertEqual(live.KNOB_DEFAULTS["research_fetch_cap_turn"], 3)
        self.assertEqual(live.KNOB_DEFAULTS["research_fetch_chars"], 6000)


# --- item 6: what a deep dive costs ---

def deep_dive(provider: str, model: str, *, after: bool = True) -> dict[str, Decimal]:
    """A deep dive's cost by the token bounds of the simulated sessions:
    four researchers (12 turns, three pages a turn), the Contrarian (9
    turns), Synthesis (one call: its input built from the sessions'
    reports, 8,000 output tokens of reasoning and report) and the Scout (the
    live average: about 1,000 tokens in and out). Peak tier throughout.

    Before: no pruning, 20,000 characters a page (the fetch limit then), no
    fetch caps, each claim twice in Synthesis's input. After: the defaults
    (15 pages a session, 3 a turn, 6,000 characters, one turn window)."""
    from worker.pipeline import _for_synthesis
    from worker.loops.native import Limits
    if after:
        limits, keep, page_chars = Limits(15, 3, 6000), None, 12000
    else:
        limits, keep, page_chars = Limits(999, 999, 20000), 10 ** 6, 20000
    out: dict[str, Decimal] = {}
    reports: dict[str, dict] = {}
    for role in ("project", "social", "narrative", "onchain"):
        s = simulate(Scripted(role=role, page_chars=page_chars), limits=limits, keep_recent=keep)
        out[role] = price_usages(s.script.usages, provider, model)
        reports[role] = s.result.output
    c = simulate(Scripted(role="contrarian", turns=9, page_chars=page_chars), limits=limits, keep_recent=keep)
    out["contrarian"] = price_usages(c.script.usages, provider, model)
    claims = [cl for r in reports.values() for cl in r["claims"]]
    role_part = {k: (_for_synthesis(v) if after else v) for k, v in reports.items()}
    user = json.dumps({"role_reports": role_part, "contrarian": c.result.output, "bundle_claims": claims})
    from worker.agents import load_registry
    sys_chars = len(load_registry(overrides=False)["synthesis"].system_prompt) + 6400  # plus the Report schema
    synth_in = (len(user) + sys_chars) // 4
    out["synthesis"] = price_usages([{"prompt_tokens": synth_in, "prompt_cache_hit_tokens": 0, "prompt_cache_miss_tokens": synth_in,
                                      "completion_tokens": 8000}], provider, model)
    out["scout"] = price_usages([{"prompt_tokens": 1000, "prompt_cache_hit_tokens": 0, "prompt_cache_miss_tokens": 1000,
                                  "completion_tokens": 1000}], provider, model)
    out["total"] = sum(out.values(), Decimal(0))
    return out


class DeepDiveCostTests(unittest.TestCase):
    """The operator's target: research costs cents. A full deep dive under
    0.25 USD on deepseek-flash and under 0.10 USD on claude-haiku-5-5."""

    def test_deep_dive_cost_targets(self):
        flash = deep_dive("deepseek", "deepseek-flash")
        haiku = deep_dive("anthropic", "claude-haiku-5-5")
        pro = deep_dive("deepseek", "deepseek-v4-pro")
        pro_before = deep_dive("deepseek", "deepseek-v4-pro", after=False)
        print("\ndeep dive (USD, peak):", {k: {r: round(float(v), 4) for r, v in d.items()} for k, d in
                                          (("flash", flash), ("haiku", haiku), ("pro", pro), ("pro_before", pro_before))})
        self.assertLess(flash["total"], Decimal("0.25"))
        self.assertLess(haiku["total"], Decimal("0.10"))
        self.assertLess(pro["total"], pro_before["total"] / 2)


# --- item 2 and the billing stop, through the real bundle ---

@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class BundleRetryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="spend-bundle-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        from worker.config import SETTINGS
        SETTINGS.workspace = self.workspace
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")

    def tearDown(self):
        replay.restore_state(self.conn, self.saved)

    def _subject_job(self) -> tuple[str, str, dict]:
        tag = uuid.uuid4().hex[:10]
        # a watched chain: on TRON the wallet role is now skipped by the capability check
        subject = {"kind": "protocol", "chain": "solana", "identifier": f"strx-{tag}", "name": "Example Staked Token"}
        sid = self.conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('protocol', 'solana', %s, %s, 'candidate')
                                   returning id::text""", (subject["identifier"], subject["name"])).fetchone()["id"]
        jid = self.conn.execute("insert into jobs (kind, subject, priority, subject_id) values ('research', %s, 2, %s) returning id::text",
                                (json.dumps(subject), sid)).fetchone()["id"]
        return jid, sid, subject

    def _recorded_output(self, role: str) -> dict:
        replies = json.loads((replay.FIXTURES / "replies.json").read_text())[role]
        final = replies[-1] if isinstance(replies, list) else replies
        from worker.schemas import RoleReport
        return RoleReport.model_validate(json.loads(final["choices"][0]["message"]["content"])).model_dump()

    def test_retry_resumes_the_bundle_and_runs_only_the_failed_roles(self):
        """The JustLend sTRX case (job e707675b, 9 Oct 2026): project and
        social finished, narrative and onchain failed on a truncated answer,
        and the retry ran all four again."""
        from worker import db
        from worker.agents import load_registry
        reg = load_registry()
        jid, sid, subject = self._subject_job()
        bundle = db.start_bundle(self.conn, sid, jid, 15, {n: reg[n].agent_version for n in reg})
        for role in ("project", "social"):
            run = db.start_run(self.conn, jid, "deepseek-v4-pro", reg[role].agent_version, sid, bundle_id=bundle, role=role,
                               provider="deepseek", loop="native")
            out = self._recorded_output(role)
            db.finish_run(self.conn, run, None, "done", [], 17, out, None)
            db.record_evidence(self.conn, run, subject, [c for c in out["claims"] if c["component"] in reg[role].components], sid, role=role)
        for role in ("narrative", "onchain"):
            run = db.start_run(self.conn, jid, "deepseek-v4-pro", reg[role].agent_version, sid, bundle_id=bundle, role=role,
                               provider="deepseek", loop="native")
            db.finish_run(self.conn, run, None, "failed", [], 8, None, "no JSON object in the final answer (final answer truncated at 16000 tokens)")
        db.finish_bundle(self.conn, bundle, "failed", "2 researcher(s) failed, 24 claims", failed_at="research")
        self.conn.execute("update jobs set status = 'queued', error = null where id = %s", (jid,))

        with replay.recorded() as rec:
            jobs = replay.run_queue(self.conn)
        self.assertEqual(rec.refused, [])
        self.assertEqual([(j["id"], j["status"]) for j in jobs], [(jid, "done")], jobs)
        self.assertEqual(sorted(set(rec.calls)), ["contrarian", "narrative", "onchain", "synthesis"])
        self.assertNotIn("project", rec.calls)
        self.assertNotIn("social", rec.calls)
        bundles = self.conn.execute("select id::text, status from run_bundles where job_id = %s", (jid,)).fetchall()
        self.assertEqual([(b["id"], b["status"]) for b in bundles], [(bundle, "done")])
        per_role = self.conn.execute("""select role, count(*) as n from runs where bundle_id = %s group by role""", (bundle,)).fetchall()
        self.assertEqual({r["role"]: r["n"] for r in per_role},
                         {"project": 1, "social": 1, "narrative": 2, "onchain": 2, "contrarian": 1, "synthesis": 1})
        self.assertIsNotNone(self.conn.execute("select 1 from reports where bundle_id = %s", (bundle,)).fetchone())

    def test_out_of_credit_parks_the_job_and_the_retry_runs_only_what_is_missing(self):
        import httpx
        from worker import db
        jid, sid, _ = self._subject_job()

        def billing_for(role_name):
            """recorded replies, except `role_name` gets DeepSeek's 402"""
            def install(rec):
                class C:
                    def __init__(self, *a, **k):
                        pass

                    async def __aenter__(self):
                        return self

                    async def __aexit__(self, *exc):
                        return False

                    async def post(self, url, *a, json=None, **k):  # noqa: A002
                        system = next((m["content"] for m in json["messages"] if m["role"] == "system"), "")
                        if rec.by_prompt.get(system.strip()) == role_name:
                            rec.calls.append(role_name + ":402")
                            return _R(402, {"error": {"message": "Insufficient Balance"}})
                        return _R(200, rec.answer(str(url), json))
                return C
            return install

        with replay.recorded() as rec:
            httpx.AsyncClient = billing_for("onchain")(rec)
            jobs = replay.run_queue(self.conn, max_jobs=1)
        self.assertEqual(jobs[0]["status"], "queued")
        job = self.conn.execute("select parked_at, error, attempts from jobs where id = %s", (jid,)).fetchone()
        self.assertIsNotNone(job["parked_at"])
        self.assertIn("Insufficient Balance", job["error"])
        self.assertEqual(job["attempts"], 0)
        self.assertNotIn("contrarian", rec.calls)
        self.assertNotIn("synthesis", rec.calls)
        self.assertEqual(rec.calls.count("onchain:402"), 1)  # ended at once, no retry
        b = self.conn.execute("select id::text, status from run_bundles where job_id = %s", (jid,)).fetchone()
        self.assertEqual(b["status"], "waiting")
        ps = self.conn.execute("select cooldown_kind from provider_status where provider = 'deepseek'").fetchone()
        self.assertEqual(ps["cooldown_kind"], "billing")

        # the operator tops up: the provider is released and the job unparks
        db.mark_provider_available(self.conn, "deepseek")
        self.conn.execute("update provider_status set available = true, cooldown_until = null, cooldown_kind = null, updated_at = now() + interval '1 second'")
        self.assertGreaterEqual(db.unpark_jobs(self.conn), 1)
        with replay.recorded() as rec2:
            jobs = replay.run_queue(self.conn)
        self.assertEqual([(j["id"], j["status"]) for j in jobs], [(jid, "done")], jobs)
        self.assertEqual(sorted(set(rec2.calls)), ["contrarian", "onchain", "synthesis"])
        self.assertEqual(self.conn.execute("select count(*) as n from run_bundles where job_id = %s", (jid,)).fetchone()["n"], 1)


class _R:
    def __init__(self, status: int, data: dict):
        self.status_code = status
        self._data = data
        self.text = json.dumps(data)

    def json(self):
        return self._data


if __name__ == "__main__":
    unittest.main()
