"""What each registry metric measures, in plain words (operator, 18 Oct 2026:
"for when thesis breaks, we don't see the data compared, for instance pump
thesis just broke, but I don't know by what figures it does").

A condition shows these words under its claim ("Measures: total value
locked"), so a claim about revenue that reads total value locked shows the
mismatch at a glance. Each label is a short noun phrase, lower case, that
fits after "Measures:" and before "read $347.5M".

The core reads the same table from core/internal/figures/metric_labels.json,
written by this module: python -m worker.facts.labels > ../core/internal/figures/metric_labels.json
(from worker/). tests/test_thesis_figures.py keeps the two equal.
"""
import json
import sys

METRIC_LABELS: dict[str, str] = {
    "price.spot": "the price",
    "price.pct_from_cost": "the price against your average cost",
    "price.pct_from_ath": "the price against its all time high",
    "price.pct_from_52w_low": "the price above its 52 week low",
    "tech.rsi_14": "the daily RSI(14)",
    "tech.above_200w_ma": "whether the price is above its 200 week average",
    "fund.revenue_growth_yoy": "revenue growth, year on year",
    "fund.gross_margin": "the gross margin",
    "fund.ebitda_margin": "the EBITDA margin",
    "fund.debt_to_equity": "debt to equity",
    "fund.current_ratio": "the current ratio",
    "val.ps_ratio": "price to sales",
    "val.forward_pe": "the forward price to earnings",
    "val.ps_percentile_5y": "where price to sales sits in its own 5 year range",
    "est.revenue_cy": "this year's consensus revenue",
    "est.revenue_ny": "next year's consensus revenue",
    "est.revenue_ny_low": "the lowest revenue estimate for next year",
    "est.revenue_ny_high": "the highest revenue estimate for next year",
    "est.analysts_ny": "how many analysts estimate next year's revenue",
    "est.revenue_growth_ny": "expected revenue growth next year",
    "val.enterprise_value": "the enterprise value",
    "val.net_cash": "net cash",
    "val.shares_outstanding": "shares outstanding",
    "val.ev_to_revenue_cy": "enterprise value to this year's revenue",
    "val.ev_to_revenue_ny": "enterprise value to next year's revenue",
    "consensus.target_mean": "the mean analyst price target",
    "consensus.recommendation_mean": "the mean analyst recommendation",
    "consensus.analyst_count": "how many analysts cover it",
    "positioning.short_pct_float": "short interest as a share of the float",
    "positioning.short_ratio": "days to cover the short interest",
    "event.days_to_earnings": "days to the next earnings",
    "event.material_filing_7d": "material filings in the last 7 days",
    "event.insider_sells_30d": "insider sales in the last 30 days",
    "chain.tvl": "total value locked",
    "chain.tvl_change_30d": "the 30 day change in total value locked",
    "revenue.fees_30d": "protocol fees over 30 days",
    "revenue.fees_1y": "protocol fees over the last year",
    "value.mcap_to_fees": "market cap to a year's fees",
    "value.ath": "the all time high price",
    "value.market_cap": "the market cap",
    "value.fdv": "the fully diluted valuation",
    "value.fdv_to_mcap": "fully diluted value to market cap",
    "supply.circulating_pct": "the share of supply circulating",
    "supply.unlock_overhang_pct": "the share of supply still to unlock",
    "social.reddit_subscribers": "Reddit subscribers",
    "social.reddit_active_48h": "Reddit accounts active in 48 hours",
    "social.reddit_active_change_30d": "the 30 day change in active Reddit accounts",
    "dev.prs_merged_30d": "pull requests merged in 30 days",
    "dev.commits_4w": "commits in the last 4 weeks",
    "dev.issue_close_ratio": "the share of issues closed",
    "regime.fear_greed": "the crypto Fear and Greed index",
    "value.mcap_dominance": "its share of total crypto market cap",
    "price.change_90d": "the price change over 90 days",
    "flow.volume_7d_vs_30d": "seven day volume against its 30 day pace",
    "supply.unlocked_pct": "the share of supply CoinMarketCap counts as unlocked",
    "regime.btc_dominance": "bitcoin's share of total crypto market cap",
    "regime.cmc_fear_greed": "CoinMarketCap's fear and greed index",
    "category.mcap_change_30d": "its category's market cap change over 30 days",
    "sentiment.news_score_7d": "news sentiment over 7 days",
    "consensus.target_median": "the median analyst price target",
    "consensus.target_trend_90d": "the change in the average analyst target",
    "consensus.net_upgrades_90d": "analyst upgrades less downgrades over 90 days",
    "sentiment.news_score_30d": "news sentiment over 30 days",
    "sentiment.article_count_7d": "articles in the last 7 days",
    "flow.volume_vs_20d": "trading volume against its 20 day average",
    "flow.range_compression_20v60": "the 20 day trading range against the 60 day",
    "theme.basket_rel_btc_30d": "the basket's return against BTC over 30 days",
    "theme.basket_rel_btc_7d": "the basket's return against BTC over 7 days",
    "theme.breadth_30d": "the share of members up over 30 days",
    "theme.mcap_share_change_30d": "the change in the theme's share of crypto market cap",
    "theme.volume_ratio_7v30": "member volume, 7 days against 30",
    "theme.leader_rel_btc_30d": "the leader's return against BTC over 30 days",
    "theme.leader_drawdown_pct": "how far a member sits below its high",
    "theme.corr_30d": "how closely two members move together",
    "theme.tvl_change_30d": "the 30 day change in the category's total value locked",
    "theme.basket_rel_spy_30d": "the basket's return against SPY over 30 days",
    "theme.basket_rel_spy_7d": "the basket's return against SPY over 7 days",
    "theme.leader_rel_spy_30d": "the leader's return against SPY over 30 days",
    "theme.etf_rel_spy_30d": "the theme's ETF against SPY over 30 days",
    "theme.news_velocity_7v28": "news volume, 7 days against 28",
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
