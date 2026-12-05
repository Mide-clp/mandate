import asyncio
import json
import tempfile
import unittest
from pathlib import Path

from worker.agents import AgentSpec
from worker.pipeline import BUNDLE_EVIDENCE, _owned_claims, contrarian_brief


def spec(components):
    return AgentSpec("x", 1, "X", "agentic", "agent_research", "p", tuple(components), (), "RoleReport", 1, 0.1, 10)


class PipelineTests(unittest.TestCase):
    def test_claims_outside_owned_components_are_dropped(self):
        out = {"claims": [{"claim_id": "x-1", "component": "traction"}, {"claim_id": "x-2", "component": "social"}]}
        kept = _owned_claims(spec(["traction"]), out)
        self.assertEqual([c["claim_id"] for c in kept], ["x-1"])

    def test_contrarian_risk_claims_use_new_risk_claims(self):
        out = {"new_risk_claims": [{"claim_id": "contrarian-1", "component": "risk"}, {"claim_id": "contrarian-2", "component": "traction"}]}
        kept = _owned_claims(spec(["risk"]), out)
        self.assertEqual([c["claim_id"] for c in kept], ["contrarian-1"])



class ContrarianClaimsTests(unittest.TestCase):
    """The claims file sits in the devil's advocate's own run directory, the
    only place workspace_read lets it read, and the brief names every id."""

    def test_the_brief_names_the_file_and_every_claim_id(self):
        claims = {f"project-{i}": {"claim_id": f"project-{i}"} for i in range(1, 4)}
        brief = contrarian_brief(claims)
        self.assertIn(BUNDLE_EVIDENCE, brief)
        for cid in claims:
            self.assertIn(cid, brief)
        self.assertIn("3 claims", brief)

    def test_a_long_list_is_capped_and_counted(self):
        claims = {f"c-{i}": {} for i in range(130)}
        brief = contrarian_brief(claims)
        self.assertIn("c-119", brief)
        self.assertNotIn("c-120,", brief)
        self.assertIn("and 10 more", brief)

    def test_workspace_read_reaches_the_file_and_the_old_path_is_refused(self):
        from worker.tools import ToolContext, dispatch
        root = Path(tempfile.mkdtemp())
        run_dir = root / "runs" / "run-1"
        run_dir.mkdir(parents=True)
        claims = [{"claim_id": "project-2", "claim": "4,100 monthly users."}]
        (run_dir / BUNDLE_EVIDENCE).write_text("\n".join(json.dumps(c) for c in claims))
        (root / "runs" / "bundle-x.jsonl").write_text("outside")
        ctx = ToolContext("run-1", run_dir, None, [])
        out, ok = asyncio.run(dispatch(ctx, "workspace_read", {"path": BUNDLE_EVIDENCE}))
        self.assertTrue(ok)
        self.assertIn("project-2", out)
        out, ok = asyncio.run(dispatch(ctx, "workspace_read", {"path": str(root / "runs" / "bundle-x.jsonl")}))
        self.assertFalse(ok)


if __name__ == "__main__":
    unittest.main()
