// Package callrecord is Mandate's Record (PLAN-v3 M1): every note Mandate
// itself has written, from its first on 5 Dec 2026, and the 7-day result of
// each call once the note is a week old. Nothing from any other system is
// read or shown.
//
// The grading pass: once a note is 7 days old, it reads one history of
// hourly prices for the token and one for its benchmark, each covering the
// note's writing to 7 days later, and takes from each the price nearest the
// writing and the price nearest 7 days later (within 45 minutes). Both ends
// come from the same history, never mixed: CoinGecko's hourly market
// prices (/coins/{id}/market_chart/range) for a token with a CoinGecko id,
// else the on-chain hourly candles of the token and of SOL
// (/onchain/networks/solana/tokens/{mint}/ohlcv/hour). The note's own rule
// is applied to those two pairs (internal/notes Grade) and the result is
// stored with all four prices, their times and the stored answers and JSON
// paths they came from (migrations 0023 and 0024). A stored result never
// changes; a second pass skips the note. The price the note stated when it
// was written stays in the note and is shown as it was.
//
// Cost: one CoinGecko call per note for its token; the benchmark's history
// for a span is shared by every note written in the same hour (a batch of
// 20 notes written within the hour costs about 22 calls). Calls go through
// the notes' own CoinGecko allowance.
//
// New for Mandate (no harness source, no harness data).
package callrecord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/notes"
)

// Timing of the pass.
const (
	Horizon = notes.HorizonDays * 24 * time.Hour
	// Tolerance is how far from the writing, or from 7 days later, a price
	// may be.
	Tolerance = 45 * time.Minute
	// Settle is how long after a history's last hour it is asked for, so
	// CoinGecko has the hour's price.
	Settle = 10 * time.Minute
	// RetryEvery is the wait before a note that could not be graded is
	// tried again.
	RetryEvery = 3 * time.Hour
)

// Sources of the four prices of one grade.
const (
	SourceMarket  = "coingecko_market" // CoinGecko's hourly market prices, by coin id
	SourceOnchain = "onchain_ohlcv"    // on-chain hourly candles, by Solana mint
)

// SourceWords says, for the page, which history both ends came from.
func SourceWords(source string) string {
	if source == SourceOnchain {
		return "Both prices are the closing prices of on-chain hourly trading on CoinGecko, the hour nearest the note's writing and the hour nearest 7 days later."
	}
	return "Both prices are CoinGecko's hourly market prices, the hour nearest the note's writing and the hour nearest 7 days later."
}

// Getter is the CoinGecko call the pass makes (*cg.Client).
type Getter interface {
	Get(ctx context.Context, endpoint, path string, query url.Values) (cg.Answer, error)
}

// Grader grades due notes.
type Grader struct {
	Pool *pgxpool.Pool
	CG   Getter
	// Live says whether CoinGecko answers live (a key). Grades are made
	// from live answers only; nil is live.
	Live func() bool
	Now  func() time.Time
	// Max is the most notes graded in one pass (0: 60).
	Max int
}

func (g *Grader) now() time.Time {
	if g.Now != nil {
		return g.Now().UTC()
	}
	return time.Now().UTC()
}

// Result is one pass.
type Result struct {
	Graded  int
	Right   int
	Waiting int // due, not graded this pass
	Calls   int // CoinGecko calls made (stored answers reused are not counted)
	Why     []string
	Off     string // why nothing was tried
}

func (r Result) String() string {
	if r.Off != "" {
		return r.Off
	}
	s := fmt.Sprintf("%d graded (%d right), %d waiting, %d CoinGecko calls", r.Graded, r.Right, r.Waiting, r.Calls)
	if len(r.Why) > 0 {
		s += "; " + strings.Join(r.Why, "; ")
	}
	return s
}

// due is a note ready for its 7-day result.
type due struct {
	ID        int64
	Mint      string
	Symbol    string
	CoinID    string
	WrittenAt time.Time
	Call      notes.CanonicalCall
}

