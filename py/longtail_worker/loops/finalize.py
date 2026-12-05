"""The end of a research session: its final answer, built so that it never
wastes the session.

On 9 Oct 2026 most of the DeepSeek spend went to sessions that did their
research and then failed on the last step: the JSON retry resent the whole
conversation (every fetched page) with room for 16,000 tokens, the report
ran past that, and the session was discarded with its evidence. Here:

- the reformat call is built from a compact context (the role's system
  prompt, the task, the schema, and the role's own evidence.jsonl and notes
  from its run directory), never the message history;
- the word json is always in a prompt sent with response_format json_object
  (DeepSeek refuses JSON mode otherwise);
- a truncated answer is asked for once more in the shorter form;
- when no valid answer comes back, or the session may not spend more, the
  report is built in code from the evidence the role already wrote and
  flagged partial, so Synthesis can still use it."""
from __future__ import annotations

import json
from pathlib import Path
from typing import Any

# The final answer's output limit. The schema caps (schemas.MAX_CLAIMS and
# the per field limits) keep a full report near 4,000 tokens.
FINAL_MAX_TOKENS = 6000
# What the budget reserves for the final answer: a full report's tokens.
FINAL_RESERVE_OUTPUT_TOKENS = 4000
# The shorter form asked for after a truncated answer.
SHORT_CLAIMS = 5
# How much of the role's own evidence and notes the compact context carries.
EVIDENCE_CHARS = 16000
NOTES_CHARS = 4000
DRAFT_CHARS = 4000

JSON_NOTE = "Reply with a single JSON object."


