"""The thesis engine on a stub model: compile, the freeze, the stored
thesis and its note, and the monitor's persistence. No network, no AI."""
import copy
from datetime import datetime, timedelta, timezone

import pytest

from mandate_worker.facts import book, cache
from mandate_worker.facts import llm as facts_llm
from mandate_worker.thesis import engine, monitor
from mandate_worker.thesis.llm import FakeCaller

MINT = "JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN"


def _metric(value, unit):
    return {"value": value, "unit": unit, "source": "test", "as_of": "2026-12-05T12:00:00Z", "ok": True, "error": None}


def _pack():
    return {
        "ticker": "JUP", "name": "Jupiter", "mint": MINT, "asset_type": "crypto", "coingecko_id": "jupiter-exchange-solana",
        "generated_at": "2026-12-05T12:00:00Z", "fact_hash": "f" * 64, "trigger_hash": "t" * 64,
        "market": {"price_usd": {"value": 0.52, "source": "test"}, "market_cap": {"value": 1.5e9, "source": "test"}},
        "onchain": {"holders": {"value": 820000, "source": "test"}, "top10_pct": {"value": 38.2, "source": "test"}},
        "social": {"telegram_subscribers": {"value": None, "source": "test", "reason": "no reading yet"}},
        "metrics": {
            "onchain.top10_pct": _metric(38.2, "percent"),
            "onchain.holders": _metric(820000, "count"),
            "onchain.pool_liquidity_usd": _metric(41e6, "usd"),
            "value.fdv_to_mcap": _metric(2.1, "ratio"),
            "revenue.fees_30d": {"value": None, "unit": "usd", "source": "test", "as_of": None, "ok": False, "error": "HTTP 500"},
        },
        "prior_thesis": {"present": False},
        "missing": [], "failures": [], "coverage": {"metrics_legal": 5, "metrics_available": 4, "fields_missing": 1},
    }


IDS = {"market.price_usd": 101, "market.market_cap": 102, "onchain.holders": 103, "onchain.top10_pct": 104,
       "metrics.onchain.top10_pct": 201, "metrics.onchain.holders": 202, "metrics.onchain.pool_liquidity_usd": 203,
       "metrics.value.fdv_to_mcap": 204}


def _hard(pid, metric, op, threshold, severity, unit=""):
    return {"id": pid, "kind": "hard", "claim": "", "metric": metric, "params": {}, "op": op, "threshold": threshold,
            "unit": unit, "persistence": {"consecutive_checks": 3}, "severity": severity,
            "breach_means": "The case rests on this number. Its breach proves the premise failed."}


def _answer(**over):
    preds = [
        dict(_hard("top10", "onchain.top10_pct", "gt", 45, "structural", "percent"),
             claim="The 10 largest wallets hold under 45% of supply"),
        dict(_hard("holders", "onchain.holders", "lt", 700000, "fatal", "count"),
             claim="Holders stay above 700,000 wallets"),
        dict(_hard("pools", "onchain.pool_liquidity_usd", "lt", 25e6, "watch", "usd"),
             claim="Money in its largest pools stays above $25M"),
        {"id": "no_exploit", "kind": "soft", "claim": "No exploit drains the protocol", "search_queries": ["Jupiter exploit"],
         "judge_rubric": "Counts only if two outlets confirm funds taken through its contracts.", "confirm_sources": 2,
         "severity": "fatal", "breach_means": "An exploit ends the case. It proves the contracts were not safe."},
    ]
    obj = {"headline": "JUP holds its ground while ownership spreads",
           "body": " ".join(["word"] * 320),
           "case_for": "JUP has {fact:103} holders and the largest wallets hold {fact:104} of supply.",
           "case_against": "Fully diluted value runs at {fact:204} times market value, so supply still to come weighs on it.",
           "call": {"benchmark": "SOL", "said": "within", "confidence": 55},
           "horizon_months": 12, "confidence": "medium", "predicates": preds}
    obj.update(over)
    return obj


@pytest.fixture
def bound():
    cache.reset_memo()
    tok = book.bind(book.Book(None, [{"mint": MINT, "symbol": "JUP", "coin_id": "jupiter-exchange-solana"}]))
    yield
    book.unbind(tok)


