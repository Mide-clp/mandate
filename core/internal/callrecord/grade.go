// Package callrecord is Mandate's Record (PLAN-v3 M1): every note Mandate
// itself has written, from its first on 5 Dec 2026, and the 7-day result of
// each call once the note is a week old. Nothing from any other system is
// read or shown.
//
// The grading pass: once a note is 7 days old, it reads the token's and its
// benchmark's CoinGecko prices at 7 days after written_at (hourly prices
// around that time, /coins/{id}/market_chart/range; the price nearest the
// time, within 45 minutes), applies the note's own rule (internal/notes
// Grade) and stores the result with both prices, their times and the
// stored answers they came from (migration 0023, mandate.analyst_grade).
// A stored result never changes; a second pass skips the note.
//
// Cost: one CoinGecko call per note for its token; the benchmark's answer
// for a time window is shared by every note due in the same hour (a batch
// of 20 notes written within the hour costs about 22 calls). Calls go
// through the notes' own CoinGecko allowance.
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
	// Tolerance is how far from the 7-day time a price may be.
	Tolerance = 45 * time.Minute
	// Settle is how long after a price window closes it is asked for, so
	// CoinGecko has the hour's price.
	Settle = 10 * time.Minute
	// RetryEvery is the wait before a note that could not be graded is
	// tried again.
	RetryEvery = 3 * time.Hour
)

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

// Window is the hour-aligned span of hourly prices read for a time: from
// the hour before the time's hour to two hours after it.
func Window(t time.Time) (from, to time.Time) {
	h := t.UTC().Truncate(time.Hour)
	return h.Add(-time.Hour), h.Add(2 * time.Hour)
}

// coinPath is the market_chart/range call for a coin: SOL and BTC by their
// coin ids, a token by its CoinGecko id when the note has one, else by its
// Solana mint.
func coinPath(coinID, mint string) (endpoint, path string) {
	switch {
	case mint == notes.WSOL || coinID == "solana":
		return cg.EPCoinRange, "/api/v3/coins/solana/market_chart/range"
	case coinID != "":
		return cg.EPCoinRange, "/api/v3/coins/" + url.PathEscape(coinID) + "/market_chart/range"
	}
	return cg.EPContractRange, "/api/v3/coins/solana/contract/" + url.PathEscape(mint) + "/market_chart/range"
}

// benchID is the CoinGecko id of a call's benchmark.
func benchID(bench string) string {
	if bench == notes.SOLBenchmark {
		return "bitcoin"
	}
	return "solana"
}

func rangeQuery(from, to time.Time) url.Values {
	return url.Values{"vs_currency": {"usd"}, "from": {strconv.FormatInt(from.Unix(), 10)},
		"to": {strconv.FormatInt(to.Unix(), 10)}, "interval": {"hourly"}}
}

// Price is one price picked from a stored answer.
type Price struct {
	USD      float64
	At       time.Time
	Hash     string
	JSONPath string
}

