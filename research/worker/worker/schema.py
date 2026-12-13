"""The structured report a research run must return."""
from __future__ import annotations

from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field

Component = Literal[
    "project_quality", "traction", "team", "development", "tokenomics",
    "liquidity", "onchain", "social", "attention", "narrative", "mispricing", "risk",
]
Reliability = Literal["official", "primary", "secondary", "social", "unknown"]


class Claim(BaseModel):
    claim: str
    component: Component = Field(description="The score component this claim informs; 'risk' for a finding against")
    source_url: str
    retrieved_at: str = Field(description="ISO 8601 timestamp when the source was read, copied from the fetch result")
    as_of: str | None = Field(default=None, description="ISO date the number or fact refers to, when different from retrieved_at")
    source_opened: bool = Field(default=False, description="True only if this session fetched the source_url itself")
    snapshot: str | None = Field(default=None, description="sha256 prefix printed by the fetch result")
    published_at: str | None = None
    excerpt: str = Field(description="The words from the source that support or contradict the claim")
    supports: bool = Field(default=True, description="True if the source supports the claim as stated; for a risk, True means the risk is real")
    reliability: Reliability


class ReportClaim(Claim):
    """A claim a Report cites: the bundle claim copied verbatim, with its id,
    so the claim check can match it (without the id the check never fired)."""
    claim_id: str | None = Field(default=None, description="The bundle claim's claim_id, copied verbatim")


class Valuation(BaseModel):
    value_measured_in: str = Field(description="What durable value was measured in: fees, revenue, users, holder breadth, multiples, or 'no edge'")
    fair_value_basis: str = Field(description="The evidence-based estimate of worth and how it was reached, with the comparables named")
    market_implied: str = Field(description="What the current price implies: FDV, circulating, implied multiples, overhang")
    comparables: list[str] = Field(default_factory=list, description="Named comparables with the source URL for each")
    gap: str = Field(description="Direction and rough size of the gap between value and price, or 'none'")
    mechanism: Literal["information", "attention", "liquidity", "time", "none"]
    catalysts: list[str] = Field(default_factory=list, description="Dated or conditional events that would close the gap")
    margin_of_safety: str = Field(description="What has to go wrong for the thesis to lose money even if the valuation is right")
    horizon_adjusted_supply: str = Field(default="", description="Circulating plus unlocks and emissions inside the horizon plus 90 days, with the sources")
    fdv_to_circulating: float | None = None


def _require(*names: str):
    """Mark fields required in the JSON schema the model is shown while
    pydantic keeps a default, so an older stored report still parses and a
    missing field is caught by the review check (worker/review_check.py),
    which asks for it again, instead of failing the deep dive at parse."""
    def extra(schema: dict[str, Any]) -> None:
        req = schema.setdefault("required", [])
        for n in names:
            if n not in req:
                req.append(n)
    return extra


class Catalyst(BaseModel):
    """A dated event that moves the scenario: what happens and when."""
    model_config = ConfigDict(json_schema_extra=_require("event", "when", "claim_ids"))
    event: str = Field(description="What happens, specific to this asset: a vote, an unlock, a listing, a launch, a filing, a rate decision")
    when: str = Field(description="A date (2026-11-02), a month (2026-11), a quarter (Q1 2027) or a window counted from a date "
                                  "(within 30 days of 2026-10-22). Never 'soon' or 'this cycle'")
    claim_ids: list[str] = Field(default_factory=list, description="The bundle claims that show the event is real or scheduled")


class Scenario(BaseModel):
    model_config = ConfigDict(json_schema_extra=_require("assumption", "implied_change_pct", "horizon_days", "catalysts",
                                                         "evidence_claim_ids", "probability_basis", "price_target_usd",
                                                         "target_basis"))
    name: Literal["bear", "base", "bull"]
    probability: float = Field(ge=0, le=1)
    assumption: str = Field(default="", description="What has to be true for this scenario")
    implied_change_pct: float | None = Field(default=None, description="The rough move against the benchmark over horizon_days if this "
                                                                     "scenario plays out, in percent: -40 for a 40% underperformance")
    horizon_days: int | None = Field(default=None, ge=1, le=730, description="Over how many days this scenario plays out")
    catalysts: list[Catalyst] = Field(default_factory=list, description="At least one dated catalyst that would bring this scenario about")
    evidence_claim_ids: list[str] = Field(default_factory=list, description="The bundle claims this scenario rests on, at least one")
    probability_basis: str = Field(default="", description="Where the probability comes from: the analogues base rate or the history "
                                                           "card's record, and each adjustment with the claim id that justifies it")
    price_target_usd: float | None = Field(default=None, gt=0, description="The coin's price in USD at the end of horizon_days if this case "
                                                                           "plays out, worked from one of value_bases. Null only when "
                                                                           "value_bases has no bases")
    target_basis: str = Field(default="", description="The value_bases key the target rests on (fees, fdv_fees or volume) first, then "
                                                      "the multiple used and the figure it is applied to, e.g. 'fees: 2.6x a year of "
                                                      "fees of 295M USD, the peers' lower quartile, over 1.4B coins out'")