// Span is the hour-aligned history read for a note: from the hour before
// its writing hour to two hours after the hour 7 days later. Notes written
// in the same hour share it.
func Span(written time.Time) (from, to time.Time) {
	from = written.UTC().Truncate(time.Hour).Add(-time.Hour)
	return from, from.Add(Horizon + 3*time.Hour)
}

// call is one history to ask for.
type call struct {
	Endpoint, Path string
	Query          url.Values
	Source         string
}

func (c call) url() string {
	return clients.SafeURL(clients.CoinGeckoProRoot + c.Path + "?" + c.Query.Encode())
}

// marketCall is CoinGecko's hourly market prices of a coin id over a span.
func marketCall(coinID string, from, to time.Time) call {
	return call{Endpoint: cg.EPCoinRange, Path: "/api/v3/coins/" + url.PathEscape(coinID) + "/market_chart/range", Source: SourceMarket,
		Query: url.Values{"vs_currency": {"usd"}, "from": {strconv.FormatInt(from.Unix(), 10)}, "to": {strconv.FormatInt(to.Unix(), 10)}, "interval": {"hourly"}}}
}

// onchainCall is a token's on-chain hourly candles over a span, by mint.
func onchainCall(mint string, from, to time.Time) call {
	n := int(to.Sub(from)/time.Hour) + 1
	return call{Endpoint: cg.EPTokenOHLCV, Path: "/api/v3/onchain/networks/solana/tokens/" + url.PathEscape(mint) + "/ohlcv/hour", Source: SourceOnchain,
		Query: url.Values{"aggregate": {"1"}, "before_timestamp": {strconv.FormatInt(to.Unix(), 10)}, "limit": {strconv.Itoa(n)}, "currency": {"usd"}}}
}

// calls are the token's and the benchmark's histories for a note, from one
// source: market prices by coin id when the token has one (SOL's own note
// against BTC included), else on-chain candles for the token and SOL.
func calls(d due, bench string, from, to time.Time) (tok, ben call) {
	coinID := d.CoinID
	if d.Mint == notes.WSOL {
		coinID = "solana"
	}
	if coinID != "" {
		benchID := "solana"
		if bench == notes.SOLBenchmark {
			benchID = "bitcoin"
		}
		return marketCall(coinID, from, to), marketCall(benchID, from, to)
	}
	return onchainCall(d.Mint, from, to), onchainCall(notes.WSOL, from, to)
}

// Price is one price picked from a stored answer.
type Price struct {
	USD      float64
	At       time.Time
	Hash     string
	JSONPath string
}

type point struct {
	at   time.Time
	usd  float64
	path string
}

// points are an answer's hourly prices. A market_chart answer gives
// [ms, price] pairs; an on-chain candle [s, open, high, low, close,
// volume] is taken at its close, an hour after it opens.
func points(a cg.Answer, source string) []point {
	var out []point
	if source == SourceOnchain {
		var body struct {
			Data struct {
				Attributes struct {
					List [][]float64 `json:"ohlcv_list"`
				} `json:"attributes"`
			} `json:"data"`
		}
		if json.Unmarshal(a.Body, &body) != nil {
			return nil
		}
		for i, r := range body.Data.Attributes.List {
			if len(r) >= 5 && r[4] > 0 {
				out = append(out, point{time.Unix(int64(r[0]), 0).UTC().Add(time.Hour), r[4], fmt.Sprintf("data.attributes.ohlcv_list[%d][4]", i)})
			}
		}
		return out
	}
	var body struct {
		Prices [][2]float64 `json:"prices"`
	}
	if json.Unmarshal(a.Body, &body) != nil {
		return nil
	}
	for i, p := range body.Prices {
		if p[1] > 0 {
			out = append(out, point{time.UnixMilli(int64(p[0])).UTC(), p[1], fmt.Sprintf("prices[%d][1]", i)})
		}
	}
	return out
}

