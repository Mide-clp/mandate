"""Unit tests for the model policy resolution. Run inside the worker image:
docker compose run --rm --entrypoint python worker -m unittest discover -s tests"""
import unittest

from worker.models import Choice, ProviderUnavailable, choose, is_provider_outage, next_cheaper, resolve

POLICY = {
    "agent_research": [
        Choice("deepseek", "deepseek-reasoner", "standard"),
        Choice("anthropic", "claude-sonnet-5-5", "standard"),
        Choice("anthropic", "claude-haiku-5-5", "cheap"),
    ],
    "classify": [Choice("google", "gemini-3.5-flash", "cheap"), Choice("anthropic", "claude-haiku-5-5", "cheap")],
}


def keys(*present):
    return lambda p: p in present


class ResolveTests(unittest.TestCase):
    def test_user_order_is_respected_when_runner_exists(self):
        c, skipped = resolve("classify", POLICY, share_left=1.0, usable=lambda p: True, has_key=keys("google", "anthropic"))
        self.assertEqual(c.provider, "google")
        self.assertEqual(skipped, [])

    def test_user_order_wins_when_the_first_entry_has_a_key_and_a_runner(self):
        c, skipped = resolve("agent_research", POLICY, share_left=1.0, usable=lambda p: True, has_key=keys("deepseek", "anthropic"))
        self.assertEqual(c.provider, "deepseek")
        self.assertEqual(skipped, [])

    def test_provider_without_a_runner_is_skipped_with_reason(self):
        policy = {"agent_research": [Choice("mistral", "mistral-large", "standard"), Choice("anthropic", "claude-sonnet-5-5", "standard")]}
        c, skipped = resolve("agent_research", policy, share_left=1.0, usable=lambda p: True, has_key=keys("mistral", "anthropic"))
        self.assertEqual(c.provider, "anthropic")
        self.assertEqual(skipped[0].reason, "no runner yet")

    def test_missing_key_and_cooldown_are_skipped(self):
        c, skipped = resolve("classify", POLICY, share_left=1.0, usable=lambda p: p != "google", has_key=keys("google", "anthropic"))
        self.assertEqual(c.provider, "anthropic")
        self.assertEqual(skipped[0].reason, "provider in cooldown")
        c, skipped = resolve("classify", POLICY, share_left=1.0, usable=lambda p: True, has_key=keys("anthropic"))
        self.assertEqual(skipped[0].reason, "no key mounted")

    def test_low_budget_drops_to_cheap(self):
        c, skipped = resolve("agent_research", POLICY, share_left=0.1, usable=lambda p: True, has_key=keys("anthropic"))
        self.assertEqual(c.model, "claude-haiku-5-5")
        self.assertIn("needs more budget", skipped[-1].reason)

    def test_nothing_usable_raises_with_every_reason(self):
        with self.assertRaises(ProviderUnavailable) as ctx:
            choose("agent_research", POLICY, share_left=1.0, usable=lambda p: True, has_key=keys())
        self.assertIn("no key mounted", str(ctx.exception))
        self.assertIn("deepseek/deepseek-reasoner", str(ctx.exception))

    def test_next_cheaper_follows_user_order(self):
        current = POLICY["agent_research"][1]
        alt = next_cheaper("agent_research", POLICY, current, share_left=1.0, usable=lambda p: True, has_key=keys("anthropic"))
        self.assertEqual(alt.model, "claude-haiku-5-5")

    def test_outage_detection(self):
        self.assertTrue(is_provider_outage("Error 429: rate_limit_error"))
        self.assertTrue(is_provider_outage("insufficient credits"))
        self.assertFalse(is_provider_outage("report failed validation"))


if __name__ == "__main__":
    unittest.main()