def _validate(obj):
    pack = dict(_pack(), _fact_ids=IDS)
    ctx = {"ticker": "JUP", "asset_type": "crypto", "coingecko_id": "jupiter-exchange-solana", "mint": MINT,
           "metric_evaluator": monitor.pack_evaluator(pack)}
    return engine.validate_thesis(obj, pack, ctx)


def test_freeze_accepts_a_cited_thesis(bound):
    res = _validate(_answer())
    assert res["ok"], res["offences"]
    assert res["thesis"]["call"] == {"benchmark": "SOL", "said": "within", "confidence": 55}
    top = next(p for p in res["predicates"] if p["id"] == "top10")
    assert top["value_at_freeze"] == 38.2


@pytest.mark.parametrize("over, offence", [
    ({"case_for": "JUP has 820,000 holders and {fact:104} in the top wallets."}, "types the figure"),
    ({"case_against": "Supply weighs on it, see {fact:999}."}, "not in the fact pack"),
    ({"case_for": "Ownership is spreading."}, "cites no fact"),
    ({"call": {"said": "buy", "confidence": 70}}, "call.said"),
])
def test_freeze_refuses_uncited_cases_and_bad_calls(bound, over, offence):
    res = _validate(_answer(**over))
    assert not res["ok"] and any(offence in o for o in res["offences"]), res["offences"]


def test_freeze_refuses_a_condition_broken_today_and_an_unread_metric(bound):
    preds = _answer()["predicates"]
    preds[0] = dict(preds[0], threshold=30, claim="The 10 largest wallets hold under 30% of supply")
    preds.append(dict(_hard("fees", "revenue.fees_30d", "lt", 1e6, "watch", "usd"), claim="Fees stay above $1M"))
    res = _validate(_answer(predicates=preds))
    assert any("already breaks its own rule today" in o for o in res["offences"])
    assert any("UNAVAILABLE TODAY" in o for o in res["offences"])


def test_the_prompt_states_the_rules_the_freeze_enforces_on_claims_and_params(bound):
    # The freeze refuses "liquidity" in a claim on the pools metric, and a
    # condition whose params name a protocol the lookup does not find; the
    # prompt has to say both, or each costs one of the two attempts.
    preds = _answer()["predicates"]
    preds[2] = dict(preds[2], claim="Pool liquidity stays above $25M")
    res = _validate(_answer(predicates=preds))
    assert any("The claim says liquidity" in o for o in res["offences"]), res["offences"]
    prompt = engine.build_compile_prompt(dict(_pack(), _fact_ids=IDS), {"brief": "1. CONSENSUS. Quiet.", "research_mode": "corpus_only"},
                                         {"articles": [], "article_count": 0}, 12)
    assert 'Never write the word "liquidity" in a claim' in prompt
    assert 'Set "params": {} on every hard predicate' in prompt
    # a fact token prints with its unit, and a claim's figure is said as a person reads it
    assert "never write USD, percent, a dollar sign or a minus beside one" in prompt
    assert "Never 450000000 USD or 75 percent" in prompt


def test_a_unit_typed_beside_a_fact_token_is_dropped_at_the_freeze(bound):
    # fact 203 prints as money ("$41.0M"), fact 104 as a percent ("38.2%"), fact 103 as a count
    res = _validate(_answer(
        case_for="Its largest pools hold ${fact:203} USD and the largest wallets hold {fact:104}% of supply, {fact:104} percent in all.",
        case_against="It has {fact:103} holders, {fact:103} percent is not a unit of that, and $ {fact:104} keeps its sign. Over 30 days it fell."))
    assert res["ok"], res["offences"]
    assert res["thesis"]["case_for"] == ("Its largest pools hold {fact:203} and the largest wallets hold {fact:104} of supply, "
                                         "{fact:104} in all.")
    assert "{fact:103} percent" in res["thesis"]["case_against"] and "$ {fact:104}" in res["thesis"]["case_against"]


class Core:
    def __init__(self):
        self.saved = None
        self.checks = []

    def active(self, mint=""):
        return []

    def save_thesis(self, body):
        self.saved = body
        return {"ok": True, "id": 7, "version": 2, "note": {"ok": True, "status": "ready"}}

    def post_checks(self, thesis_id, checks):
        self.checks.append((thesis_id, checks))
        return {"ok": True}


