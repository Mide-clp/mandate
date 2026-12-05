"""The worker half of the end to end replay, run as a process by the core's
TestReplayedFindReachesNeedsYou (core/internal/api/e2e_scripted_test.go):
claim and run every due job against recorded replies, then print what ran
as one JSON line. Exits 1 when any request tried to leave the replay.

    MANDATE_RESEARCH_TEST_DSN=... python -m tests.e2e_scripted_worker <workspace dir>
"""
from __future__ import annotations

import json
import sys
import tempfile
from pathlib import Path


def main() -> int:
    from tests import scripted as replay
    workspace = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(tempfile.mkdtemp(prefix="replay-"))
    replay.prepare_process(workspace)
    dsn = replay.safe_dsn()
    if not dsn:
        print("MANDATE_RESEARCH_TEST_DSN not set", file=sys.stderr)
        return 2
    conn = replay.connect(dsn)
    saved = replay.save_state(conn)
    replay.seed_replay(conn)
    try:
        with replay.recorded() as rec:
            jobs = replay.run_queue(conn)
    finally:
        replay.restore_state(conn, saved)
    print(json.dumps({"jobs": jobs, "calls": rec.calls, "refused": rec.refused}, default=str))
    return 1 if rec.refused else 0


if __name__ == "__main__":
    sys.exit(main())
