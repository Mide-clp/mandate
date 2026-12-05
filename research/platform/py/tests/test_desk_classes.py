"""The desk's task classes have runners and, once the desk turns it off,
no automatic fallback; the research classes keep theirs."""
from research_platform import fallback, models
from research_platform.models import Choice


def test_desk_classes_have_runners_and_lose_the_automatic_layer():
    policy = {t: [Choice("deepseek", "deepseek-flash", "cheap")] for t in (*models.DESK_TASKS, "classify")}
    for t in models.DESK_TASKS:
        assert models.RUNNERS[t] == {"anthropic", "deepseek", "google"}
        assert fallback.cannot(t, "google") is None
    saved = set(fallback.NO_AUTO_FALLBACK)
    try:
        fallback.turn_off_auto_fallback()
        for t in models.DESK_TASKS:
            assert fallback.chain(t, policy) == policy[t]
        assert len(fallback.chain("classify", policy)) > 1
    finally:
        fallback.NO_AUTO_FALLBACK.clear()
        fallback.NO_AUTO_FALLBACK.update(saved)
