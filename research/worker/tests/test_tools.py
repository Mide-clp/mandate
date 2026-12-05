import asyncio
import tempfile
import unittest
from pathlib import Path

from worker.tools import REGISTRY, ToolContext, dispatch, to_openai


class FakeConn:
    def execute(self, *a, **k):
        class R:
            def fetchone(self_inner):
                return None
        return R()


def ctx(tmp: str, allowed=("api.coingecko.com",)) -> ToolContext:
    return ToolContext("run-1", Path(tmp), FakeConn(), list(allowed), replay=False, snapshots={})


class ToolTests(unittest.TestCase):
    def test_openai_adapter_renders_every_named_tool(self):
        defs = to_openai(("fetch", "workspace_read", "nope"))
        self.assertEqual([d["function"]["name"] for d in defs], ["fetch", "workspace_read"])
        self.assertIn("url", defs[0]["function"]["parameters"]["properties"])

    def test_private_network_fetch_is_denied_not_raised(self):
        with tempfile.TemporaryDirectory() as tmp:
            for url in ("http://localhost:8787/api/settings", "http://169.254.169.254/latest", "http://postgres:5432/", "http://172.18.0.2/"):
                result, allowed = asyncio.run(dispatch(ctx(tmp), "fetch", {"url": url}))
                self.assertFalse(allowed, url)
                self.assertIn("allowlist", result)

    def test_allowlist_narrows_when_set(self):
        from worker.config import SETTINGS
        saved = SETTINGS.allowed_domains
        SETTINGS.allowed_domains = ["api.coingecko.com"]
        try:
            with tempfile.TemporaryDirectory() as tmp:
                result, allowed = asyncio.run(dispatch(ctx(tmp), "fetch", {"url": "https://example.com/x"}))
                self.assertFalse(allowed)
        finally:
            SETTINGS.allowed_domains = saved

    def test_workspace_write_cannot_escape(self):
        with tempfile.TemporaryDirectory() as tmp:
            result, allowed = asyncio.run(dispatch(ctx(tmp), "workspace_write", {"path": "../../etc/x", "content": "no"}))
            self.assertFalse(allowed)
            result, allowed = asyncio.run(dispatch(ctx(tmp), "workspace_write", {"path": "notes.md", "content": "ok"}))
            self.assertTrue(allowed)
            self.assertEqual((Path(tmp) / "notes.md").read_text(), "ok")

    def test_evidence_append_validates_claims(self):
        with tempfile.TemporaryDirectory() as tmp:
            bad, allowed = asyncio.run(dispatch(ctx(tmp), "evidence_append", {"claim": {"claim": "x"}}))
            self.assertTrue(allowed)  # a validation error is a tool error the model can fix, not a denial
            self.assertIn("error", bad)
            good, _ = asyncio.run(dispatch(ctx(tmp), "evidence_append", {"claim": {
                "claim_id": "project-1", "claim": "fees exist", "component": "traction", "source_url": "https://api.llama.fi/x",
                "retrieved_at": "2026-10-09T00:00:00Z", "excerpt": "total30d: 1", "supports": True, "reliability": "primary"}}))
            self.assertIn("recorded project-1", good)
            self.assertEqual(len((Path(tmp) / "evidence.jsonl").read_text().splitlines()), 1)

    def test_unknown_tool(self):
        with tempfile.TemporaryDirectory() as tmp:
            result, allowed = asyncio.run(dispatch(ctx(tmp), "shell", {}))
        self.assertFalse(allowed)


if __name__ == "__main__":
    unittest.main()
