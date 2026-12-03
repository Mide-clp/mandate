"""P2 and P3: a team passed in, and no default core address."""
from harness_platform import agents, prices


def test_bundle_roles_takes_an_apps_team():
    team = agents.Team(("evidence", "policy"), "reviewer", "minutes")
    assert agents.bundle_roles("any", {"governance": team}) == (("evidence", "policy"), "reviewer", "minutes")
    assert team.roles() == ("evidence", "policy", "reviewer", "minutes")


def test_bundle_roles_default_is_unchanged():
    assert agents.bundle_roles("crypto") == (agents.RESEARCHERS, "contrarian", "synthesis")
    assert agents.bundle_roles("equity")[1] == "contrarian_equity"


def test_no_default_core_url(monkeypatch):
    monkeypatch.setattr(prices, "CORE_URL", "")
    assert prices.fetch_current() is None
    assert prices.fetch_current("") is None


def test_p1_modules_import_without_an_app():
    """P1: a worker other than research imports these with no app installed."""
    import importlib
    import subprocess
    import sys
    from pathlib import Path
    mods = ["host", "loops", "loops.finalize", "agents", "models", "prices", "calls"]
    code = "import sys; sys.path.insert(0, %r)\n" % str(Path(__file__).resolve().parents[1])
    code += "".join(f"import harness_platform.{m}\n" for m in mods)
    code += "assert not any(n.split('.')[0] in ('worker', 'research', 'app') for n in sys.modules)\n"
    r = subprocess.run([sys.executable, "-I", "-c", code], capture_output=True, text=True)
    assert r.returncode == 0, r.stderr
    importlib.import_module("harness_platform.agents")


def test_partial_report_with_an_apps_own_role_report():
    """Mandate request 2: an app whose schema module has a RoleReport but none
    of the research app's other shapes gets None, never an AttributeError."""
    from types import SimpleNamespace

    from harness_platform import host as hostmod
    from harness_platform.loops import finalize
    from tests.fakes import host

    class RoleReport:  # an app's own shape, other fields
        @classmethod
        def model_validate(cls, d):
            raise ValueError("not this app's fields")

    h = host(schemas=SimpleNamespace(RoleReport=RoleReport))
    old = hostmod.install(h)
    try:
        assert finalize.partial_report("RoleReport", "project", None, "503 high demand") is None
        assert finalize.partial_report("ContrarianReport", None, None, "503 high demand") is None
        assert finalize.partial_report("SomethingElse", None, None, "x") is None
    finally:
        hostmod.install(old)
