// Command record replaces the replay data with CoinGecko answers recorded
// today (make record). The vault stays made up: a synthetic multisig and
// synthetic balances of real tokens (USDC, USDT, SOL and JUP standing in for
// the team's own token, sized to 52% of the vault). Every CoinGecko call the
// check and the analysts' tools make is made once with the key and its
// answer saved under the platform's replay file name.
//
// Answers are cleaned before they are written: every address-shaped string
// that is not one of the vault's token mints or their pool accounts (top
// holders' and traders' wallets, transaction ids) becomes a numbered
// synthetic placeholder, so no person's wallet is published. The addresses
// kept are added to scripts/address-pins.txt for make check.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/synth"
)

// The real tokens of the recorded vault (public mints).
var tokens = []struct {
	Mint   string
	Amount float64 // 0: sized to TargetShare of the vault
	Stable bool
}{
	{"EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v", 612_400, true}, // USDC
	{"Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB", 330_500, true}, // USDT
	{synth.WSOL, 1_500, false},                                      // SOL
	{"JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN", 0, false},       // JUP, the stand-in team token
}

// TargetShare is the stand-in team token's share of the vault.
const TargetShare = 0.52

var addrRe = regexp.MustCompile(`[1-9A-HJ-NP-Za-km-z]{32,88}`)

type recorder struct {
	dir  string
	keep map[string]bool
	n    int
	seen map[string]string
	err  error
}

func (r *recorder) placeholder(a string) string {
	if p, ok := r.seen[a]; ok {
		return p
	}
	r.n++
	p := synth.Addr(fmt.Sprintf("recorded:redacted:%d", r.n))
	r.seen[a] = p
	return p
}

// clean replaces every address-shaped string that is not kept.
func (r *recorder) clean(body []byte) []byte {
	return addrRe.ReplaceAllFunc(body, func(b []byte) []byte {
		s := string(b)
		if r.keep[s] {
			return b
		}
		return []byte(r.placeholder(s))
	})
}

func (r *recorder) SaveAnswer(_ context.Context, a cg.Answer) error {
	req, err := http.NewRequest(http.MethodGet, a.URL, nil)
	if err != nil {
		return err
	}
	name := clients.ReplayName(req)
	var v any
	body := r.clean(a.Body)
	if json.Unmarshal(body, &v) == nil {
		body, _ = json.MarshalIndent(v, "", "  ")
	}
	return os.WriteFile(filepath.Join(r.dir, name), append(body, '\n'), 0o644)
}