// Nearest picks the price nearest t in a market_chart answer, within
// Tolerance (the earlier one on a tie).
func Nearest(a cg.Answer, t time.Time) (Price, bool) {
	var body struct {
		Prices [][2]float64 `json:"prices"`
	}
	if json.Unmarshal(a.Body, &body) != nil {
		return Price{}, false
	}
	best, bestD := -1, time.Duration(math.MaxInt64)
	for i, p := range body.Prices {
		if p[1] <= 0 {
			continue
		}
		at := time.UnixMilli(int64(p[0])).UTC()
		d := at.Sub(t)
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	if best < 0 || bestD > Tolerance {
		return Price{}, false
	}
	p := body.Prices[best]
	return Price{USD: p[1], At: time.UnixMilli(int64(p[0])).UTC(), Hash: a.Hash, JSONPath: fmt.Sprintf("prices[%d][1]", best)}, true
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
		target := d.WrittenAt.Add(Horizon)
		from, to := Window(target)
		if now.Before(to.Add(Settle)) {
			continue // the window's last hour is not in yet
		}
		ok, why, err := g.one(ctx, d, target, from, to, cache, &res)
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
func (g *Grader) one(ctx context.Context, d due, target, from, to time.Time, cache map[string]cg.Answer, res *Result) (bool, string, error) {
	c := d.Call
	if c.TokenPriceUSD == nil || c.BenchPriceUSD == nil || *c.TokenPriceUSD <= 0 || *c.BenchPriceUSD <= 0 {
		return false, "the note has no starting price", nil
	}
	bench := c.Benchmark
	if bench == "" {
		bench = notes.Benchmark
	}
	q := rangeQuery(from, to)
	tep, tpath := coinPath(d.CoinID, d.Mint)
	bep, bpath := coinPath(benchID(bench), "")
	tp, why, err := g.price(ctx, tep, tpath, q, target, "the token", cache, res)
	if err != nil {
		return false, "", err
	}
	if why != "" {
		return false, why, nil
	}
	bp, why, err := g.price(ctx, bep, bpath, q, target, bench, cache, res)
	if err != nil {
		return false, "", err
	}
	if why != "" {
		return false, why, nil
	}
	came, gap, right, ok := notes.Grade(c, tp.USD, bp.USD)
	if !ok {
		return false, "the prices could not be compared", nil
	}
	tag, err := g.Pool.Exec(ctx, `insert into mandate.analyst_grade (note_id, horizon_days, target_at, benchmark, said, came, is_right, gap_points,
			token_start_usd, bench_start_usd, token_usd, token_at, token_response_hash, token_json_path,
			bench_usd, bench_at, bench_response_hash, bench_json_path, graded_at)
		values ($1, 7, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		on conflict (note_id) do nothing`,
		d.ID, target, bench, c.Said, came, right, gap, *c.TokenPriceUSD, *c.BenchPriceUSD,
		tp.USD, tp.At, tp.Hash, tp.JSONPath, bp.USD, bp.At, bp.Hash, bp.JSONPath, g.now())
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

// price is the price nearest target in the answer for the call: a stored
// answer when there is one (a window that has closed never changes), asked
// again when the stored one has no price near the time. why says why
// there is none; err is a database error.
func (g *Grader) price(ctx context.Context, endpoint, path string, q url.Values, target time.Time, what string,
	cache map[string]cg.Answer, res *Result) (Price, string, error) {
	u := clients.SafeURL(clients.CoinGeckoProRoot + path + "?" + q.Encode())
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
			return Price{}, "", err
		}
	}
	if ok {
		if p, found := Nearest(a, target); found {
			cache[u] = a
			return p, "", nil
		}
		if a.FetchedAt.After(g.now().Add(-RetryEvery)) {
			return Price{}, "CoinGecko has no price for " + what + " within 45 minutes of the time", nil
		}
	}
	res.Calls++
	a, err := g.CG.Get(ctx, endpoint, path, q)
	if err != nil {
		return Price{}, clients.RedactText(err.Error()), nil
	}
	if a.Status != 200 {
		return Price{}, fmt.Sprintf("CoinGecko answered %d", a.Status), nil
	}
	cache[u] = a
	p, found := Nearest(a, target)
	if !found {
		return Price{}, "CoinGecko has no price for " + what + " within 45 minutes of the time", nil
	}
	return p, "", nil
}

// due lists ready notes 7 days old with no result, not tried in the last
// RetryEvery, oldest first.
func (g *Grader) due(ctx context.Context, now time.Time, max int) ([]due, error) {
	rows, err := g.Pool.Query(ctx, `select n.id, n.mint, n.symbol, n.coin_id, n.written_at, n.call
		from mandate.analyst_note n
		left join mandate.analyst_grade gr on gr.note_id = n.id
		left join mandate.analyst_grade_try t on t.note_id = n.id
		where n.status = 'ready' and n.written_at is not null and n.call is not null and gr.note_id is null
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