class Change(BaseModel):
    """One conclusion a re-research changed against the research before it,
    with the new facts it rests on (worker.anchor checks them)."""
    what: Literal["call", "fair_value", "conditions"] = Field(description="call: the direction; fair_value: the base-case price "
                                                                          "target; conditions: the invalidation")
    was: str = Field(default="", description="The earlier conclusion, from previous_research")
    now: str = Field(default="", description="The new conclusion")
    new_fact_claim_ids: list[str] = Field(default_factory=list, description="The bundle claim ids of the facts dated after "
                                                                            "previous_research.date that the change rests on")
    why: str = Field(default="", description="One plain sentence: what the new fact shows and why it changes the conclusion")


class Report(BaseModel):
    subject: str
    summary: str
    thesis: str
    counter_thesis: str
    valuation: Valuation
    what_market_misses: str = Field(default="", description="The mispricing mechanism in one sentence, or 'none found'")
    direction: Literal["undervalued", "overvalued", "neutral"]
    benchmark: str = Field(default="BTC", description="What direction is measured against: BTC, SOL, ETH or a sector index")
    outperformance_band_pct: float = Field(default=15, description="The band outside which a direction call counts as right")
    horizon_days: int = Field(ge=1, le=365, description="Over what period the gap should close; 30 to 90 is typical")
    confidence: float = Field(ge=0, le=1)
    scenarios: list[Scenario] = Field(default_factory=list, description="bear, base, bull with probabilities summing to 1")
    invalidation: str = Field(default="", description="The single fact that, if otherwise, drops the call")
    claims: list[ReportClaim]
    # Defaulted, not required: a report missing its risk or unknowns list is still worth keeping (the prompt and the
    # schema in the request still ask for them); failing a whole deep dive over it wastes the research.
    risks: list[str] = Field(default_factory=list)
    unknowns: list[str] = Field(default_factory=list)
    blocked_fetches: list[str] = Field(default_factory=list, description="URLs the run wanted but could not reach")
    changes_since_last: list[Change] = Field(default_factory=list, description="Only when previous_research is given: each earlier "
                                             "conclusion this report changes, with the new facts it rests on. Empty otherwise, "
                                             "and empty when the earlier conclusions stand")


# --- Stocks ------------------------------
# The equity score components (core/internal/scoring EquityComponents): what
# the four equity researchers own, technicals and liquidity (computed in
# code), and risk. The same claim, report and valuation shapes as crypto, so
# the console, the scorer and the thesis engine read a stock report like any
# other; only the component words differ.
EquityComponent = Literal[
    "business_quality", "moat", "management", "fundamentals", "balance_sheet", "valuation",
    "insider_flows", "ownership", "dilution", "narrative", "attention", "technicals", "liquidity", "risk",
]


class EquityClaim(Claim):
    component: EquityComponent = Field(description="The score component this claim informs; 'risk' for a finding against")  # type: ignore[assignment]


class EquityReportClaim(EquityClaim):
    claim_id: str | None = Field(default=None, description="The bundle claim's claim_id, copied verbatim")


class EquityScenario(Scenario):
    """A stock's scenario carries its move against the benchmark, as a coin's
    does against BTC (the ONDS note of 13 Oct 2026 left every move empty, so
    the asset page read "n/a" in each row), and the value it assumes, which
    the page shows when no move could be estimated. Both stay optional so an
    older note, or one the evidence cannot price, still validates."""
    implied_change_pct: float | None = Field(
        default=None, description="The rough price change against the benchmark (SPY or the named sector ETF) over the report's horizon_days "
                                  "if this scenario plays out, in percent: -40 for a 40% underperformance. Null only when no value can be grounded")
    implied_value: str = Field(
        default="", description="The price, multiple or value range this scenario assumes, with its basis, for example "
                                "'about 4 to 5 USD a share: 8x peer P/S on 174M TTM revenue plus 1.38B cash over 571M shares'")


class EquityReport(Report):
    """A stock's report: the Report's fields, equity claims, SPY as the
    default benchmark, and scenarios with their move against it."""
    benchmark: str = Field(default="SPY", description="What direction is measured against: SPY, or the sector ETF named")
    scenarios: list[EquityScenario] = Field(default_factory=list,  # type: ignore[assignment]
                                            description="bear, base and bull with probabilities summing to 1, each with its move against the benchmark")
    claims: list[EquityReportClaim]  # type: ignore[assignment]


REPORT_JSON_SCHEMA: dict[str, Any] = Report.model_json_schema()