func main() {
	out := flag.String("out", "../fixtures/recorded", "folder to write")
	flag.Parse()
	if !keys.Has(keys.CoinGecko) {
		fmt.Fprintln(os.Stderr, "record: there is no CoinGecko key (MANDATE_COINGECKO_API_KEY_FILE)")
		os.Exit(2)
	}
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	ctx := context.Background()
	tmp := out + ".new"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	var mints []string
	keep := map[string]bool{}
	for _, t := range tokens {
		mints = append(mints, t.Mint)
		keep[t.Mint] = true
	}
	sort.Strings(mints)
	rec := &recorder{dir: tmp, keep: keep, seen: map[string]string{}}
	// Discovery pass without a sink: names, prices and the pool accounts to keep.
	probe := cg.New(func() string { return keys.Value(keys.CoinGecko) }, "", nil)
	meta, err := probe.TokensMulti(ctx, mints)
	if err != nil {
		return err
	}
	labels := map[string]string{}
	for _, m := range mints {
		labels[m] = strings.ToUpper(meta[m].Symbol)
	}
	poolsOf := map[string][]cg.Pool{}
	for _, m := range mints {
		ps, err := probe.TokenPools(ctx, m, labels[m])
		if err != nil {
			fmt.Fprintf(os.Stderr, "record: pools of %s: %v\n", labels[m], err)
			continue
		}
		if len(ps) > 3 {
			ps = ps[:3]
		}
		poolsOf[m] = ps
		for _, p := range ps {
			keep[p.Address] = true
		}
	}

	c := cg.New(func() string { return keys.Value(keys.CoinGecko) }, "", rec)
	asof := time.Now().UTC().Truncate(time.Second)
	if _, err := c.TokensMulti(ctx, mints); err != nil {
		return err
	}
	a, err := c.OnchainTokenPrice(ctx, mints, labels)
	if err != nil {
		return err
	}
	b, err := c.SimpleTokenPrice(ctx, mints, labels)
	if err != nil {
		return err
	}
	var ids []string
	idLabels, idSubjects := map[string]string{}, map[string]string{}
	for _, m := range mints {
		if id := meta[m].CoinID; id != "" {
			ids = append(ids, id)
			idLabels[id], idSubjects[id] = labels[m], m
		}
	}
	sort.Strings(ids)
	if _, err := c.SimplePrice(ctx, ids, idSubjects, idLabels); err != nil {
		return err
	}

	sc := synth.Default()
	sc.Asof = asof
	sc.Tokens = nil
	var others float64
	price := func(m string) (float64, float64) {
		pa, pb := 0.0, 0.0
		if d, ok := a[m]; ok && d.Value != nil {
			pa = *d.Value
		}
		if d, ok := b[m]; ok && d.Value != nil {
			pb = *d.Value
		}
		if pb == 0 {
			pb = pa
		}
		return pa, pb
	}
	for _, t := range tokens {
		if t.Amount > 0 {
			_, pb := price(t.Mint)
			others += t.Amount * pb
		}
	}
	for _, t := range tokens {
		m := meta[t.Mint]
		pa, pb := price(t.Mint)
		amt := t.Amount
		if amt == 0 {
			if pb <= 0 {
				return fmt.Errorf("no price for %s", labels[t.Mint])
			}
			amt = math.Round(TargetShare / (1 - TargetShare) * others / pb)
		}
		info, err := c.TokenInfo(ctx, t.Mint, labels[t.Mint])
		if err != nil {
			fmt.Fprintf(os.Stderr, "record: info of %s: %v\n", labels[t.Mint], err)
		}
		tok := synth.Token{Mint: t.Mint, Symbol: labels[t.Mint], Name: m.Name, CoinID: m.CoinID, Decimals: m.Decimals,
			Amount: amt, PriceA: pa, PriceB: pb, Stable: t.Stable, MintAuth: info.MintAuthority, FreezeAuth: info.FreezeAuthority}
		if _, err := c.TopHolders(ctx, t.Mint, labels[t.Mint]); err != nil {
			fmt.Fprintf(os.Stderr, "record: holders of %s: %v\n", labels[t.Mint], err)
		}
		if _, err := c.TokenPools(ctx, t.Mint, labels[t.Mint]); err != nil {
			fmt.Fprintf(os.Stderr, "record: pools of %s: %v\n", labels[t.Mint], err)
		}
		for _, p := range poolsOf[t.Mint] {
			if _, err := c.Pool(ctx, p.Address); err != nil {
				fmt.Fprintf(os.Stderr, "record: pool %s: %v\n", p.Name, err)
			}
			if _, err := c.PoolTrades(ctx, p.Address, labels[t.Mint]); err != nil {
				fmt.Fprintf(os.Stderr, "record: trades %s: %v\n", p.Name, err)
			}
		}
		if !t.Stable {
			if _, err := c.TokenOHLCV(ctx, t.Mint, labels[t.Mint], 30); err != nil {
				fmt.Fprintf(os.Stderr, "record: ohlcv of %s: %v\n", labels[t.Mint], err)
			}
		}
		if m.CoinID != "" {
			for _, days := range []int{30, 365} {
				if _, err := c.MarketChart(ctx, m.CoinID, t.Mint, labels[t.Mint], days); err != nil {
					fmt.Fprintf(os.Stderr, "record: %d-day chart of %s: %v\n", days, labels[t.Mint], err)
				}
			}
			if _, err := c.Insights(ctx, m.CoinID, labels[t.Mint]); err != nil {
				fmt.Fprintf(os.Stderr, "record: insights of %s: %v\n", labels[t.Mint], err)
			}
		}
		sc.Tokens = append(sc.Tokens, tok)
	}
	if _, _, err := c.GainersLosers(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "record: gainers and losers: %v\n", err)
	}
	if _, err := c.Categories(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "record: categories: %v\n", err)
	}
	if usage, _, err := c.Key(ctx); err == nil {
		b, _ := json.MarshalIndent(usage, "", "  ")
		if err := os.WriteFile(filepath.Join(tmp, "key.json"), append(b, '\n'), 0o644); err != nil {
			return err
		}
	}

	day := asof.Format("2 January 2006")
	write := func(name string, v any) error {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(tmp, name), append(b, '\n'), 0o644)
	}
	if err := write("chain.json", sc.Chain()); err != nil {
		return err
	}
	stables := []string{tokens[0].Mint, tokens[1].Mint}
	if err := write("scenario.json", map[string]any{"label": "Recorded on " + day, "asof": asof, "team": sc.TeamName,
		"monthly_burn_usd": sc.MonthlyUSD, "stable_mints": stables,
		"note": "CoinGecko answers recorded on " + day + ". The vault is made up: its multisig, members and balances are synthetic; JUP stands in for the team's own token. Nothing here is live; nothing is signed or sent."}); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "recorded_on.txt"), []byte(day+"\n"), 0o644); err != nil {
		return err
	}
	if err := pin(keep, sc, day); err != nil {
		return err
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	if err := os.Rename(tmp, out); err != nil {
		return err
	}
	fmt.Printf("recorded %s on %s; %d addresses replaced by placeholders\n", out, day, rec.n)
	return nil
}

// pin adds the addresses the recording keeps on purpose to the scan's pins.
func pin(keep map[string]bool, sc synth.Scenario, day string) error {
	p := "../scripts/address-pins.txt"
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add []string
	for a := range keep {
		if !have[a] {
			add = append(add, a)
		}
	}
	for i := 1; i <= 500; i++ { // the numbered placeholders
		a := synth.Addr(fmt.Sprintf("recorded:redacted:%d", i))
		if !have[a] {
			add = append(add, a)
		}
	}
	if len(add) == 0 {
		return nil
	}
	sort.Strings(add)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "# Added by make record on %s: the recorded vault's token mints, their pool accounts and numbered placeholders.\n%s\n", day, strings.Join(add, "\n"))
	return err
}
