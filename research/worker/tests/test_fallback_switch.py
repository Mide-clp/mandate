"""The per task class fallback switch: off for a class,
its chain is the operator's rows only; the research classes are untouched."""
from worker import fallback, models
from worker.models import Choice


def test_worker_modules_are_the_platform_modules():
    import research_platform.fallback
    import research_platform.loops.native
    import worker.loops.native
    assert fallback is research_platform.fallback
    assert models.__name__ == "research_platform.models"
    assert worker.loops.native is research_platform.loops.native


def test_switch_off_leaves_only_the_operators_rows():
    policy = {"meme_supervisor": [Choice("deepseek", "deepseek-flash", "cheap")],
              "classify": [Choice("deepseek", "deepseek-flash", "cheap")]}
    assert fallback.chain("meme_supervisor", policy)[1:], "the automatic layer adds rows by default"
    assert not fallback.NO_AUTO_FALLBACK, "the research app turns no class off"
    fallback.set_auto_fallback("meme_supervisor", False)
    try:
        assert fallback.chain("meme_supervisor", policy) == policy["meme_supervisor"]
        assert fallback.auto_for(policy, enabled=True, table=None)("meme_supervisor") == []
        assert len(fallback.chain("classify", policy)) > 1
    finally:
        fallback.set_auto_fallback("meme_supervisor", True)
    assert fallback.chain("meme_supervisor", policy)[1:]
