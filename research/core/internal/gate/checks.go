package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

func isToken(c Candidate) bool    { return c.Kind == "token" && c.Identifier != "" }
func isSolToken(c Candidate) bool { return isToken(c) && strings.EqualFold(c.Chain, "solana") }
func isProtocol(c Candidate) bool { return c.Kind == "protocol" }
func isCoin(c Candidate) bool     { return c.Kind == "coin" }

// skipped: the check could not run and will not be able to on a retry
// (the data does not exist). A hard check that is skipped fails; a soft
// one counts as not passed.
func skipped(why string) Result { return Result{Skipped: true, Error: why} }

// retryLater: the check could not run because a service errored. A hard
// check in this state sends the candidate back to the queue with a backoff.
func retryLater(err error) Result { return Result{Skipped: true, Retry: true, Error: err.Error()} }

// unconfigured: the operator has no key for the service this check needs,
// so the check does not apply to this install and counts for nothing.
func unconfigured(why string) Result { return Result{Skipped: true, NotConfigured: true, Error: why} }

func fail(claim, excerpt, url, rel, hash string, value float64) Result {
	return Result{Pass: false, Claim: claim, Excerpt: excerpt, SourceURL: url, Reliability: rel, BodyHash: hash, Value: value}
}

func pass(claim, excerpt, url, rel, hash string, value float64) Result {
	return Result{Pass: true, Claim: claim, Excerpt: excerpt, SourceURL: url, Reliability: rel, BodyHash: hash, Value: value}
}

func excerptJSON(v any) string {
	b, _ := json.Marshal(v)
	if len(b) > 600 {
		b = b[:600]
	}
	return string(b)
}

// ---- blocklist

type blocklist struct{}

func (blocklist) Name() string           { return "blocklist" }
func (blocklist) Component() string      { return "risk" }
func (blocklist) Hard() bool             { return true }
func (blocklist) Applies(Candidate) bool { return true }
func (blocklist) Run(_ context.Context, c Candidate, _ *clients.Clients, t Thresholds) Result {
	for _, b := range t.Blocklist {
		if strings.EqualFold(b, c.Identifier) || (c.Name != "" && strings.EqualFold(b, c.Name)) {
			return fail("identifier is on the blocklist", b, "settings://gate_thresholds", "official", "", 1)
		}
	}
	return pass("identifier is not on the blocklist", fmt.Sprintf("%d entries checked", len(t.Blocklist)), "settings://gate_thresholds", "official", "", 0)
}

// ---- solana mint

func mint(ctx context.Context, c Candidate, d *clients.Clients) (*clients.MintInfo, *clients.Resp, error) {
	return d.Solana.Mint(ctx, c.Identifier)
}

type mintAuthority struct{}

func (mintAuthority) Name() string             { return "mint_authority_revoked" }
func (mintAuthority) Component() string        { return "tokenomics" }
func (mintAuthority) Hard() bool               { return true }
func (mintAuthority) Applies(c Candidate) bool { return isSolToken(c) }
func (mintAuthority) Run(ctx context.Context, c Candidate, d *clients.Clients, _ Thresholds) Result {
	mi, r, err := mint(ctx, c, d)
	if err != nil {
		return retryLater(err)
	}
	ex := excerptJSON(map[string]any{"mintAuthority": mi.MintAuthority, "supply": mi.Supply, "program": mi.Owner})
	if mi.MintAuthority == nil {
		return pass("mint authority is revoked", ex, d.Solana.RPCURL(), "primary", r.Hash, 0)
	}
	return fail("mint authority is still set", ex, d.Solana.RPCURL(), "primary", r.Hash, 1)
}

type freezeAuthority struct{}

func (freezeAuthority) Name() string             { return "freeze_authority_revoked" }
func (freezeAuthority) Component() string        { return "onchain" }
func (freezeAuthority) Hard() bool               { return true }
func (freezeAuthority) Applies(c Candidate) bool { return isSolToken(c) }
func (freezeAuthority) Run(ctx context.Context, c Candidate, d *clients.Clients, _ Thresholds) Result {
	mi, r, err := mint(ctx, c, d)
	if err != nil {
		return retryLater(err)
	}
	ex := excerptJSON(map[string]any{"freezeAuthority": mi.FreezeAuthority})
	if mi.FreezeAuthority == nil {
		return pass("freeze authority is revoked", ex, d.Solana.RPCURL(), "primary", r.Hash, 0)
	}
	return fail("freeze authority is still set", ex, d.Solana.RPCURL(), "primary", r.Hash, 1)
}

type token2022 struct{}

