"""Carried from crypto-research-harness worker/worker/facts/labels.py.

What each registry metric measures, in plain words. A condition shows these
words under its claim ("Measures: total value locked"), so a claim about
revenue that reads total value locked shows the mismatch at a glance. Each
label is a short noun phrase, lower case, that fits after "Measures:" and
before "read $347.5M". Crypto only, with the CoinGecko community and
onchain metrics added.
"""
import json
import sys

METRIC_LABELS: dict[str, str] = {
    "price.spot": "the price",
    "price.pct_from_ath": "the price against its all time high",
    "price.pct_from_52w_low": "the price above its 52 week low",
    "price.change_90d": "the price change over 90 days",
    "tech.rsi_14": "the daily RSI(14)",
    "chain.tvl": "total value locked",
    "chain.tvl_change_30d": "the 30 day change in total value locked",
    "revenue.fees_30d": "protocol fees over 30 days",
    "revenue.fees_1y": "protocol fees over the last year",
    "value.mcap_to_fees": "market cap to a year's fees",
    "value.ath": "the all time high price",
    "value.market_cap": "the market cap",
    "value.fdv": "the fully diluted valuation",
    "value.fdv_to_mcap": "fully diluted value to market cap",
    "value.mcap_dominance": "its share of total crypto market cap",
    "supply.circulating_pct": "the share of supply circulating",
    "supply.unlock_overhang_pct": "the share of supply still to unlock",
    "social.reddit_subscribers": "Reddit subscribers",
    "social.reddit_active_48h": "Reddit accounts active in 48 hours",
    "social.reddit_active_change_30d": "the 30 day change in active Reddit accounts",
    "dev.prs_merged_30d": "pull requests merged in 30 days",
    "dev.commits_4w": "commits in the last 4 weeks",
    "dev.issue_close_ratio": "the share of issues closed",
    "flow.volume_vs_20d": "trading volume against its 20 day average",
    "flow.volume_7d_vs_30d": "seven day volume against its 30 day pace",
    "regime.fear_greed": "the crypto Fear and Greed index",
    "regime.btc_dominance": "bitcoin's share of total crypto market cap",
    "community.telegram_users": "members of its Telegram channel",
    "social.telegram_subscribers": "subscribers of its Telegram channel",
    "social.telegram_posts_7d": "posts on its Telegram channel in 7 days",
    "social.telegram_median_views": "median views a post on its Telegram channel",
    "social.discord_members": "members of its Discord server",
    "social.discord_online_pct": "the share of its Discord members online",
    "onchain.holders": "wallets holding it",
    "onchain.top10_pct": "the share held by its 10 largest wallets",
    "onchain.pool_liquidity_usd": "the money in its largest pools",
    "onchain.volume_24h": "trading in its largest pools over 24 hours",
}


def table() -> dict[str, dict]:
    """{metric: {label, unit}} for every registry metric, the core's copy."""
    from .registry import METRIC_REGISTRY
    out = {}
    for name, entry in sorted(METRIC_REGISTRY.items()):
        row = {"label": METRIC_LABELS.get(name, name), "unit": entry.get("unit") or ""}
        if entry.get("retired"):
            row["retired"] = entry["retired"]
        out[name] = row
    return out


def main() -> None:
    sys.stdout.write(json.dumps(table(), indent=1, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
