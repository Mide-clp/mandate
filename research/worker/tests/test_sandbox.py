"""The research sandbox: file tools stay in the run directory on the Claude
SDK path, and the fetch tool refuses private addresses on every hop and caps
the body. No network: names resolve through a stub and HTTP is served by
httpx.MockTransport from recorded shapes."""
import asyncio
import os
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import httpx

from worker import policy
from worker import tools as tools_mod
from worker.hooks import Audit
from worker.tools import ToolContext, dispatch


class FakeConn:
    def execute(self, *a, **k):
        class R:
            def fetchone(self_inner):
                return None
        return R()

    def commit(self):
        pass


def run(coro):
    return asyncio.run(coro)


def ctx(tmp: str) -> ToolContext:
    return ToolContext("run-1", Path(tmp), FakeConn(), [], replay=False, snapshots={})


# name -> addresses, as a resolver would answer
DNS = {
    "public.example": ["93.184.215.14"],
    "second.example": ["93.184.215.15"],
    "loopback.example": ["127.0.0.1"],
    "ten.example": ["10.1.2.3"],
    "docker.example": ["172.20.0.5"],
    "edge172.example": ["172.31.255.254"],
    "metadata.example": ["169.254.169.254"],
    "mixed.example": ["93.184.215.14", "10.0.0.7"],
    "v6loop.example": ["::1"],
    "mapped.example": ["::ffff:127.0.0.1"],
}


async def fake_resolve(host: str, port: int) -> list[str]:
    if host not in DNS:
        raise OSError("no such host")
    return DNS[host]


class Recorder:
    """A recorded web: each URL maps to a response; every request is kept."""

    def __init__(self, routes):
        self.routes = routes
        self.seen: list[str] = []

    def handler(self, request: httpx.Request) -> httpx.Response:
        url = str(request.url)
        self.seen.append(url)
        make = self.routes.get(url)
        if make is None:
            return httpx.Response(404, text="not recorded")
        return make()

    def client(self, ua: str) -> httpx.AsyncClient:
        return httpx.AsyncClient(transport=httpx.MockTransport(self.handler), follow_redirects=False)


class FileToolSandboxTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.run_dir = Path(self.tmp.name) / "runs" / "r1"
        self.run_dir.mkdir(parents=True)
        (self.run_dir / "notes.md").write_text("ok")
        self.guard = policy.make_guard(self.run_dir)

    def tearDown(self):
        self.tmp.cleanup()

    def decide(self, tool, tool_input):
        res = run(self.guard(tool, tool_input, None))
        return isinstance(res, policy.PermissionResultAllow)

    def test_file_tools_are_not_pre_approved(self):
        for t in ("Read", "Glob", "Grep"):
            self.assertNotIn(t, policy.ALLOWED_TOOLS)

    def test_read_glob_grep_cannot_reach_run_secrets(self):
        denied = [
            ("Read", {"file_path": "/run/secrets/helius_api_key"}),
            ("Read", {"file_path": "../../../run/secrets/helius_api_key"}),
            ("Read", {"file_path": "~/.ssh/id_ed25519"}),
            ("Read", {}),
            ("Glob", {"pattern": "/run/secrets/*"}),
            ("Glob", {"pattern": "*", "path": "/run/secrets"}),
            ("Glob", {"pattern": "../../**/*"}),
            ("Grep", {"pattern": "api", "path": "/run/secrets"}),
            ("Grep", {"pattern": "api", "path": "/run"}),
            ("Grep", {"pattern": "api", "glob": "../../*"}),
            ("Grep", {"pattern": "api", "path": str(self.run_dir.parent)}),  # another run's files
            ("LS", {"path": "/run/secrets"}),
        ]
        for tool, inp in denied:
            self.assertFalse(self.decide(tool, inp), (tool, inp))
            self.assertIsNotNone(policy.path_denial(tool, inp, self.run_dir), (tool, inp))

    def test_inside_the_run_directory_is_allowed(self):
        allowed = [
            ("Read", {"file_path": "notes.md"}),
            ("Read", {"file_path": str(self.run_dir / "notes.md")}),
            ("Glob", {"pattern": "**/*.md"}),
            ("Glob", {"pattern": str(self.run_dir) + "/*.md"}),
            ("Grep", {"pattern": "ok"}),
            ("Grep", {"pattern": "ok", "path": "snapshots", "glob": "*.txt"}),
        ]
        for tool, inp in allowed:
            self.assertTrue(self.decide(tool, inp), (tool, inp))

    def test_symlink_out_of_the_run_directory_is_refused(self):
        outside = Path(self.tmp.name) / "secret.txt"
        outside.write_text("<SECRET_PLACEHOLDER>")
        (self.run_dir / "link.txt").symlink_to(outside)
        self.assertFalse(self.decide("Read", {"file_path": "link.txt"}))

    def test_writes_stay_in_the_run_directory(self):
        self.assertTrue(self.decide("Write", {"file_path": str(self.run_dir / "evidence.jsonl")}))
        self.assertFalse(self.decide("Write", {"file_path": str(self.run_dir.parent / "other" / "x")}))

    def test_audit_hook_repeats_the_file_check(self):
        audit = Audit("run-1", self.run_dir, FakeConn())
        with mock.patch("worker.hooks.db.record_tool_call"), mock.patch("worker.hooks.db.kill_switch_on", return_value=False):
            out = run(audit.pre({"tool_name": "Read", "tool_input": {"file_path": "/run/secrets/core_token"}}, "t1", None))
            self.assertEqual(out["hookSpecificOutput"]["permissionDecision"], "deny")
            self.assertEqual(run(audit.pre({"tool_name": "Read", "tool_input": {"file_path": "notes.md"}}, "t2", None)), {})

    def test_mcp_tools_need_an_explicit_entry(self):
        self.assertFalse(self.decide("mcp__anything__read_file", {}))
        with mock.patch.object(policy, "ALLOWED_MCP_TOOLS", frozenset({"mcp__facts__lookup"})):
            self.assertTrue(self.decide("mcp__facts__lookup", {}))
            self.assertFalse(self.decide("mcp__facts__other", {}))


class HostRuleTests(unittest.TestCase):
    def test_real_sites_are_not_caught_by_prefixes(self):
        for url in ("https://coredao.org/", "https://app.workers.dev/x", "https://foo.workers.dev/", "https://10x.finance/",
                    "https://metadata.io/", "https://localhost-tools.com/", "https://postgresql.org/docs", "https://0xproject.com/"):
            self.assertTrue(policy._domain_allowed(url), url)

    def test_private_names_and_literals_are_blocked(self):
        for url in ("http://core:8787/api/settings", "http://postgres:5432/", "http://worker/", "http://localhost/",
                    "http://api.localhost/", "http://metadata.google.internal/", "http://host.docker.internal/",
                    "http://127.0.0.1/", "http://10.0.0.1/", "http://172.16.0.1/", "http://172.31.0.1/", "http://192.168.1.1/",
                    "http://169.254.169.254/latest/meta-data", "http://0.0.0.0/", "http://[::1]/", "http://[::ffff:127.0.0.1]/",
                    "http://100.64.0.1/", "file:///run/secrets/x", "http://intranet/"):
            self.assertFalse(policy._domain_allowed(url), url)
        # 172.15 and 172.32 are public; only 172.16/12 is private.
        self.assertTrue(policy._domain_allowed("http://172.32.0.1/"))


class FetchSandboxTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.patches = [mock.patch.object(policy, "resolve_host", fake_resolve),
                        mock.patch("worker.db.record_snapshot")]
        for p in self.patches:
            p.start()

    def tearDown(self):
        for p in self.patches:
            p.stop()
        self.tmp.cleanup()

    def fetch(self, rec: Recorder, url: str):
        with mock.patch.object(tools_mod, "_client", rec.client):
            return run(dispatch(ctx(self.tmp.name), "fetch", {"url": url}))

    def test_public_name_resolving_privately_is_refused(self):
        for host in ("loopback.example", "ten.example", "docker.example", "edge172.example", "metadata.example",
                     "mixed.example", "v6loop.example", "mapped.example"):
            rec = Recorder({f"https://{host}/": lambda: httpx.Response(200, text="should not be read")})
            result, allowed = self.fetch(rec, f"https://{host}/")
            self.assertFalse(allowed, host)
            self.assertIn("private address", result, host)
            self.assertEqual(rec.seen, [], host)

    def test_unresolvable_name_is_refused(self):
        rec = Recorder({})
        result, allowed = self.fetch(rec, "https://nowhere.example/")
        self.assertFalse(allowed)
        self.assertEqual(rec.seen, [])

    def test_redirect_to_core_is_refused(self):
        rec = Recorder({
            "https://public.example/go": lambda: httpx.Response(302, headers={"location": "http://core:8787/api/settings"}),
            "http://core:8787/api/settings": lambda: httpx.Response(200, text="<SETTINGS_PLACEHOLDER>"),
        })
        result, allowed = self.fetch(rec, "https://public.example/go")
        self.assertFalse(allowed)
        self.assertNotIn("http://core:8787/api/settings", rec.seen)

    def test_redirect_to_a_name_resolving_privately_is_refused(self):
        rec = Recorder({
            "https://public.example/go": lambda: httpx.Response(301, headers={"location": "https://metadata.example/latest"}),
            "https://metadata.example/latest": lambda: httpx.Response(200, text="<CREDENTIALS_PLACEHOLDER>"),
        })
        result, allowed = self.fetch(rec, "https://public.example/go")
        self.assertFalse(allowed)
        self.assertIn("private address", result)
        self.assertEqual(rec.seen, ["https://public.example/go"])

    def test_relative_and_public_redirects_are_followed(self):
        rec = Recorder({
            "https://public.example/a": lambda: httpx.Response(302, headers={"location": "/b"}),
            "https://public.example/b": lambda: httpx.Response(302, headers={"location": "https://second.example/c"}),
            "https://second.example/c": lambda: httpx.Response(200, text="hello", headers={"content-type": "text/plain"}),
        })
        result, allowed = self.fetch(rec, "https://public.example/a")
        self.assertTrue(allowed)
        self.assertIn("status 200", result)
        self.assertIn("hello", result)

    def test_redirect_loop_is_capped(self):
        rec = Recorder({"https://public.example/loop": lambda: httpx.Response(302, headers={"location": "/loop"})})
        result, allowed = self.fetch(rec, "https://public.example/loop")
        self.assertFalse(allowed)
        self.assertIn("redirects", result)
        self.assertEqual(len(rec.seen), tools_mod.MAX_REDIRECTS + 1)

    def test_body_is_capped(self):
        big = b"a" * (tools_mod.MAX_FETCH_BYTES + 500_000)

        def stream():
            async def chunks():
                for i in range(0, len(big), 65536):
                    yield big[i:i + 65536]
            return httpx.Response(200, headers={"content-type": "text/plain"}, content=chunks())

        rec = Recorder({"https://public.example/big": stream})
        result, allowed = self.fetch(rec, "https://public.example/big")
        self.assertTrue(allowed)
        self.assertIn(f"cut at {tools_mod.MAX_FETCH_BYTES} bytes", result)
        self.assertIn(f"chars of {tools_mod.MAX_FETCH_BYTES}", result)
        snaps = list((Path(self.tmp.name) / "snapshots").glob("*.txt"))
        self.assertEqual(len(snaps), 1)
        self.assertLess(snaps[0].stat().st_size, tools_mod.MAX_FETCH_BYTES + 1000)

    def test_webfetch_guard_resolves_too(self):
        guard = policy.make_guard(Path(self.tmp.name))
        res = run(guard("WebFetch", {"url": "https://loopback.example/"}, None))
        self.assertIsInstance(res, policy.PermissionResultDeny)
        res = run(guard("WebFetch", {"url": "https://public.example/"}, None))
        self.assertIsInstance(res, policy.PermissionResultAllow)


if __name__ == "__main__":
    unittest.main()
