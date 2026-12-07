package pattern

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/teamread"
)

var t0 = time.Date(2026, 9, 1, 10, 30, 0, 0, time.UTC)

// hours makes hourly candles from t0's next hour, one per (high, low, close).
func hours(from time.Time, hlc ...[3]float64) Path {
	var p Path
	at := from.Truncate(time.Hour).Add(time.Hour)
	for _, x := range hlc {
		p = append(p, Candle{At: at, Span: time.Hour, High: x[0], Low: x[1], Close: x[2]})
		at = at.Add(time.Hour)
	}
	return p
}

func flat(n int, v float64) [][3]float64 {
	out := make([][3]float64, n)
	for i := range out {
		out[i] = [3]float64{v, v, v}
	}
	return out
}

func TestReplayOne(t *testing.T) {
	g50, _ := ExitByKey("gain50")
	s20, _ := ExitByKey("stop20")
	h6, _ := ExitByKey("time6")
	half, _ := ExitByKey("half50_20")

	up := hours(t0, append(flat(3, 1.1), [3]float64{1.6, 1.0, 1.5}, [3]float64{1.5, 0.7, 0.75})...)
	if o, _ := replayOne(g50, t0, 1, up); o.Ratio != 1.5 || o.Held {
		t.Fatalf("gain: %+v", o)
	}
	if o, _ := replayOne(s20, t0, 1, up); o.Ratio != 0.8 {
		t.Fatalf("stop: %+v", o)
	}
	// half at +50%, then the rest stopped at -20%
	if o, _ := replayOne(half, t0, 1, up); math.Abs(o.Ratio-(0.75+0.4)) > 1e-9 {
		t.Fatalf("half: %+v", o)
	}
	// a candle reaching both: the stop is counted
	both := hours(t0, [3]float64{1.6, 0.7, 1})
	if o, _ := replayOne(half, t0, 1, both); o.Ratio != 0.8 {
		t.Fatalf("both: %+v", o)
	}
	// neither: still held at the last price
	if o, _ := replayOne(g50, t0, 1, hours(t0, flat(5, 1.2)...)); !o.Held || o.Ratio != 1.2 {
		t.Fatalf("held: %+v", o)
	}
	// six hours: the close of the candle that ends at or after buy+6h
	p := hours(t0, [3]float64{1, 1, 1}, [3]float64{1, 1, 1}, [3]float64{1, 1, 1}, [3]float64{1, 1, 1}, [3]float64{1, 1, 1}, [3]float64{1, 1, 1.3}, [3]float64{1, 1, 2})
	if o, ok := replayOne(h6, t0, 1, p); !ok || o.Ratio != 1.3 {
		t.Fatalf("time: %+v %v", o, ok)
	}
}

func TestReplayFindsBest(t *testing.T) {
	var in Input
	in.Paths = map[string]Path{}
	in.Now = t0.Add(60 * 24 * time.Hour)
	in.SOLUSD = func(time.Time) float64 { return 100 }
	in.PriceNow = func(string) float64 { return 0.5 }
	// 24 buys of 1 SOL: each rises to +60% within hours, then falls to half;
	// the wallet held every one, so selling at +50% beats it every time
	for i := range 24 {
		at := t0.Add(time.Duration(i) * 24 * time.Hour)
		sig := fmt.Sprintf("s%d", i)
		in.Buys = append(in.Buys, Buy{Mint: "M", Signature: sig, At: at, SOL: 1, Tokens: 100, PriceUSD: 1})
		in.Paths[sig] = hours(at, append(append(flat(2, 1.1), [3]float64{1.6, 1.05, 1.5}), flat(30, 0.5)...)...)
	}
	f := Replay(in)
	if f.Trades != 24 || f.Best == nil {
		t.Fatalf("found %+v", f)
	}
	// +100% is never reached; +50% and +25% are; selling at +50% makes the most
	if f.Best.Exit.Key != "gain50" {
		t.Fatalf("best %s, all %+v", f.Best.Exit.Key, f.All)
	}
	// actual: 100 tokens at $0.5 = $50 = 0.5 SOL a buy; +50%: 1.5 SOL; 1 SOL more a buy
	if math.Abs(f.Best.More-24) > 1e-6 || f.Sure != SureLikely {
		t.Fatalf("more %v sure %s", f.Best.More, f.Sure)
	}
	if s := f.Sentence(); s != "Selling at +50% would have made you 24.0 SOL more over 24 trades (likely)." {
		t.Fatal(s)
	}
}

