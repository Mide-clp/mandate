"""A source's line reads in plain words with days as '6 Dec', and stored
answers are re-checked: a sentence about settings goes, labels read plain."""
from datetime import date

from worker import asks


def test_rated_line_reads_plain():
    y = date.today().year
    assert asks.plain_source(f"Mandate prior report called SOL neutral on {y}-12-06") == \
        "Mandate's earlier research on SOL, 6 Dec, rated it neutral"


def test_dates_read_as_days():
    assert asks.plain_source("Outflows of $64.82 million as of 2025-11-30") == "Outflows of $64.82 million as of 30 Nov 2025"


class _Rows:
    def __init__(self, rows):
        self.rows = rows

    def fetchall(self):
        return self.rows


class _Conn:
    def __init__(self, answer):
        self.answer, self.updates = answer, []

    def execute(self, sql, args=None):
        if sql.startswith("select"):
            return _Rows([{"id": "a1", "answer": self.answer}])
        self.updates.append(args)


def test_stored_answer_is_rechecked():
    y = date.today().year
    ans = {"answer": "Mandate holds a neutral view on SOL. Settings must be changed in Settings, not here.",
           "bull": {"points": ["Fees rose."], "point_sources": [[{"source": "SOL newest research report"}]]},
           "bear": {"points": ["Outflows."], "point_sources": [[]]},
           "would_change": ["ETF inflows exceed $10M"],
           "answer_sources": [{"source": "SOL price history"}],
           "sources": [{"ref": "S2", "source": "SOL price history", "claim": f"Mandate prior report called SOL neutral on {y}-12-06"}]}
    conn = _Conn(ans)
    ch = asks.recheck_stored(conn)
    assert len(ch) == 1 and ch[0]["taken_out"] == ["Settings must be changed in Settings, not here."]
    a = ch[0]["after"]
    assert a["answer"] == "Mandate holds a neutral view on SOL."
    assert a["sources"][0] == {"ref": "S2", "source": "SOL's price history", "claim": "Mandate's earlier research on SOL, 6 Dec, rated it neutral"}
    assert a["bull"]["point_sources"][0][0]["source"] == "Mandate's research on SOL"
    assert a["answer_sources"][0]["source"] == "SOL's price history"
    assert conn.updates
    assert asks.recheck_stored(_Conn(a)) == []  # a second run changes nothing


def test_old_refs_become_chips():
    ans = {"answer": "Fees fell [S5]. ETF outflows grew [W6, W9].",
           "sources": [{"ref": "S5", "source": "SOL newest research report", "claim": "x"},
                       {"ref": "W6", "source": "tmgm.com", "claim": "y", "url": "https://tmgm.com/a", "web": True}]}
    a = asks.recheck_stored(_Conn(ans))[0]["after"]
    assert a["answer"] == "Fees fell. ETF outflows grew."
    assert [c["ref"] for c in a["answer_sources"]] == ["S5", "W6"]
    assert a["answer_sources"][0]["source"] == "Mandate's research on SOL"


def test_old_point_refs_become_chips():
    ans = {"answer": "Fine.", "bear": {"points": ["Outflows grew [W6].", "Settings are elsewhere [S5].", "Fees fell [S5, W6]."]},
           "sources": [{"ref": "S5", "source": "SOL newest research report", "claim": "x"}, {"ref": "W6", "source": "tmgm.com", "claim": "y"}]}
    a = asks.recheck_stored(_Conn(ans))[0]["after"]
    assert a["bear"]["points"] == ["Outflows grew.", "Fees fell."]
    assert [[c["ref"] for c in g] for g in a["bear"]["point_sources"]] == [["W6"], ["S5", "W6"]]


def test_answer_jargon_reads_plain():
    assert asks.plain_terms("Valuation discount with Mcap/Annualized Fees of 247.8x.") == \
        "Valuation discount with market value against a year of fees of 247.8 times."
    assert asks.plain_terms("Trailing 90 day price change does not fall below -55%.") == "90-day price change does not fall below \u221255%."
    assert asks.plain_terms("A reclaim above the 50-day EMA as SIMD-0096 passes.") == \
        "A reclaim above the average price over 50 days as a Solana rule change (proposal 0096) passes."
    assert asks.plain_terms("Dates like 2026-12-07 and on-chain stay.") == "Dates like 2026-12-07 and on-chain stay."
    words, *_ = asks.checked_words("FDV/market-cap ratio stays below 3.0.")
    assert words == "Ratio of value with every coin out to market value stays below 3.0."


def test_an_mcap_keeps_its_article():
    assert asks.plain_terms("At an mcap of $36.17B.") == "At a market value of $36.17B."