func (token2022) Name() string             { return "token2022_extensions" }
func (token2022) Component() string        { return "risk" }
func (token2022) Hard() bool               { return true }
func (token2022) Applies(c Candidate) bool { return isSolToken(c) }
func (token2022) Run(ctx context.Context, c Candidate, d *clients.Clients, _ Thresholds) Result {
	mi, r, err := mint(ctx, c, d)
	if err != nil {
		return retryLater(err)
	}
	ex := excerptJSON(map[string]any{"program": mi.Owner, "extensions": mi.Extensions})
	bad := []string{}
	for _, e := range mi.Extensions {
		switch e {
		case "transferFeeConfig", "transferHook", "permanentDelegate", "nonTransferable", "defaultAccountState":
			bad = append(bad, e)
		}
	}
	if len(bad) == 0 {
		return pass("no dangerous Token-2022 extensions", ex, d.Solana.RPCURL(), "primary", r.Hash, 0)
	}
	return fail("dangerous Token-2022 extensions present: "+strings.Join(bad, ", "), ex, d.Solana.RPCURL(), "primary", r.Hash, float64(len(bad)))
}

type top10 struct{}

func (top10) Name() string      { return "top10_concentration" }
func (top10) Component() string { return "onchain" }

// Soft in version 1: pool and locker accounts are not excluded without GoPlus,
// so a raw top-ten share can be inflated by the liquidity pool itself.
func (top10) Hard() bool               { return false }
func (top10) Applies(c Candidate) bool { return isSolToken(c) }
func (top10) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	mi, _, err := mint(ctx, c, d)
	if err != nil {
		return retryLater(err)
	}
	accts, r, err := d.Solana.LargestAccounts(ctx, c.Identifier)
	if err != nil {
		return retryLater(err)
	}
	share, err := clients.TopShare(accts, mi.Supply, 10)
	if err != nil {
		return skipped(err.Error())
	}
	ex := excerptJSON(map[string]any{"top10_share": share, "accounts": len(accts), "note": "pool and locker accounts not excluded"})
	claim := fmt.Sprintf("top ten accounts hold %.1f%% of supply (raw, pools not excluded)", share*100)
	if share <= t.MaxTop10Share {
		return pass(claim, ex, d.Solana.RPCURL(), "primary", r.Hash, share)
	}
	return fail(claim, ex, d.Solana.RPCURL(), "primary", r.Hash, share)
}

type holders struct{}

func (holders) Name() string             { return "holder_count" }
func (holders) Component() string        { return "traction" }
func (holders) Hard() bool               { return false }
func (holders) Applies(c Candidate) bool { return isSolToken(c) }
func (holders) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	if !d.Solana.HasHelius() {
		return unconfigured("no helius key")
	}
	n, ok, r, err := d.Solana.HolderCountAtLeast(ctx, c.Identifier, t.MinHolders)
	if err != nil {
		return retryLater(err)
	}
	hash := ""
	if r != nil {
		hash = r.Hash
	}
	ex := excerptJSON(map[string]any{"holders_seen": n, "threshold": t.MinHolders})
	if ok {
		return pass(fmt.Sprintf("at least %d holders", t.MinHolders), ex, d.Solana.RPCURL(), "primary", hash, float64(n))
	}
	return fail(fmt.Sprintf("fewer than %d holders (%d seen)", t.MinHolders, n), ex, d.Solana.RPCURL(), "primary", hash, float64(n))
}

// ---- market (DexScreener)

func bestPair(ctx context.Context, c Candidate, d *clients.Clients) (*clients.DSPair, *clients.Resp, error) {
	pairs, r, err := d.DexScreener.TokenPairs(ctx, c.Chain, c.Identifier)
	if err != nil {
		return nil, r, err
	}
	if len(pairs) == 0 {
		return nil, r, fmt.Errorf("no pairs on dexscreener")
	}
	return &pairs[0], r, nil
}

type liquidity struct{}

func (liquidity) Name() string             { return "liquidity_usd" }
func (liquidity) Component() string        { return "liquidity" }
func (liquidity) Hard() bool               { return true }
func (liquidity) Applies(c Candidate) bool { return isToken(c) }
func (liquidity) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	p, r, err := bestPair(ctx, c, d)
	if err != nil {
		if strings.Contains(err.Error(), "no pairs") {
			return fail("no liquidity pair found on DexScreener", "[]", respURL(r), "secondary", respHash(r), 0)
		}
		return retryLater(err)
	}
	ex := excerptJSON(map[string]any{"dex": p.DexID, "pair": p.PairAddress, "liquidity_usd": p.Liquidity.Usd})
	claim := fmt.Sprintf("best pair liquidity is %.0f USD", p.Liquidity.Usd)
	if p.Liquidity.Usd <= 0 {
		return fail("best pair has no liquidity", ex, r.URL, "secondary", r.Hash, 0)
	}
	if p.Liquidity.Usd >= t.MinLiquidityUSD {
		return pass(claim, ex, r.URL, "secondary", r.Hash, p.Liquidity.Usd)
	}
	return fail(claim+fmt.Sprintf(", below %.0f", t.MinLiquidityUSD), ex, r.URL, "secondary", r.Hash, p.Liquidity.Usd)
}