def test_build_retries_once_then_stores_the_thesis_and_its_note(bound, monkeypatch):
    monkeypatch.setattr(engine, "_build_corpus", lambda t, a: {"articles": [], "article_count": 0, "sentiment": {}, "filings": {}})
    answers = iter([_answer(case_for="JUP has 820,000 holders."), _answer()])
    caller = FakeCaller({"research": {"text": "1. CONSENSUS. Quiet."}, "compile": lambda user: next(answers)})
    core = Core()
    tok = facts_llm.bind(caller)
    try:
        out = engine.build_thesis_blocking(None, MINT, core=core, note_id=42, pack=_pack(), fact_ids=IDS, force=True)
    finally:
        facts_llm.unbind(tok)
    assert out["ok"] and out["thesis_id"] == 7, out
    assert len(out["attempts"]) == 2 and out["attempts"][0]["offences"]
    retry_prompt = [c for c in caller.calls if c["task"] == "compile"][1]["user"]
    assert "YOUR PREVIOUS ATTEMPT WAS REJECTED" in retry_prompt and "{fact:103}" in retry_prompt
    note = core.saved["note"]
    assert [c["predicate_id"] for c in note["conditions"]] == ["top10", "holders", "pools"]
    assert note["conditions"][0]["fact_ids"] == [201] and note["call"]["said"] == "within"
    assert core.saved["mint"] == MINT and len(core.saved["predicates"]) == 4


def test_cooldown_waits_for_moved_facts(bound):
    class Active(Core):
        def __init__(self, age_hours, trigger):
            super().__init__()
            self.row = {"id": 3, "version": 1, "trigger_hash": trigger,
                        "created_at": (datetime.now(timezone.utc) - timedelta(hours=age_hours)).isoformat()}

        def active(self, mint=""):
            return [self.row]

    assert engine._cooldown_block(Active(30, "t" * 64), MINT, "t" * 64)["stage"] == "cooldown"
    assert engine._cooldown_block(Active(30, "old"), MINT, "t" * 64) is None
    assert engine._cooldown_block(Active(10, "old"), MINT, "t" * 64)["stage"] == "cooldown"


def test_monitor_breaks_after_three_daily_trips(bound):
    pack = _pack()
    pack["metrics"]["onchain.top10_pct"] = _metric(47.0, "percent")
    spec = dict(_hard("top10", "onchain.top10_pct", "gt", 45, "structural", "percent"), claim="Top 10 under 45%")
    row = {"predicate_id": "top10", "kind": "hard", "claim": spec["claim"], "spec": spec, "severity": "structural",
           "state": "holding", "trip_count": 0, "last_checked_at": None, "first_trip_at": None, "trip_at": []}
    thesis = {"id": 7, "mint": MINT, "created_at": "2026-12-01T09:00:00Z", "predicates": [row]}
    core = Core()
    day = datetime(2026, 12, 6, 11, 0, tzinfo=timezone.utc)
    for i in range(3):
        ctx = {"metric_evaluator": monitor.pack_evaluator(pack), "now": day + timedelta(days=i)}
        out = monitor._evaluate_thesis_blocking(copy.deepcopy(thesis), ctx, core)
        check = out["checks"][0]
        row.update(state=check["state"], trip_count=check["trip_count"], first_trip_at=check["first_trip_at"],
                   trip_at=check["trip_at"], last_checked_at=(day + timedelta(days=i)).isoformat())
        if check["state"] == "breached":
            break
        # a second pass the same day counts nothing
        again = monitor._evaluate_thesis_blocking(copy.deepcopy(dict(thesis, predicates=[row])), ctx, None)["checks"][0]
        assert again["trip_count"] == check["trip_count"]
    assert check["state"] == "breached" and check["trip_count"] == 3 and len(check["trip_at"]) == 3
    assert check["breach"]["how_met"].startswith("onchain.top10_pct for JUP read 47%")
    # an unread metric keeps the streak
    pack["metrics"]["onchain.top10_pct"] = {"value": None, "ok": False, "error": "HTTP 500", "unit": "percent"}
    row.update(state="tripping", trip_count=2)
    out = monitor._evaluate_thesis_blocking(dict(thesis, predicates=[row]),
                                            {"metric_evaluator": monitor.pack_evaluator(pack), "now": day + timedelta(days=5)})
    assert out["checks"][0]["state"] == "unevaluable" and out["checks"][0]["trip_count"] == 2
