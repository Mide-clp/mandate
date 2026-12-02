"""Check or rewrite the agent version lock (agents/versions.lock.json):
  python -m steward_worker.lock            check; exit 1 on a problem
  python -m steward_worker.lock --write    rewrite after bumping a version
A prompt or schema change needs a version bump in the agent file first."""
from __future__ import annotations

import sys

from harness_platform import agents
from harness_platform import host as platform_host

from .config import WORKER_ROOT
from .host import make_host


def main(argv: list[str]) -> int:
    with platform_host.using(make_host()):
        problems = agents.write_lock(WORKER_ROOT / "agents") if "--write" in argv else \
            agents.check_versions(directory=WORKER_ROOT / "agents")
    for p in problems:
        print(p)
    print("agent versions match the lock" if not problems else f"{len(problems)} problem(s)")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