type volToLiq struct{}

func (volToLiq) Name() string             { return "volume_to_liquidity" }
func (volToLiq) Component() string        { return "liquidity" }
func (volToLiq) Hard() bool               { return false }
func (volToLiq) Applies(c Candidate) bool { return isToken(c) }
func (volToLiq) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	p, r, err := bestPair(ctx, c, d)
	if err != nil && !strings.Contains(err.Error(), "no pairs") {
		return retryLater(err)
	}
	if err != nil || p.Liquidity.Usd <= 0 {
		return fail("no pair or zero liquidity, so no healthy volume", "[]", respURL(r), "secondary", respHash(r), 0)
	}
	ratio := p.Volume.H24 / p.Liquidity.Usd
	ex := excerptJSON(map[string]any{"volume_24h": p.Volume.H24, "liquidity_usd": p.Liquidity.Usd, "ratio": ratio})
	claim := fmt.Sprintf("24h volume to liquidity ratio is %.2f", ratio)
	if ratio >= t.MinVolToLiq && ratio <= t.MaxVolToLiq {
		return pass(claim, ex, r.URL, "secondary", r.Hash, ratio)
	}
	return fail(claim+" (outside the healthy band)", ex, r.URL, "secondary", r.Hash, ratio)
}

type pairAge struct{}

func (pairAge) Name() string             { return "pair_age" }
func (pairAge) Component() string        { return "risk" }
func (pairAge) Hard() bool               { return true }
func (pairAge) Applies(c Candidate) bool { return isToken(c) }
func (pairAge) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	p, r, err := bestPair(ctx, c, d)
	if err != nil {
		if strings.Contains(err.Error(), "no pairs") {
			return fail("no liquidity pair found on DexScreener, so no pair age", "[]", respURL(r), "secondary", respHash(r), 0)
		}
		return retryLater(err)
	}
	if p.PairCreatedAt == 0 {
		return skipped("pairCreatedAt missing")
	}
	age := time.Since(time.UnixMilli(p.PairCreatedAt)).Hours() / 24
	ex := excerptJSON(map[string]any{"pairCreatedAt": p.PairCreatedAt, "age_days": age})
	claim := fmt.Sprintf("best pair is %.1f days old", age)
	if age >= t.MinPairAgeDays {
		return pass(claim, ex, r.URL, "secondary", r.Hash, age)
	}
	return fail(claim+fmt.Sprintf(", younger than %.0f days", t.MinPairAgeDays), ex, r.URL, "secondary", r.Hash, age)
}

type lpLocked struct{}

func (lpLocked) Name() string             { return "lp_locked_or_burned" }
func (lpLocked) Component() string        { return "liquidity" }
func (lpLocked) Hard() bool               { return true }
func (lpLocked) Applies(c Candidate) bool { return isSolToken(c) }
func (lpLocked) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	rep, r, err := d.RugCheck.Report(ctx, c.Identifier)
	if err != nil {
		return retryLater(err)
	}
	locked := rep.MaxLPLocked()
	if locked < 0 {
		return skipped("rugcheck report has no market LP data")
	}
	ex := excerptJSON(map[string]any{"lpLockedPct_max": locked, "score": rep.Score, "markets": len(rep.Markets)})
	claim := fmt.Sprintf("LP locked or burned share is %.0f%%", locked)
	if locked >= t.MinLPLockedPct {
		return pass(claim, ex, r.URL, "secondary", r.Hash, locked)
	}
	return fail(claim+fmt.Sprintf(", below %.0f%%", t.MinLPLockedPct), ex, r.URL, "secondary", r.Hash, locked)
}

type goplusFlags struct{}