// Nearest picks the price nearest t in an answer from source, within
// Tolerance (the earlier one on a tie).
func Nearest(a cg.Answer, source string, t time.Time) (Price, bool) {
	best, bestD := -1, time.Duration(math.MaxInt64)
	ps := points(a, source)
	for i, p := range ps {
		d := p.at.Sub(t)
		if d < 0 {
			d = -d
		}
		if d < bestD || (d == bestD && p.at.Before(ps[best].at)) {
			best, bestD = i, d
		}
	}
	if best < 0 || bestD > Tolerance {
		return Price{}, false
	}
	return Price{USD: ps[best].usd, At: ps[best].at, Hash: a.Hash, JSONPath: ps[best].path}, true
}

// Pass grades every note that is due, at most Max.
func (g *Grader) Pass(ctx context.Context) (Result, error) {
	var res Result
	if g.Live != nil && !g.Live() {
		res.Off = "no CoinGecko key; calls are graded from live prices only"
		return res, nil
	}
	now := g.now()
	max := g.Max
	if max <= 0 {
		max = 60
	}
	ds, err := g.due(ctx, now, max)
	if err != nil {
		return res, err
	}
	cache := map[string]cg.Answer{}
	for _, d := range ds {
		from, to := Span(d.WrittenAt)
		if now.Before(to.Add(Settle)) {
			continue // the history's last hour is not in yet
		}
		ok, why, err := g.one(ctx, d, from, to, cache, &res)
		if err != nil {
			return res, err
		}
		if ok {
			continue
		}
		res.Waiting++
		if len(res.Why) < 5 {
			res.Why = append(res.Why, orSym(d)+": "+why)
		}
		if err := g.tried(ctx, d.ID, now, why); err != nil {
			return res, err
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return res, nil
		}
	}
	return res, nil
}

func orSym(d due) string {
	if d.Symbol != "" {
		return d.Symbol
	}
	return notes.ShortAddress(d.Mint)
}

// one grades one note; false with why when it cannot be graded yet.
func (g *Grader) one(ctx context.Context, d due, from, to time.Time, cache map[string]cg.Answer, res *Result) (bool, string, error) {
	c := d.Call
	if c.Said == "" {
		return false, "the note has no call", nil
	}
	bench := c.Benchmark
	if bench == "" {
		bench = notes.Benchmark
	}
	start, end := d.WrittenAt, d.WrittenAt.Add(Horizon)
	tc, bc := calls(d, bench, from, to)
	tp, why, err := g.prices(ctx, tc, start, end, "the token", cache, res)
	if err != nil || why != "" {
		return false, why, err
	}
	bp, why, err := g.prices(ctx, bc, start, end, bench, cache, res)
	if err != nil || why != "" {
		return false, why, err
	}
	// the rule, on the two pairs from the one history
	hc := c
	hc.TokenPriceUSD, hc.BenchPriceUSD = &tp[0].USD, &bp[0].USD
	came, gap, right, ok := notes.Grade(hc, tp[1].USD, bp[1].USD)
	if !ok {
		return false, "the prices could not be compared", nil
	}
	tag, err := g.Pool.Exec(ctx, `insert into mandate.analyst_grade (note_id, horizon_days, target_at, benchmark, said, came, is_right, gap_points,
			token_start_usd, bench_start_usd, token_usd, token_at, token_response_hash, token_json_path,
			bench_usd, bench_at, bench_response_hash, bench_json_path, graded_at, source,
			token_then_usd, token_then_at, token_then_json_path, bench_then_usd, bench_then_at, bench_then_json_path)
		values ($1, 7, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)
		on conflict (note_id) do nothing`,
		d.ID, end, bench, c.Said, came, right, gap, val(c.TokenPriceUSD), val(c.BenchPriceUSD),
		tp[1].USD, tp[1].At, tp[1].Hash, tp[1].JSONPath, bp[1].USD, bp[1].At, bp[1].Hash, bp[1].JSONPath, g.now(), tc.Source,
		tp[0].USD, tp[0].At, tp[0].JSONPath, bp[0].USD, bp[0].At, bp[0].JSONPath)
	if err != nil {
		return false, "", err
	}
	if _, err := g.Pool.Exec(ctx, `delete from mandate.analyst_grade_try where note_id = $1`, d.ID); err != nil {
		return false, "", err
	}
	if tag.RowsAffected() == 1 {
		res.Graded++
		if right {
			res.Right++
		}
	}
	return true, "", nil
}

