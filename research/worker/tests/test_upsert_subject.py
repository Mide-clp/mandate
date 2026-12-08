"""A coin named by its address is one subject whatever name a job carries
(8 Dec: a JUP dive with no name made a second, unnamed JUP)."""
import unittest
import uuid

from tests import scripted as replay
from worker import db

DSN = replay.safe_dsn()


@unittest.skipUnless(DSN, "needs MANDATE_RESEARCH_TEST_DSN")
class OneRowPerAddress(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def test_same_address_any_name_is_one_subject(self):
        mint = "Test" + uuid.uuid4().hex[:28]
        named = db.upsert_subject(self.conn, {"kind": "token", "chain": "solana", "identifier": mint, "name": "Jupiter"})
        self.conn.execute("update subjects set symbol = 'TST' where id = %s", (named,))
        try:
            self.assertEqual(db.upsert_subject(self.conn, {"kind": "token", "chain": "solana", "identifier": mint, "name": None}), named)
            self.assertEqual(db.upsert_subject(self.conn, {"kind": "token", "chain": "solana", "identifier": mint, "name": "Other"}), named)
            n = self.conn.execute("select count(*) as n from subjects where identifier = %s", (mint,)).fetchone()["n"]
            self.assertEqual(n, 1)
        finally:
            self.conn.execute("delete from subjects where identifier = %s", (mint,))

    def test_a_project_with_no_address_still_keys_on_its_name(self):
        name = "Project " + uuid.uuid4().hex[:8]
        a = db.upsert_subject(self.conn, {"kind": "project", "name": name})
        try:
            self.assertEqual(db.upsert_subject(self.conn, {"kind": "project", "name": name}), a)
        finally:
            self.conn.execute("delete from subjects where id = %s", (a,))