func (goplusFlags) Name() string             { return "goplus_flags" }
func (goplusFlags) Component() string        { return "risk" }
func (goplusFlags) Hard() bool               { return true }
func (goplusFlags) Applies(c Candidate) bool { return isSolToken(c) }
func (goplusFlags) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	if !d.GoPlus.Enabled() {
		return unconfigured("no goplus key")
	}
	g, r, err := d.GoPlus.SolanaToken(ctx, c.Identifier)
	if err != nil {
		return retryLater(err)
	}
	bad := []string{}
	if g.Mintable.Status == "1" {
		bad = append(bad, "mintable")
	}
	if g.Freezable.Status == "1" {
		bad = append(bad, "freezable")
	}
	for _, cr := range g.Creators {
		if cr.MaliciousAddress == 1 {
			bad = append(bad, "malicious creator")
		}
	}
	if len(g.TransferHook) > 0 {
		bad = append(bad, "transfer hook")
	}
	if fee, ok := g.TransferFee["fee_rate"]; ok {
		if f, err := strconv.ParseFloat(fmt.Sprint(fee), 64); err == nil && f*100 > t.MaxTransferFeePct {
			bad = append(bad, "transfer fee")
		}
	}
	ex := excerptJSON(map[string]any{"mintable": g.Mintable.Status, "freezable": g.Freezable.Status, "creators": len(g.Creators), "flags": bad})
	if len(bad) == 0 {
		return pass("GoPlus reports no security flags", ex, r.URL, "secondary", r.Hash, 0)
	}
	return fail("GoPlus flags: "+strings.Join(bad, ", "), ex, r.URL, "secondary", r.Hash, float64(len(bad)))
}

// ---- project

type websiteSocial struct{}

func (websiteSocial) Name() string             { return "website_and_social" }
func (websiteSocial) Component() string        { return "project_quality" }
func (websiteSocial) Hard() bool               { return false }
func (websiteSocial) Applies(c Candidate) bool { return !isStock(c) }
func (websiteSocial) Run(ctx context.Context, c Candidate, d *clients.Clients, _ Thresholds) Result {
	links := map[string]string{}
	for k, v := range c.Links {
		links[k] = v
	}
	src, hash := "candidate://links", ""
	if isToken(c) && (links["website"] == "" || len(links) < 2) {
		if p, r, err := bestPair(ctx, c, d); err == nil && p.Info != nil {
			src, hash = r.URL, r.Hash
			for _, w := range p.Info.Websites {
				if links["website"] == "" {
					links["website"] = w.URL
				}
			}
			for _, s := range p.Info.Socials {
				if _, ok := links[s.Type]; !ok {
					links[s.Type] = s.URL
				}
			}
		}
	}
	if isCoin(c) && links["website"] == "" {
		if coin, r, err := d.CoinGecko.Coin(ctx, c.Identifier); err == nil {
			src, hash = r.URL, r.Hash
			for _, h := range coin.Links.Homepage {
				if h != "" && links["website"] == "" {
					links["website"] = h
				}
			}
			if coin.Links.TwitterScreenName != "" {
				links["twitter"] = "https://x.com/" + coin.Links.TwitterScreenName
			}
			if len(coin.Links.ReposURL.Github) > 0 {
				links["github"] = coin.Links.ReposURL.Github[0]
			}
		}
	}
	if c.URL != "" && links["website"] == "" && !strings.Contains(c.URL, "dexscreener.com") && !strings.Contains(c.URL, "coingecko.com") &&
		!strings.Contains(c.URL, "geckoterminal.com") {
		links["website"] = c.URL
	}
	social := 0
	for k := range links {
		if k != "website" {
			social++
		}
	}
	ex := excerptJSON(links)
	if links["website"] != "" && social >= 1 {
		return pass("has a website and at least one social account", ex, src, "secondary", hash, float64(len(links)))
	}
	return fail("missing a website or any social account", ex, src, "secondary", hash, float64(len(links)))
}

// ---- protocol (DefiLlama)

type tvlFloor struct{}

func (tvlFloor) Name() string             { return "tvl_floor" }
func (tvlFloor) Component() string        { return "traction" }
func (tvlFloor) Hard() bool               { return true }
func (tvlFloor) Applies(c Candidate) bool { return isProtocol(c) }
func (tvlFloor) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	p, r, err := d.DefiLlama.TVLBySlug(ctx, c.Identifier)
	if err != nil {
		return retryLater(err)
	}
	if p == nil {
		return skipped("slug not found on defillama")
	}
	ch := 0.0
	if p.Change7d != nil {
		ch = *p.Change7d
	}
	ex := excerptJSON(map[string]any{"tvl": p.TVL, "change_7d": ch, "category": p.Category})
	claim := fmt.Sprintf("TVL is %.0f USD with a 7-day change of %.1f%%", p.TVL, ch)
	if p.TVL >= t.MinTVLUSD && ch > -t.MaxTVLDrop7dPct {
		return pass(claim, ex, r.URL, "secondary", r.Hash, p.TVL)
	}
	return fail(claim+" (below the floor or falling too fast)", ex, r.URL, "secondary", r.Hash, p.TVL)
}

