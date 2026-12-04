//go:build devlive

// Command devmeasures reads every per-token measure (internal/tokenmeasures)
// for the Solana mints given, with live CoinGecko calls, and prints each
// reading or why it could not be read. Dev only: built with -tags devlive,
// never by go test or the image. The key is read at run time from
// MANDATE_COINGECKO_API_KEY_FILE (or the keys folder) and never printed.
//
//	MANDATE_COINGECKO_API_KEY_FILE=/path/to/coingecko_api_key \
//	  go run -tags devlive ./cmd/devmeasures BONK=<mint> JUP=<mint>
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
)

type counter struct{ n int }

func (c *counter) SaveAnswer(context.Context, cg.Answer) error { c.n++; return nil }

func main() {
	if !keys.Has(keys.CoinGecko) {
		fmt.Fprintln(os.Stderr, "no CoinGecko key: set MANDATE_COINGECKO_API_KEY_FILE")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	calls := &counter{}
	r := &tokenmeasures.Reader{CG: cg.New(func() string { return keys.Value(keys.CoinGecko) }, "", calls)}
	sol, err := r.MarketChart(ctx, tokenmeasures.SOLCoin, 31)
	if err != nil {
		fmt.Fprintln(os.Stderr, "SOL prices:", err)
	}
	btc, err := r.MarketChart(ctx, tokenmeasures.BTCCoin, 31)
	if err != nil {
		fmt.Fprintln(os.Stderr, "BTC prices:", err)
	}
	for _, arg := range os.Args[1:] {
		name, mint, _ := strings.Cut(arg, "=")
		fmt.Printf("\n%s\n", name)
		for _, rd := range r.All(ctx, "solana", mint, &sol, &btc) {
			m, _ := tokenmeasures.Find(rd.Measure)
			switch {
			case !rd.OK():
				fmt.Printf("  %-24s could not be read: %s\n", rd.Measure, rd.Reason)
			case rd.Text != "":
				fmt.Printf("  %-24s %s\n", rd.Measure, rd.Text)
			default:
				v := *rd.Value
				var s string
				switch m.Unit {
				case tokenmeasures.UnitShare:
					s = fmt.Sprintf("%.2f%%", v*100)
				case tokenmeasures.UnitPercent:
					s = fmt.Sprintf("%+.2f%%", v)
				case tokenmeasures.UnitRatio:
					s = fmt.Sprintf("%.2f", v)
				case tokenmeasures.UnitUSD:
					s = reading.Display(v, "usd")
				default:
					s = fmt.Sprintf("%.0f", v)
				}
				fmt.Printf("  %-24s %-14s %s\n", rd.Measure, s, rd.Worked)
			}
		}
	}
	fmt.Printf("\nCoinGecko calls: %d\n", calls.n)
}
