"""Research worker: one isolated, budgeted Agent SDK session per job.

The model gateway lives in the platform package research_platform: the
model policy walker, fallback, call limits, deadlines,
the single shot, the tool loops, the agent registry and its lock, the price
table and the eval replay. `worker.<name>` for each of them is the platform
module itself, not a copy: the finder below hands back the one module object,
so `from worker import models`, `worker.loops.native` and a test's patch of
`worker.models.x` all reach research_platform's module and its state.
"""
import importlib
import importlib.abc
import importlib.util
import sys
from pathlib import Path

# The modules and packages that moved (worker.<name> is research_platform.<name>).
MOVED = ("models", "fallback", "calls", "deadline", "oneshot", "agents", "evals", "loops", "prices")

# The image copies research_platform beside worker; a checkout keeps it in
# platform/py, which is put on the path when nothing else provides it.
if importlib.util.find_spec("research_platform") is None:
    _checkout = Path(__file__).resolve().parents[2] / "platform" / "py"
    if (_checkout / "research_platform").is_dir():
        sys.path.append(str(_checkout))


class _Moved(importlib.abc.MetaPathFinder, importlib.abc.Loader):
    def __init__(self):
        self._own = {}

    def find_spec(self, fullname, path=None, target=None):
        parts = fullname.split(".")
        if len(parts) >= 2 and parts[0] == __name__ and parts[1] in MOVED:
            return importlib.util.spec_from_loader(fullname, self)
        return None

    def create_module(self, spec):
        module = importlib.import_module("research_platform" + spec.name[len(__name__):])
        self._own[spec.name] = module.__spec__
        return module

    def exec_module(self, module):
        # the import system stamps the alias's spec on the module it is handed;
        # put the module's own back so it stays research_platform.<name>
        own = self._own.pop(module.__spec__.name, None)
        if own is not None:
            module.__spec__ = own

if not any(isinstance(f, _Moved) for f in sys.meta_path):
    sys.meta_path.insert(0, _Moved())


def _install_host():
    """Hand research_platform what it needs from this package (the platform
    seam, research_platform/host.py). Each entry is resolved when the
    gateway uses it, so nothing more is imported here."""
    from research_platform.host import Host, Lazy, install, installed
    if installed() is not None and installed().name == "research worker":
        return
    install(Host(
        name="research worker",
        settings=Lazy(f"{__name__}.config", "SETTINGS"),
        live=Lazy(f"{__name__}.live"),
        shutdown=Lazy(f"{__name__}.shutdown"),
        db=Lazy(f"{__name__}.db"),
        tools=Lazy(f"{__name__}.tools"),
        data_tool_names=Lazy(f"{__name__}.data.tools", "NAMES"),
        schemas=Lazy(f"{__name__}.schemas"),
        sandbox=Lazy(f"{__name__}.policy"),
        claims=Lazy(f"{__name__}.claims"),
        extract_json=Lazy(f"{__name__}.runner", "_extract_json"),
    ))


_install_host()
