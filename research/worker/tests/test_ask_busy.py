"""A question meets a busy AI service: tried again within seconds, then back
in line for a minute or two, never a flat 20 minutes."""
import unittest

from worker import asks


class Busy(Exception):
    pass


class Caller:
    def __init__(self, fails, error="gemini 503: This model is currently experiencing high demand. UNAVAILABLE"):
        self.fails, self.error, self.calls = fails, error, 0

    def json(self, *args, **kw):
        self.calls += 1
        if self.calls <= self.fails:
            raise Busy(self.error)
        return {"answer": "ok"}


class AskBusyTests(unittest.TestCase):
    def test_a_busy_service_is_tried_again_within_seconds(self):
        slept = []
        c = Caller(fails=2)
        self.assertEqual(asks.ask_json(c, "compile", "s", "u", sleep=slept.append), {"answer": "ok"})
        self.assertEqual((c.calls, slept), (3, list(asks.BUSY_WAITS)))

    def test_still_busy_after_the_tries_goes_back_in_line(self):
        c = Caller(fails=9)
        with self.assertRaises(Busy):
            asks.ask_json(c, "compile", "s", "u", sleep=lambda s: None)
        self.assertEqual(c.calls, len(asks.BUSY_WAITS) + 1)

    def test_other_errors_are_not_tried_again(self):
        c = Caller(fails=1, error="the answer was not JSON")
        with self.assertRaises(Busy):
            asks.ask_json(c, "compile", "s", "u", sleep=lambda s: self.fail("slept"))
        self.assertEqual(c.calls, 1)

    def test_out_of_credit_is_not_tried_again(self):
        c = Caller(fails=1, error="anthropic 400: Your credit balance is too low to access the API")
        self.assertFalse(asks._busy(Busy(c.error)))
        with self.assertRaises(Busy):
            asks.ask_json(c, "compile", "s", "u", sleep=lambda s: self.fail("slept"))

    def test_back_in_line_for_minutes_that_grow(self):
        self.assertEqual([asks.retry_minutes({"deferrals": n}) for n in range(7)], [1, 2, 5, 10, 20, 20, 20])
        self.assertEqual(asks.retry_minutes({}), 1)


if __name__ == "__main__":
    unittest.main()


class OnlyKindsTests(unittest.TestCase):
    """research-asks (MANDATE_RESEARCH_ONLY_KINDS=asset_ask) claims questions only."""

    class Conn:
        def __init__(self):
            self.kinds = None

        def execute(self, sql, params):
            self.kinds = params[1]
            return self

        def fetchone(self):
            return None

    def test_a_questions_worker_claims_only_questions(self):
        from worker import db
        saved = db.ONLY_KINDS
        try:
            db.ONLY_KINDS = frozenset({"asset_ask"})
            c = self.Conn()
            db.claim_job(c, "w")
            self.assertEqual(c.kinds, ["asset_ask"])
            c = self.Conn()
            self.assertIsNone(db.claim_job(c, "w", skip={"asset_ask"}))
            self.assertIsNone(c.kinds)
            db.ONLY_KINDS = frozenset()
            c = self.Conn()
            db.claim_job(c, "w")
            self.assertEqual(c.kinds, list(db.KNOWN_KINDS))
        finally:
            db.ONLY_KINDS = saved
