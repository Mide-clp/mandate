"""Carried from crypto-research-harness worker/worker/facts/resolver_known.py.
The legacy coin_resolver correction list; the Go prices package keeps the
same table (prices.KnownCoins)."""
KNOWN: dict[str, str] = {
    "ARB": "arbitrum", "SOL": "solana", "SUI": "sui", "ZEC": "zcash", "OP": "optimism",
    "TIA": "celestia", "SEI": "sei-network", "APT": "aptos", "INJ": "injective-protocol",
    "TON": "the-open-network", "POL": "polygon-ecosystem-token", "RENDER": "render-token",
}