type feesExist struct{}

func (feesExist) Name() string             { return "fees_exist" }
func (feesExist) Component() string        { return "traction" }
func (feesExist) Hard() bool               { return false }
func (feesExist) Applies(c Candidate) bool { return isProtocol(c) }
func (feesExist) Run(ctx context.Context, c Candidate, d *clients.Clients, _ Thresholds) Result {
	f, r, err := d.DefiLlama.Fees(ctx, c.Identifier)
	if err != nil {
		if r != nil && r.Status == 404 {
			return fail("no fee data on DefiLlama", "404", r.URL, "secondary", r.Hash, 0)
		}
		return retryLater(err)
	}
	v := 0.0
	if f.Total30d != nil {
		v = *f.Total30d
	} else if f.Total7d != nil {
		v = *f.Total7d * 4
	}
	ex := excerptJSON(f)
	claim := fmt.Sprintf("30-day fees are %.0f USD", v)
	if v > 0 {
		return pass(claim, ex, r.URL, "secondary", r.Hash, v)
	}
	return fail("no fees recorded in the last 30 days", ex, r.URL, "secondary", r.Hash, 0)
}

// ---- development (GitHub)

type devActivity struct{}

func (devActivity) Name() string      { return "dev_activity" }
func (devActivity) Component() string { return "development" }
func (devActivity) Hard() bool        { return false }
func (devActivity) Applies(c Candidate) bool {
	_, _, ok := clients.ParseRepo(c.Links["github"])
	return ok
}
func (devActivity) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	owner, repo, _ := clients.ParseRepo(c.Links["github"])
	commits, r, err := d.GitHub.CommitsSince(ctx, owner, repo, time.Now().Add(-90*24*time.Hour))
	if err != nil {
		return retryLater(err)
	}
	authors := map[string]bool{}
	for _, cm := range commits {
		authors[cm.Commit.Author.Email] = true
	}
	releases, _, _ := d.GitHub.Releases(ctx, owner, repo)
	recentRelease := false
	for _, rel := range releases {
		if ts, err := time.Parse(time.RFC3339, rel.PublishedAt); err == nil && time.Since(ts) < 90*24*time.Hour {
			recentRelease = true
		}
	}
	ex := excerptJSON(map[string]any{"repo": owner + "/" + repo, "commits_90d": len(commits), "authors": len(authors), "recent_release": recentRelease})
	claim := fmt.Sprintf("%d commits by %d authors in 90 days, recent release %v", len(commits), len(authors), recentRelease)
	if recentRelease || len(commits) >= t.MinCommits90d {
		return pass(claim, ex, r.URL, "primary", r.Hash, float64(len(commits)))
	}
	return fail(claim, ex, r.URL, "primary", r.Hash, float64(len(commits)))
}

// ---- coins (CoinGecko)

type mcapBand struct{}

func (mcapBand) Name() string             { return "mcap_band" }
func (mcapBand) Component() string        { return "mispricing" }
func (mcapBand) Hard() bool               { return false }
func (mcapBand) Applies(c Candidate) bool { return isCoin(c) }
func (mcapBand) Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result {
	ms, r, err := d.CoinGecko.Markets(ctx, []string{c.Identifier})
	if err != nil {
		return retryLater(err)
	}
	if len(ms) == 0 {
		return skipped("no market data")
	}
	m := ms[0]
	ratio := 0.0
	if m.MarketCap > 0 {
		ratio = m.TotalVolume / m.MarketCap
	}
	ex := excerptJSON(map[string]any{"market_cap": m.MarketCap, "volume_24h": m.TotalVolume, "vol_to_mcap": ratio})
	claim := fmt.Sprintf("market cap %.0f USD, volume to cap %.3f", m.MarketCap, ratio)
	if m.MarketCap >= t.MinMarketCapUSD && m.MarketCap <= t.MaxMarketCapUSD && ratio >= t.MinVolToMcap {
		return pass(claim, ex, r.URL, "secondary", r.Hash, m.MarketCap)
	}
	return fail(claim+" (outside the band where mispricing is findable and tradable)", ex, r.URL, "secondary", r.Hash, m.MarketCap)
}

// respURL and respHash read a response that may be missing.
func respURL(r *clients.Resp) string {
	if r == nil {
		return ""
	}
	return r.URL
}

func respHash(r *clients.Resp) string {
	if r == nil {
		return ""
	}
	return r.Hash
}
