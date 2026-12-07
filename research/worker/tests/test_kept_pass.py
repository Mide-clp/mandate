"""The daily condition check runs only on coins a user still has."""
import unittest
from unittest import mock

from worker.thesis import monitor


class KeptPass(unittest.TestCase):
    def run_pass(self, kept, subject_id=None):
        theses = [{"id": 1, "subject_id": "a", "ticker": "A"}, {"id": 2, "subject_id": "b", "ticker": "B"}]
        checked = []
        with mock.patch.object(monitor.store, "list_active_theses", return_value=theses), \
             mock.patch.object(monitor.store, "kept_subjects", return_value=kept), \
             mock.patch.object(monitor, "_evaluate_thesis_blocking", side_effect=lambda tid, ctx: checked.append(tid) or {}), \
             mock.patch.object(monitor, "run_lock_pass", return_value={}):
            monitor.run_daily_pass(subject_id)
        return checked

    def test_only_kept_coins_are_checked(self):
        self.assertEqual(self.run_pass({"b"}), [2])

    def test_nothing_kept_checks_nothing(self):
        self.assertEqual(self.run_pass(set()), [])

    def test_before_the_core_has_said_every_coin_is_checked(self):
        self.assertEqual(self.run_pass(None), [1, 2])

    def test_one_coin_asked_for_is_checked(self):
        self.assertEqual(self.run_pass(set(), subject_id="a"), [1])


if __name__ == "__main__":
    unittest.main()
