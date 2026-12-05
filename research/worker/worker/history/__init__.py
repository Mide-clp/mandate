"""History for validated assets, computed in code from stored data: the
history card (card.py), the daily series it reads (series.py), the pure
calculations (calc.py) and the validated rule (validated.py, migration
0058)."""
from .card import Card, build, safe_build
from .validated import is_validated, validation


def analogue_block(conn, subject_id, today=None) -> tuple[str, dict]:
    """The analogues text and the base rates at 30 and 90 days (bear, base,
    bull shares) for a validated subject; ("", {}) otherwise or on any
    failure. Context only, never a reason to fail."""
    if not subject_id or conn is None or not is_validated(conn, subject_id):
        return "", {}
    try:
        from . import analogues
        res = analogues.for_subject(conn, subject_id, today)
        rates = {f"{h}_days": r for h in (30, 90) if (r := analogues.scenario_rates(res, h))}
        return analogues.render(res), rates
    except Exception as exc:  # pragma: no cover - logged and dropped
        print(f"analogues for {subject_id}: {type(exc).__name__}: {exc}", flush=True)
        return "", {}


__all__ = ["Card", "analogue_block", "build", "safe_build", "is_validated", "validation"]