def ensure_json_word(messages: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """DeepSeek's json_object mode refuses a prompt that never says json.
    Appends a one line instruction to the last user message when no system
    or user message mentions it. Mutates and returns the list."""
    if any("json" in str(m.get("content") or "").lower() for m in messages if m.get("role") in ("system", "user")):
        return messages
    for m in reversed(messages):
        if m.get("role") == "user":
            m["content"] = (m.get("content") or "") + "\n\n" + JSON_NOTE
            return messages
    messages.append({"role": "user", "content": JSON_NOTE})
    return messages


def market_of_schema(schema_name: str | None) -> str:
    """equity for a stock role's output schema (EquityRoleReport,
    EquityContrarianReport), crypto otherwise."""
    return "equity" if str(schema_name or "").startswith("Equity") else "crypto"


def read_evidence(run_dir: Path | None, market: str = "crypto") -> list[dict[str, Any]]:
    """The claims the role recorded with evidence_append, validated against
    its market's claim shape (a stock role's components are not the crypto
    ones: reading them as crypto claims dropped every one, 13 Oct 2026), in
    order, one per claim_id (the last write wins)."""
    if run_dir is None:
        return []
    path = Path(run_dir) / "evidence.jsonl"
    if not path.exists():
        return []
    from ..host import current
    RoleClaim = current().need("tools").claim_model(market)
    seen: dict[str, dict[str, Any]] = {}
    for line in path.read_text(errors="replace").splitlines():
        line = line.strip()
        if not line:
            continue
        try:
            claim = RoleClaim.model_validate(json.loads(line)).model_dump()
        except Exception:
            continue
        seen[claim["claim_id"]] = claim
    return list(seen.values())


def read_notes(run_dir: Path | None) -> str:
    """The role's own notes (questions.md first, then any other .md file),
    capped."""
    if run_dir is None:
        return ""
    d = Path(run_dir)
    if not d.exists():
        return ""
    files = sorted(d.glob("*.md"), key=lambda p: (p.name != "questions.md", p.name))
    out = []
    for p in files:
        try:
            out.append(f"--- {p.name}\n{p.read_text(errors='replace')}")
        except OSError:
            continue
    return "\n".join(out)[:NOTES_CHARS]


def compact_messages(system_prompt: str, task: str, schema_text: str, run_dir: Path | None, *,
                     reason: str, draft: str = "", short: bool = False, market: str = "crypto") -> list[dict[str, Any]]:
    """The final answer's whole context: no fetched page, no history."""
    from ..host import current
    MAX_CLAIMS = current().need("schemas").MAX_CLAIMS
    evidence = read_evidence(run_dir, market)
    ev_lines, used = [], 0
    for c in evidence:
        line = json.dumps(c, ensure_ascii=False)
        if used + len(line) > EVIDENCE_CHARS:
            break
        ev_lines.append(line)
        used += len(line) + 1
    notes = read_notes(run_dir)
    n = SHORT_CLAIMS if short else MAX_CLAIMS
    parts = [
        task,
        f"\nYour research session is over ({reason}). Write your final answer now from the evidence you recorded; do not research further.",
        f"\nYour evidence.jsonl ({len(ev_lines)} of {len(evidence)} claims):\n" + ("\n".join(ev_lines) or "(empty)"),
    ]
    if notes:
        parts.append("\nYour notes:\n" + notes)
    if draft.strip():
        parts.append("\nYour last draft (it was not a valid answer; reuse what is right):\n" + draft.strip()[:DRAFT_CHARS])
    limits = (f"At most {n} claims, copied from evidence.jsonl with their claim_id; claim and excerpt at most 300 characters; "
              "summary at most 1200 characters; each list at most 8 short lines.")
    if short:
        limits = "Your previous answer was cut off for length. Give the SHORT form: " + limits + " Be terse."
    parts.append(f"\nReply with only a JSON object matching this schema, no prose, no code fence. {limits}\n{schema_text}")
    return ensure_json_word([{"role": "system", "content": system_prompt}, {"role": "user", "content": "\n".join(parts)}])


def partial_report(schema_name: str, role: str | None, run_dir: Path | None, reason: str) -> dict[str, Any] | None:
    """A report built in code from the evidence the role wrote, flagged
    partial, or None when there is nothing to keep (or no partial form for
    this schema)."""
    if schema_name not in PARTIAL_SCHEMAS:
        return None  # no partial form for this schema (an app's own schemas)
    from ..host import current
    s = current().need("schemas")
    # An app's schema module may share a name (RoleReport) without the
    # research app's other shapes: look each up and build nothing when the
    # one needed, or its limits, are absent, so the real stop reason shows.
    report_cls = getattr(s, schema_name, None)
    MAX_CLAIMS, MAX_LIST_ITEMS = getattr(s, "MAX_CLAIMS", None), getattr(s, "MAX_LIST_ITEMS", None)
    if report_cls is None or MAX_CLAIMS is None or MAX_LIST_ITEMS is None:
        return None
    market = market_of_schema(schema_name)
    claims = read_evidence(run_dir, market)
    note = f"session stopped before its final answer: {reason}"[:240]
    try:
        return _partial(schema_name, role, report_cls, claims, note, reason, MAX_CLAIMS, MAX_LIST_ITEMS)
    except Exception:  # an app's same-named schema with other fields: no partial form
        return None


def _partial(schema_name, role, report_cls, claims, note, reason, MAX_CLAIMS, MAX_LIST_ITEMS):
    if schema_name in RESEARCH_SCHEMAS and role in RESEARCH_ROLES + EQUITY_RESEARCH_ROLES and claims:
        return report_cls.model_validate({
            "role": role,
            "summary": (f"Partial report: the {role} session stopped ({reason}) before writing its final answer. "
                        f"These are the {min(len(claims), MAX_CLAIMS)} claims it recorded as it worked; no conclusion was drawn from them."),
            "claims": claims[:MAX_CLAIMS],
            "unknowns": [note],
            "partial": True, "stopped_because": reason[:300],
        }).model_dump()
    if schema_name in ("ContrarianReport", "EquityContrarianReport"):
        contrarian_cls = report_cls
        risks = [c for c in claims if c.get("component") == "risk"][:MAX_LIST_ITEMS]
        if not risks:
            return None
        return contrarian_cls.model_validate({
            "counter_thesis": f"Partial: the contrarian stopped ({reason}) before writing its attacks; only the risks it recorded are kept.",
            "attacks": [], "new_risk_claims": risks, "confidence_haircut": 0.0, "surviving_bull_point": "",
            "unknowns": [note], "partial": True, "stopped_because": reason[:300],
        }).model_dump()
    return None


NO_DATA = "no usable data"
RESEARCH_ROLES = ("project", "social", "narrative", "onchain")
# a stock's researchers (agents.EQUITY_RESEARCHERS): the same early exit and partial report
EQUITY_RESEARCH_ROLES = ("business", "fundamentals", "ownership", "news")
# the researcher report schemas the no-data exit applies to
RESEARCH_SCHEMAS = ("RoleReport", "EquityRoleReport")
# the report schemas a partial report can be built for
PARTIAL_SCHEMAS = RESEARCH_SCHEMAS + ("ContrarianReport", "EquityContrarianReport")


def is_researcher(schema_name: str, role: str | None) -> bool:
    return schema_name in RESEARCH_SCHEMAS and role in RESEARCH_ROLES + EQUITY_RESEARCH_ROLES


def evidence_count(run_dir: Path | None, market: str = "crypto") -> int:
    return len(read_evidence(run_dir, market))


def no_data_report(role: str, turns: int, tried: list[str], market: str = "crypto") -> dict[str, Any]:
    """The report of a researcher that found nothing to record, built in
    code (no model call): what it tried, so Synthesis and the operator see
    the gap instead of a failed role."""
    from ..host import current
    s = current().need("schemas")
    MAX_LIST_ITEMS = getattr(s, "MAX_LIST_ITEMS", 10)
    report_cls = getattr(s, "EquityRoleReport" if market == "equity" else "RoleReport", None) or getattr(s, "RoleReport")
    seen: list[str] = []
    for t in tried:
        if t not in seen:
            seen.append(t)
    return report_cls.model_validate({
        "role": role,
        "summary": (f"No usable data: after {turns} turns the {role} session had recorded no evidence, so it stopped "
                    f"instead of spending the rest of its budget. It tried {len(seen)} distinct calls; they are listed "
                    "under unknowns."),
        "claims": [],
        "unknowns": [f"tried: {t}" for t in seen[-MAX_LIST_ITEMS:]] or ["tried: nothing beyond writing its notes"],
        "partial": True, "stopped_because": f"{NO_DATA} after {turns} turns",
    }).model_dump()