func TestTooFew(t *testing.T) {
	in := Input{Paths: map[string]Path{}, Now: t0.Add(48 * time.Hour), SOLUSD: func(time.Time) float64 { return 100 }}
	for i := range 5 {
		sig := fmt.Sprint(i)
		in.Buys = append(in.Buys, Buy{Mint: "M", Signature: sig, At: t0, SOL: 1, Tokens: 1, PriceUSD: 100})
		in.Paths[sig] = hours(t0, flat(30, 200)...)
	}
	if f := Replay(in); f.Best != nil || f.Trades != 5 {
		t.Fatalf("%+v", f)
	}
}

func TestActualMatchesSellsFirstIn(t *testing.T) {
	in := Input{Now: t0.Add(72 * time.Hour), SOLUSD: func(time.Time) float64 { return 100 }, PriceNow: func(string) float64 { return 0 },
		Buys: []Buy{{Mint: "M", Signature: "a", At: t0, Tokens: 10}, {Mint: "M", Signature: "b", At: t0.Add(time.Hour), Tokens: 10}},
		Sells: []Sell{{Mint: "M", At: t0.Add(2 * time.Hour), Tokens: 15, SOL: 3}}}
	got := actual(in)
	if math.Abs(got["a"]-2) > 1e-9 || math.Abs(got["b"]-1) > 1e-9 {
		t.Fatalf("%v", got)
	}
}

func TestCheckHalf(t *testing.T) {
	half, _ := ExitByKey("half50_20")
	lots := []Lot{{Tokens: 100, Bought: 100, PriceUSD: 1, At: t0}}
	h, ok := Check(half, "JUP", lots, 1.6, t0.Add(time.Hour), false)
	if !ok || h.Share != 0.5 || h.Heading != "Sell 50% of JUP now: your +50% pattern" {
		t.Fatalf("%+v", h)
	}
	if ok, _ := h.Still(1.4); ok {
		t.Fatal("a price back under +50% still sells")
	}
	// half already sold: the rise sells nothing more; the stop sells the rest
	lots[0].Tokens = 50
	if _, ok := Check(half, "JUP", lots, 1.6, t0, false); ok {
		t.Fatal("sold half twice")
	}
	h, ok = Check(half, "JUP", lots, 0.75, t0, false)
	if !ok || h.Share != 1 || !strings.Contains(h.Heading, "the rest of your JUP") {
		t.Fatalf("%+v", h)
	}
	// a broken condition sells half
	lots[0].Tokens = 100
	if h, ok := Check(half, "JUP", lots, 1.1, t0, true); !ok || h.Share != 0.5 || h.Reason != ReasonCondition {
		t.Fatalf("%+v", h)
	}
	if _, ok := Check(half, "JUP", lots, 1.1, t0, false); ok {
		t.Fatal("nothing met, yet a sale")
	}
}

func TestOpenLots(t *testing.T) {
	buys := []Buy{{Mint: "M", At: t0, Tokens: 10, PriceUSD: 1}, {Mint: "M", At: t0.Add(time.Hour), Tokens: 10, PriceUSD: 2}}
	lots := OpenLots(buys, []Sell{{Mint: "M", At: t0.Add(2 * time.Hour), Tokens: 12}}, "M")
	if len(lots) != 1 || lots[0].Tokens != 8 || lots[0].PriceUSD != 2 {
		t.Fatalf("%+v", lots)
	}
}

func TestSwapOf(t *testing.T) {
	buy, ok := swapOf(teamread.VaultTx{Signature: "x", At: t0, Moves: []teamread.Move{{Mint: WSOL, Amount: -1.002}, {Mint: "M", Amount: 500}}})
	if !ok || !buy.buy || buy.mint != "M" || buy.sol != 1.002 || buy.tokens != 500 {
		t.Fatalf("%+v", buy)
	}
	sell, ok := swapOf(teamread.VaultTx{Moves: []teamread.Move{{Mint: "M", Amount: -500}, {Mint: USDC, Amount: 140}, {Mint: WSOL, Amount: -0.00001}}})
	if !ok || sell.buy || sell.usd != 140 || sell.sol != 0 {
		t.Fatalf("%+v", sell)
	}
	// a coin that came in with nothing paid is a transfer
	if _, ok := swapOf(teamread.VaultTx{Moves: []teamread.Move{{Mint: "M", Amount: 500}}}); ok {
		t.Fatal("transfer read as a buy")
	}
}
