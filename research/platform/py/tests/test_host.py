"""The platform seam: the gateway runs on what its caller passes in and
imports no app."""
from __future__ import annotations

import ast
from pathlib import Path
from unittest import mock

import pytest

import fakes
from research_platform import calls, host, oneshot
from research_platform.loops import ledger_sink, native
from research_platform.models import Choice, ProviderUnavailable, choose

PKG = Path(__file__).resolve().parents[1] / "research_platform"


@pytest.fixture(autouse=True)
def no_default_host():
    old = host.install(None)
    try:
        yield
    finally:
        host.install(old)


def test_no_module_imports_an_app():
    apps = {"worker", "meme_worker"}
    found = []
    for path in sorted(PKG.rglob("*.py")):
        tree = ast.parse(path.read_text())
        for node in ast.walk(tree):
            names: list[str] = []
            if isinstance(node, ast.Import):
                names = [a.name for a in node.names]
            elif isinstance(node, ast.ImportFrom) and node.level == 0 and node.module:
                names = [node.module]
            elif isinstance(node, ast.Call) and getattr(node.func, "attr", getattr(node.func, "id", "")) in (
                    "import_module", "__import__") and node.args and isinstance(node.args[0], ast.Constant):
                names = [str(node.args[0].value)]
            found += [f"{path.relative_to(PKG)}: {n}" for n in names if n.split(".")[0] in apps]
    assert found == []


def test_a_call_with_no_host_says_what_is_missing():
    with pytest.raises(host.MissingDependency, match="no Host"):
        oneshot.complete(Choice("anthropic", "claude-haiku-5-5", "cheap"), "s", "u")


def test_a_field_the_app_left_out_is_named():
    h = fakes.host(live=None)
    with pytest.raises(host.MissingDependency, match="test app passed no live"):
        oneshot.complete(Choice("anthropic", "claude-haiku-5-5", "cheap"), "s", "u", host=h)


def test_host_per_call_uses_its_keys_guard_and_ledger_writer():
    h = fakes.host()
    seen = {}

    def post(url, *, seconds, provider="", model="", **kw):
        seen["headers"] = kw["headers"]
        return fakes.anthropic_reply('{"ok": true}')

    with mock.patch.object(calls, "post", post), ledger_sink("conn", "run-1", "meme_supervisor"):
        out, rows = oneshot.complete(Choice("anthropic", "claude-haiku-5-5", "cheap"), "s", "u", host=h)
    assert out == {"ok": True}
    assert seen["headers"]["x-api-key"] == "a-test"
    assert [r for r, _ in h.written] == ["run-1"] and rows[0].kind == "meme_supervisor"


def test_the_callers_live_guard_stops_the_call_before_any_request():
    h = fakes.host(live=fakes.live(off=("deepseek",)))
    with mock.patch.object(calls, "post", side_effect=AssertionError("no request")):
        with pytest.raises(fakes.ProviderOff):
            oneshot.complete(Choice("deepseek", "deepseek-flash", "cheap"), "s", "u", host=h)


def test_using_nests_and_restores_and_install_returns_the_previous():
    a, b = fakes.host(), fakes.host()
    assert host.install(a) is None
    with host.using(b):
        assert host.current() is b
        with host.using(None):
            assert host.current() is b
    assert host.current() is a


def test_lazy_fields_resolve_at_use_and_unknown_fields_are_refused():
    h = host.Host(settings=host.Lazy("types", "SimpleNamespace"))
    import types
    assert h.settings is types.SimpleNamespace
    with pytest.raises(TypeError, match="unknown field"):
        host.Host(config=object())


def test_a_ref_reads_the_current_host_and_a_patch_on_it_shadows():
    db = type("DB", (), {"kill_switch_on": staticmethod(lambda conn: True)})()
    host.install(fakes.host(db=db))
    assert native.db.kill_switch_on(None) is True
    with mock.patch.object(native.db, "kill_switch_on", lambda conn: False):
        assert native.db.kill_switch_on(None) is False
    assert native.db.kill_switch_on(None) is True


def test_no_shutdown_given_means_never_stopping():
    host.install(fakes.host())
    assert host.shutdown().requested() is False
    native.shutdown.checkpoint()


def test_every_row_off_names_the_callers_no_ai_words():
    live = fakes.live()
    live.all_off = lambda: True
    host.install(fakes.host(live=live))
    policy = {"t": [Choice("deepseek", "deepseek-flash", "cheap")]}
    with pytest.raises(ProviderUnavailable, match="no AI"):
        choose("t", policy, share_left=1.0, usable=lambda p: True, has_key=lambda p: True,
               skip=lambda p: "turned off by you")
