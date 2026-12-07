"""A missing fact's reason is one plain sentence; the raw text stays in detail."""
import unittest

from mandate_worker.facts.plain import plain_reason, COULD_NOT_READ

CASES = {
    "CoinGecko reports no developer_data.commit_count_4_weeks for jito-governance-token": "CoinGecko has no code activity for this coin.",
    "CoinGecko lists no GitHub repository for x; CoinGecko reports total_issues=None for x, cannot form a ratio": "CoinGecko lists no code repository for this coin.",
    "HTTPError: HTTP Error 403: rate limit exceeded; only 0 snapshot(s) of pull_requests_merged for orca, needs 30 days of history": "Mandate has not kept this long enough yet: it needs 30 days of readings.",
    "jto: 'jto' is not a chain DefiLlama tracks; JTO: 'JTO' is not a chain DefiLlama tracks": "DefiLlama does not track money kept in this coin's app.",
    "only 1 day(s) of Mandate's own discord readings; a condition needs 5": "Mandate has read Discord on 1 day so far and needs 5 days before it can use it.",
    "no discord reading: Discord invite 98SPpykTf5 is invalid or expired": "The project's Discord invite no longer works.",
    "no telegram reading: no public Telegram channel listed": "The project lists no public Telegram channel.",
    "HTTPError: HTTP Error 500: Internal Server Error": COULD_NOT_READ,
    "URLError: <urlopen error [Errno -5] No address associated with hostname>": COULD_NOT_READ,
    "no coingecko_id on this asset": "CoinGecko does not list this coin.",
    None: "The source had no number for it when the facts were gathered.",
}


class PlainReason(unittest.TestCase):
    def test_raw_reasons_read_as_plain_words(self):
        for raw, want in CASES.items():
            with self.subTest(raw=raw):
                self.assertEqual(plain_reason(raw), want)

    def test_no_field_names_codes_or_ids(self):
        for raw in CASES:
            line = plain_reason(raw)
            self.assertNotRegex(line, r"_|=|None|HTTP|\(s\)|jito-governance")


if __name__ == "__main__":
    unittest.main()