// val is the note's stated price, or 0 when it gave none (shown as not
// stated; the grade does not use it).
func val(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// prices are the prices nearest start and end in the history for c: a
// stored answer when there is one (a span that has closed never changes),
// asked again when the stored one lacks either price and is older than
// RetryEvery. why says why there are none; err is a database error.
func (g *Grader) prices(ctx context.Context, c call, start, end time.Time, what string, cache map[string]cg.Answer, res *Result) ([2]Price, string, error) {
	var out [2]Price
	pick := func(a cg.Answer) bool {
		var ok1, ok2 bool
		out[0], ok1 = Nearest(a, c.Source, start)
		out[1], ok2 = Nearest(a, c.Source, end)
		return ok1 && ok2
	}
	none := "CoinGecko has no price for " + what + " within 45 minutes of the writing or of 7 days later"
	u := c.url()
	a, ok := cache[u]
	if !ok {
		a = cg.Answer{URL: u}
		err := g.Pool.QueryRow(ctx, `select hash, endpoint, status, fetched_at, body from mandate.response
			where source = 'coingecko' and url = $1 and status = 200 and body is not null order by fetched_at desc limit 1`, u).
			Scan(&a.Hash, &a.Endpoint, &a.Status, &a.FetchedAt, &a.Body)
		switch {
		case err == nil:
			ok = true
		case !errors.Is(err, pgx.ErrNoRows):
			return out, "", err
		}
	}
	if ok {
		if pick(a) {
			cache[u] = a
			return out, "", nil
		}
		if a.FetchedAt.After(g.now().Add(-RetryEvery)) {
			return out, none, nil
		}
	}
	res.Calls++
	a, err := g.CG.Get(ctx, c.Endpoint, c.Path, c.Query)
	if err != nil {
		return out, clients.RedactText(err.Error()), nil
	}
	if a.Status != 200 {
		return out, fmt.Sprintf("CoinGecko answered %d", a.Status), nil
	}
	cache[u] = a
	if !pick(a) {
		return out, none, nil
	}
	return out, "", nil
}

// due lists ready notes 7 days old with no result, not tried in the last
// RetryEvery, oldest first.
func (g *Grader) due(ctx context.Context, now time.Time, max int) ([]due, error) {
	rows, err := g.Pool.Query(ctx, `select n.id, n.mint, n.symbol, n.coin_id, n.written_at, n.call
		from mandate.analyst_note n
		left join mandate.analyst_grade gr on gr.note_id = n.id
		left join mandate.analyst_grade_try t on t.note_id = n.id
		where n.status = 'ready' and not n.snapshot and n.written_at is not null and n.call is not null and gr.note_id is null
			and n.written_at + interval '7 days' <= $1 and (t.note_id is null or t.last_at <= $2)
		order by n.written_at, n.id limit $3`, now, now.Add(-RetryEvery), max)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []due
	for rows.Next() {
		var d due
		var raw []byte
		if err := rows.Scan(&d.ID, &d.Mint, &d.Symbol, &d.CoinID, &d.WrittenAt, &raw); err != nil {
			return nil, err
		}
		if json.Unmarshal(raw, &d.Call) != nil {
			continue
		}
		d.WrittenAt = d.WrittenAt.UTC()
		out = append(out, d)
	}
	return out, rows.Err()
}

func (g *Grader) tried(ctx context.Context, id int64, now time.Time, why string) error {
	_, err := g.Pool.Exec(ctx, `insert into mandate.analyst_grade_try (note_id, tries, last_at, why) values ($1, 1, $2, $3)
		on conflict (note_id) do update set tries = mandate.analyst_grade_try.tries + 1, last_at = excluded.last_at, why = excluded.why`, id, now, why)
	return err
}
