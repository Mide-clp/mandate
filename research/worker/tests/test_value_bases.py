"""Value bases are computed in code, and scenario targets must rest on them."""
import unittest

from worker import review_check
from worker.facts import value_bases as vb


class Bases(unittest.TestCase):
    def test_peer_median_and_implied_price(self):
        coin = vb.multiples(mcap=700e6, fdv=1450e6, fees_30d=24.24e6, volume=47e6)
        peers = [vb.multiples(m, None, f, v) for m, f, v in
                 [(9e9, 80e6, 600e6), (3e9, 75e6, 420e6), (1e9, 23e6, 62e6), (500e6, 16e6, 37e6), (300e6, 9.5e6, 46e6)]]
        bases = {b["key"]: b for b in vb.bases_from(0.2056, coin, peers)}
        self.assertEqual(set(bases), {"fees", "volume"})  # no peer has an fdv
        fees = bases["fees"]
        self.assertEqual(fees["peers_used"], 5)
        self.assertAlmostEqual(fees["implied_price_usd"], 0.2056 * fees["peer_median"] / (700e6 / (24.24e6 * 365 / 30)), delta=0.001)

    def test_fewer_than_three_peers_is_no_basis(self):
        coin = vb.multiples(1e9, None, 10e6, 50e6)
        peers = [vb.multiples(2e9, None, 20e6, 60e6), vb.multiples(1e9, None, None, 30e6)]
        self.assertEqual(vb.bases_from(1.0, coin, peers), [])

    def test_narrow_categories_first(self):
        cats = ["Decentralized Finance (DeFi)", "Solana Ecosystem", "Liquid Staking Governance Tokens", "Multicoin Capital Portfolio",
                "Liquid Staking", "Made in USA"]
        self.assertEqual(vb.pick_category(cats), ["Liquid Staking Governance Tokens", "Liquid Staking", "Decentralized Finance (DeFi)"])

    def test_wrappers_and_dollars_are_not_peers(self):
        keep = [{"name": "Lido DAO", "symbol": "ldo"}, {"name": "Wormhole", "symbol": "w"}]
        drop = [{"name": "Lido Staked Ether", "symbol": "steth"}, {"name": "Wrapped stETH", "symbol": "wsteth"},
                {"name": "Dai", "symbol": "dai"}, {"name": "Ethena USDe", "symbol": "usde"}]
        self.assertTrue(all(vb.is_peer(r) for r in keep))
        self.assertFalse(any(vb.is_peer(r) for r in drop))

    def test_fees_sum_the_parent_protocol(self):
        f = vb.Fees.__new__(vb.Fees)
        f.table = [{"parentProtocol": "parent#jito", "total30d": 2.0e6}, {"parentProtocol": "parent#jito", "total30d": 3.5e6},
                   {"parentProtocol": "parent#other", "total30d": 9e6}, {"name": "Raydium AMM", "total30d": 4e6},
                   {"name": "Solana", "category": "Chain", "total30d": 11.7e6}]
        f.error, f.parents, f.alone = None, {"jito-governance-token": "parent#jito"}, {"raydium": "Raydium AMM"}
        f.chains = {"solana": "Solana"}
        self.assertEqual(f.of("jito-governance-token")[0], 5.5e6)
        self.assertEqual(f.of("raydium")[0], 4e6)
        self.assertIsNone(f.of("bonk")[0])
        self.assertEqual(f.of("solana"), (11.7e6, "DefiLlama, fees paid on Solana"))

    def test_sol_is_solana_not_its_wrapper(self):
        self.assertEqual(vb.resolve_id("So11111111111111111111111111111111111111112"), "solana")

    def test_a_chain_is_not_compared_with_payment_coins(self):
        self.assertIn("BTC", vb.PAYMENT_CHAINS)
        self.assertNotIn("ETH", vb.PAYMENT_CHAINS)
        self.assertEqual(vb.pick_category(["CoinList Launchpad", "Smart Contract Platform"]), ["Smart Contract Platform"])


BASES = [{"key": "fees"}, {"key": "fdv_fees"}, {"key": "volume"}]


def sc(name, target, basis):
    return {"name": name, "price_target_usd": target, "target_basis": basis}


class Targets(unittest.TestCase):
    def test_grounded_targets_pass(self):
        good = [sc("bear", 0.12, "volume: 8x a day of trading"), sc("base", 0.2, "fdv_fees at 5x"), sc("bull", 0.3, "fees: 3.3x")]
        self.assertEqual(review_check.target_offences(good, BASES), [])

    def test_missing_unbased_and_disordered_targets(self):
        bad = [sc("bear", None, ""), sc("base", 0.2, "the chart"), sc("bull", 0.3, "fees")]
        got = review_check.target_offences(bad, BASES)
        self.assertTrue(any(g.startswith("bear: price_target_usd") for g in got))
        self.assertTrue(any(g.startswith("base: target_basis") for g in got))
        order = [sc("bear", 0.3, "fees"), sc("base", 0.2, "fees"), sc("bull", 0.1, "fees")]
        self.assertIn("the price targets must run bear at most base at most bull", review_check.target_offences(order, BASES))

    def test_no_bases_asks_for_nothing(self):
        self.assertEqual(review_check.target_offences([sc("bear", None, "")], []), [])

    def test_longest_key_wins(self):
        self.assertEqual(review_check.basis_key("fdv_fees: 5x", ["fees", "fdv_fees"]), "fdv_fees")
        self.assertEqual(review_check.basis_key("fees, 3x", ["fees", "fdv_fees"]), "fees")


if __name__ == "__main__":
    unittest.main()


class Echo(unittest.TestCase):
    BASES = [{"key": "fees", "coin_multiple": 249.7, "peer_median": 627.9, "implied_price_usd": 150.4},
             {"key": "volume", "coin_multiple": 10.8, "peer_median": 20.3, "implied_price_usd": 113.0}]

    def test_cases_at_the_price_beside_far_bases_are_sent_back(self):
        from worker import review_check as rc
        scs = [sc("bear", 58.6, "volume: 10.5x"), sc("base", 59.8, "volume: 10.77x"), sc("bull", 60.4, "volume: 10.9x")]
        self.assertTrue(any("within 5%" in o for o in rc.target_offences(scs, self.BASES)))

    def test_cases_from_the_bases_pass(self):
        from worker import review_check as rc
        scs = [sc("bear", 45, "volume: 8x"), sc("base", 59.8, "volume: 10.8x"), sc("bull", 150, "fees: 627.9x")]
        self.assertEqual(rc.target_offences(scs, self.BASES), [])

    def test_bases_near_the_price_let_cases_sit_there(self):
        from worker import review_check as rc
        near = [{"key": "fees", "coin_multiple": 2.0, "peer_median": 2.1, "implied_price_usd": 0.21}]
        scs = [sc("bear", 0.196, "fees: 1.9x"), sc("base", 0.2, "fees: 2x"), sc("bull", 0.205, "fees: 2.1x")]
        self.assertEqual(rc.target_offences(scs, near), [])
