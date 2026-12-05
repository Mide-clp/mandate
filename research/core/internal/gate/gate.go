// Package gate decides whether a candidate deserves a research bundle, in
// code, writing one evidence row per check so a rejection is as auditable as
// an acceptance.
package gate

import (
	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/core/internal/labels"

	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/feeds"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Candidate is the row the gate reads.
type Candidate struct {
	ID         string
	Kind       string
	Chain      string
	Identifier string
	Name       string
	URL        string
	Symbol     string
	Feeds      []string
	Signals    map[string]float64
	Links      map[string]string
	// Stock is a stock's facts, read once before the checks (Run fills it
	// for kind stock; tests set it).
	Stock *equity.Facts
}

// Result is one check's outcome. Skipped means the check could not run.
// Why decides what that means: Retry (a service errored) sends the
// candidate back to the queue when the check is hard; NotConfigured (no
// key for the service on this install) means the check does not apply;
// any other skip is missing data, which fails a hard check and counts as
// not passed for a soft one. A skipped check never passes.
type Result struct {
	Pass          bool    `json:"pass"`
	Skipped       bool    `json:"skipped"`
	Retry         bool    `json:"retry,omitempty"`
	NotConfigured bool    `json:"not_configured,omitempty"`
	Value         float64 `json:"value"`
	Claim         string  `json:"claim"`
	Excerpt       string  `json:"excerpt"`
	SourceURL     string  `json:"source_url"`
	Reliability   string  `json:"reliability"`
	BodyHash      string  `json:"body_hash"`
	Error         string  `json:"error,omitempty"`
}

// unconfigured reports a check that does not apply because its service has
// no key here. Verdicts stored before the flag existed carry only the text.
func (r Result) unconfigured() bool {
	return r.Skipped && (r.NotConfigured || r.Error == "no goplus key" || r.Error == "no helius key")
}

// keyFree strips credentials from everything a result stores: the source
// URL (evidence, snapshots, gate_result) and the free text an error or an
// excerpt may quote a URL in.
func (r Result) keyFree() Result {
	r.SourceURL = clients.SafeURL(r.SourceURL)
	r.Excerpt = clients.RedactText(r.Excerpt)
	r.Claim = clients.RedactText(r.Claim)
	r.Error = clients.RedactText(r.Error)
	return r
}

// Check is one gate rule.
type Check interface {
	Name() string
	Component() string
	Hard() bool
	Applies(c Candidate) bool
	Run(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Result
}

// All lists the checks in version 1, in run order.
func All() []Check {
	return []Check{
		blocklist{}, mintAuthority{}, freezeAuthority{}, token2022{}, top10{}, holders{},
		liquidity{}, volToLiq{}, pairAge{}, lpLocked{}, goplusFlags{}, websiteSocial{},
		tvlFloor{}, feesExist{}, devActivity{}, mcapBand{},
		listedExchange{}, instrumentType{}, stockMarketCap{}, priceFloor{}, dollarVolume{}, reverseSplit{}, goingConcern{}, filingCurrent{},
	}
}

// Verdict is the gate's decision for one candidate.
type Verdict struct {
	Passed    bool              `json:"passed"`
	Version   string            `json:"version"`
	Hard      map[string]Result `json:"hard"`
	Soft      map[string]Result `json:"soft"`
	SoftShare float64           `json:"soft_share"`
	Reasons   []string          `json:"reasons"`
	// Retry is set when no hard check failed but at least one could not
	// run because a service errored: the candidate is gated again later.
	Retry   bool      `json:"retry,omitempty"`
	Waiting []string  `json:"waiting,omitempty"`
	RanAt   time.Time `json:"ran_at"`
	// Market is "stocks" for a stock, whose soft share is StockSoftPassShare.
	Market string `json:"market,omitempty"`
}

// MaxAttempts is how many times a candidate is gated before a hard check
// that keeps erroring fails it.
const MaxAttempts = 5

// RetryDelay is the wait before the next try after attempt n (1 based):
// 5, 10, 20, 40 minutes, never above two hours.
func RetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := 5 * time.Minute
	for i := 1; i < attempt && d < 2*time.Hour; i++ {
		d *= 2
	}
	if d > 2*time.Hour {
		d = 2 * time.Hour
	}
	return d
}

// Evaluate runs every applicable check and decides. Pure apart from the
// network calls the checks make.
func Evaluate(ctx context.Context, c Candidate, d *clients.Clients, t Thresholds) Verdict {
	v := Verdict{Version: t.Version, Hard: map[string]Result{}, Soft: map[string]Result{}, RanAt: time.Now().UTC()}
	if isStock(c) {
		v.Market = "stocks"
	}
	for _, ch := range All() {
		if !ch.Applies(c) {
			continue
		}
		r := ch.Run(ctx, c, d, t).keyFree()
		if ch.Hard() {
			v.Hard[ch.Name()] = r
		} else {
			v.Soft[ch.Name()] = r
		}
	}
	return decide(v, t)
}

// decide turns the check results into the verdict. In run order: a hard
// check that failed, or that was skipped for missing data, drops the
// candidate; else a hard check that hit a service error asks for a retry;
// else the soft share decides, with every skipped soft check counted as
// not passed and an empty soft set scoring 0.
func decide(v Verdict, t Thresholds) Verdict {
	v.Reasons, v.Waiting, v.Retry, v.Passed = nil, nil, false, false
	hardOK := true
	for _, ch := range All() {
		r, ok := v.Hard[ch.Name()]
		if !ok || r.unconfigured() {
			continue
		}
		switch {
		case r.Retry:
			v.Waiting = append(v.Waiting, ch.Name()+": "+r.Error)
		case r.Skipped:
			hardOK = false
			v.Reasons = append(v.Reasons, ch.Name()+": could not be checked ("+r.Error+")")
		case !r.Pass:
			hardOK = false
			v.Reasons = append(v.Reasons, ch.Name()+": "+r.Claim)
		}
	}
	softApplicable, softPassed := 0, 0
	for _, ch := range All() {
		r, ok := v.Soft[ch.Name()]
		if !ok || r.unconfigured() {
			continue
		}
		softApplicable++
		if !r.Skipped && r.Pass {
			softPassed++
		}
	}
	v.SoftShare = 0
	if softApplicable > 0 {
		v.SoftShare = float64(softPassed) / float64(softApplicable)
	}
	if !hardOK {
		return v
	}
	if len(v.Waiting) > 0 {
		v.Retry = true
		return v
	}
	need := t.SoftPassShare
	if v.Market == "stocks" {
		need = t.StockSoftPassShare
	}
	v.Passed = v.SoftShare >= need
	if !v.Passed {
		v.Reasons = append(v.Reasons, fmt.Sprintf("soft checks: %d of %d passed", softPassed, softApplicable))
	}
	return v
}

// GiveUp turns a retry verdict into a drop once the attempts are spent,
// naming the checks that never ran.
func (v Verdict) GiveUp(attempts int) Verdict {
	v.Retry = false
	v.Passed = false
	for _, w := range v.Waiting {
		v.Reasons = append(v.Reasons, fmt.Sprintf("could not be checked after %d tries: %s", attempts, w))
	}
	return v
}

// Run gates one candidate end to end in one transaction: a jobs and runs row
// for the audit, the evidence rows, the subject on pass, and the
// candidate's new status. A verdict that asks for a retry sends the
// candidate back to 'new' with a backoff instead, until MaxAttempts, when
// it is dropped with the checks that never ran as the reason. Events are
// emitted only after the commit.
func Run(ctx context.Context, pool *pgxpool.Pool, d *clients.Clients, c Candidate) (Verdict, error) {
	t := Load(ctx, pool)
	d.HTTP.ResetMemo()
	if isStock(c) && c.Stock == nil {
		f := StockFacts(ctx, pool, c.Identifier)
		c.Stock = &f
	}
	v := Evaluate(ctx, c, d, t)
	return Record(ctx, pool, c, v, t)
}

// Record writes a verdict Evaluate produced; Run's second half, separate so
// a test can record a verdict without the network.
func Record(ctx context.Context, pool *pgxpool.Pool, c Candidate, v Verdict, t Thresholds) (Verdict, error) {
	var emit []func()
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		emit = nil
		if v.Retry {
			var attempts int
			if err := tx.QueryRow(ctx, `select gate_attempts from candidates where id = $1 for update`, c.ID).Scan(&attempts); err != nil {
				return err
			}
			attempts++
			if attempts < MaxAttempts {
				res, _ := json.Marshal(v)
				delay := RetryDelay(attempts)
				if _, err := tx.Exec(ctx, `update candidates set status = 'new', gate_attempts = $1,
					gate_retry_at = now() + make_interval(secs => $2), gating_since = null, gate_result = $3
					where id = $4`, attempts, delay.Seconds(), res, c.ID); err != nil {
					return err
				}
				emit = append(emit, func() {
					events.EmitAs(ctx, pool, events.ActorGate, "", "gate.retry", "candidate", c.ID, map[string]any{
						"name": c.Name, "identifier": c.Identifier, "subject": c.Display(), "attempt": attempts,
						"max_attempts": MaxAttempts, "retry_in_s": delay.Seconds(), "waiting": v.Waiting})
				})
				return nil
			}
			v = v.GiveUp(attempts)
			if _, err := tx.Exec(ctx, `update candidates set gate_attempts = $1 where id = $2`, attempts, c.ID); err != nil {
				return err
			}
		}
		more, err := record(ctx, tx, pool, c, v, t)
		emit = append(emit, more...)
		return err
	})
	if err != nil {
		return v, err
	}
	for _, f := range emit {
		f()
	}
	return v, nil
}

// record writes the audit rows and the final status inside the caller's
// transaction, returning the events to emit after the commit.
func record(ctx context.Context, tx pgx.Tx, pool *pgxpool.Pool, c Candidate, v Verdict, t Thresholds) ([]func(), error) {
	var jobID, runID string
	subj, _ := json.Marshal(map[string]any{"candidate_id": c.ID, "kind": c.Kind, "chain": c.Chain, "identifier": c.Identifier, "name": c.Name})
	if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, status, started_at, finished_at)
		values ('gate', $1, 0, 'done', now(), now()) returning id::text`, subj).Scan(&jobID); err != nil {
		return nil, fmt.Errorf("gate job: %w", err)
	}
	if err := tx.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, finished_at, cost_usd, turns)
		values (gen_random_uuid(), $1, 'done', 'code:gate', $2, now(), 0, 0) returning id::text`, jobID, t.Version).Scan(&runID); err != nil {
		return nil, fmt.Errorf("gate run: %w", err)
	}
	var subjectID *string
	if v.Passed {
		var sid string
		var err error
		if isStock(c) {
			sid, err = stockSubject(ctx, tx, c)
		} else {
			err = tx.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, url, status)
			values ($1, nullif($2, ''), $3, nullif($4, ''), nullif($5, ''), 'candidate')
			on conflict (kind, coalesce(chain, ''), coalesce(identifier, ''), coalesce(name, ''))
			do update set url = coalesce(excluded.url, subjects.url), updated_at = now()
			returning id::text`, subjectKind(c), strings.ToLower(c.Chain), normalise(c), c.Name, c.URL).Scan(&sid)
		}
		if err != nil {
			return nil, fmt.Errorf("gate subject: %w", err)
		}
		subjectID = &sid
		// the find's labels become the asset's when it has none yet
		if err := labels.FromCandidate(ctx, tx, sid, c.ID); err != nil {
			return nil, fmt.Errorf("gate subject labels: %w", err)
		}
		if _, err := tx.Exec(ctx, `update runs set subject_id = $1 where id = $2`, sid, runID); err != nil {
			return nil, fmt.Errorf("gate run subject: %w", err)
		}
		if _, err := tx.Exec(ctx, `update jobs set subject_id = $1 where id = $2`, sid, jobID); err != nil {
			return nil, fmt.Errorf("gate job subject: %w", err)
		}
	}
	write := func(name string, r Result) error {
		if r.Skipped {
			return nil
		}
		excerpt := r.Excerpt
		if len(excerpt) > 2000 {
			excerpt = excerpt[:2000]
		}
		if _, err := tx.Exec(ctx, `insert into evidence (run_id, subject, subject_id, component, source_type, source_url,
			retrieved_at, claim, excerpt, supports, reliability, snapshot_hash)
			values ($1, $2, $3, $4, 'api', $5, $6, $7, $8, $9, $10, nullif($11, ''))`,
			runID, subj, subjectID, componentOf(name), r.SourceURL, v.RanAt.Format(time.RFC3339),
			r.Claim, excerpt, r.Pass, r.Reliability, r.BodyHash); err != nil {
			return fmt.Errorf("gate evidence %s: %w", name, err)
		}
		if r.BodyHash != "" {
			if _, err := tx.Exec(ctx, `insert into snapshots (hash, url, run_id, bytes, path)
				values ($1, $2, $3, 0, '') on conflict (hash) do nothing`, r.BodyHash, r.SourceURL, runID); err != nil {
				return fmt.Errorf("gate snapshot %s: %w", name, err)
			}
		}
		return nil
	}
	for name, r := range v.Hard {
		if err := write(name, r); err != nil {
			return nil, err
		}
	}
	for name, r := range v.Soft {
		if err := write(name, r); err != nil {
			return nil, err
		}
	}
	status := "dropped"
	if v.Passed {
		status = "gated"
	}
	if err := feeds.CountGated(ctx, tx, c.Feeds, v.Passed); err != nil {
		return nil, fmt.Errorf("gate feed counts: %w", err)
	}
	res, _ := json.Marshal(v)
	if _, err := tx.Exec(ctx, `update candidates set status = $1, gate_version = $2, gate_passed = $3, gate_result = $4,
		gate_run_id = $5, gate_at = now(), subject_id = coalesce($6, subject_id), gate_retry_at = null, gating_since = null
		where id = $7`,
		status, t.Version, v.Passed, res, runID, subjectID, c.ID); err != nil {
		return nil, fmt.Errorf("gate candidate: %w", err)
	}
	reason := ""
	if len(v.Reasons) > 0 {
		reason = v.Reasons[0]
	}
	payload := map[string]any{"name": c.Name, "identifier": c.Identifier, "kind": c.Kind, "subject": c.Display(),
		"passed": v.Passed, "reason": reason, "soft_share": v.SoftShare, "version": t.Version, "run_id": runID}
	if len(c.Feeds) > 0 {
		payload["source"] = feedName(c.Feeds[0])
	}
	verb := events.PassedGate
	if v.Passed {
		passed, total, warnings := v.tally()
		payload["passed"], payload["total"], payload["warnings"] = passed, total, warnings
	} else {
		verb = events.FailedGate
		for k, val := range v.failure(t) {
			payload[k] = val
		}
	}
	count := len(v.Hard) + len(v.Soft)
	var after []func()
	if subjectID != nil && isStock(c) {
		// a stock's identity (CIK, exchange, sector) is resolved once it is a subject
		sid := *subjectID
		after = append(after, func() { ResolveStock(pool, sid) })
	}
	return append(after,
		func() { events.EmitAs(ctx, pool, events.ActorGate, verb, "gate.decided", "candidate", c.ID, payload) },
		func() {
			events.EmitAs(ctx, pool, events.ActorGate, "", "evidence.added", "run", runID, map[string]any{"count": count, "role": "gate", "name": c.Name})
		},
	), nil
}

// Display is the candidate as a sentence names it: its ticker with "$",
// else its name, else the first seven characters of its identifier.
func (c Candidate) Display() string {
	switch {
	case c.Symbol != "":
		return "$" + strings.ToUpper(c.Symbol)
	case c.Name != "":
		return c.Name
	case len(c.Identifier) > 12:
		return c.Identifier[:7]
	case c.Identifier != "":
		return c.Identifier
	}
	return "n/a"
}

// feedName is the feed as its row names it.
func feedName(feed string) string {
	switch strings.ToLower(feed) {
	case "dexscreener":
		return "DexScreener"
	case "coingecko":
		return "CoinGecko"
	case "manual":
		return "You"
	}
	return feed
}

// tally counts the checks that ran: passed, total and soft failures (the
// warnings), for the passed_gate row.
func (v Verdict) tally() (passed, total, warnings int) {
	for _, r := range v.Hard {
		if r.Skipped {
			continue
		}
		total++
		if r.Pass {
			passed++
		}
	}
	for _, r := range v.Soft {
		if r.Skipped {
			continue
		}
		total++
		if r.Pass {
			passed++
		} else {
			warnings++
		}
	}
	return
}

// failure names the check that rejected the candidate with its value and
// the limit it missed, for the failed_gate row: "liquidity $0, minimum
// $100k". Without a numeric limit the reason text stands.
func (v Verdict) failure(t Thresholds) map[string]any {
	for _, ch := range All() {
		r, ok := v.Hard[ch.Name()]
		if !ok || r.Skipped || r.Pass {
			continue
		}
		out := map[string]any{"check": ch.Name()}
		switch ch.Name() {
		case "liquidity_usd":
			out["value"], out["min"], out["unit"] = r.Value, t.MinLiquidityUSD, "usd"
		case "pair_age":
			out["value"], out["min"], out["unit"] = r.Value, t.MinPairAgeDays, "days"
		case "lp_locked_or_burned":
			out["value"], out["min"], out["unit"] = r.Value, t.MinLPLockedPct, "pct"
		case "stock_market_cap":
			out["value"], out["min"], out["unit"] = r.Value, t.MinStockMarketCapUSD, "usd"
		case "price_floor":
			out["value"], out["min"], out["unit"] = r.Value, t.MinStockPriceUSD, "usd"
		case "dollar_volume":
			out["value"], out["min"], out["unit"] = r.Value, t.MinStockDollarVolumeUSD, "usd"
		}
		return out
	}
	// a hard check that could not run and so failed (missing data, or a
	// service that kept erroring until the attempts ran out)
	for _, ch := range All() {
		r, ok := v.Hard[ch.Name()]
		if !ok || !r.Skipped || r.unconfigured() {
			continue
		}
		return map[string]any{"check": ch.Name(), "reason": ch.Name() + " could not be checked: " + r.Error}
	}
	for _, ch := range All() {
		r, ok := v.Soft[ch.Name()]
		if !ok || r.Skipped || r.Pass {
			continue
		}
		return map[string]any{"check": "soft checks", "reason": fmt.Sprintf("soft checks: %s", strings.TrimPrefix(lastReason(v), "soft checks: "))}
	}
	return map[string]any{"check": "soft checks"}
}

func lastReason(v Verdict) string {
	if len(v.Reasons) == 0 {
		return ""
	}
	return v.Reasons[len(v.Reasons)-1]
}

func componentOf(check string) string {
	for _, ch := range All() {
		if ch.Name() == check {
			return ch.Component()
		}
	}
	return "risk"
}

func subjectKind(c Candidate) string {
	switch c.Kind {
	case "token", "coin", "protocol", "stock":
		return c.Kind
	}
	return "project"
}

// normalise keeps Solana addresses as they are, lowercases EVM ones, and
// leaves slugs and ids alone.
func normalise(c Candidate) string {
	if strings.HasPrefix(c.Identifier, "0x") {
		return strings.ToLower(c.Identifier)
	}
	return c.Identifier
}

// LoadCandidate reads one candidate row into the gate's struct.
func LoadCandidate(ctx context.Context, pool *pgxpool.Pool, id string) (Candidate, error) {
	var c Candidate
	var chain, name, url, kind, symbol *string
	var sig, links []byte
	err := pool.QueryRow(ctx, `select id::text, kind, chain, identifier, name, url, signals, links, symbol, feeds from candidates where id = $1`, id).
		Scan(&c.ID, &kind, &chain, &c.Identifier, &name, &url, &sig, &links, &symbol, &c.Feeds)
	if err != nil {
		return c, err
	}
	if symbol != nil {
		c.Symbol = *symbol
	}
	if kind != nil {
		c.Kind = *kind
	}
	if chain != nil {
		c.Chain = *chain
	}
	if name != nil {
		c.Name = *name
	}
	if url != nil {
		c.URL = *url
	}
	_ = json.Unmarshal(sig, &c.Signals)
	_ = json.Unmarshal(links, &c.Links)
	if c.Signals == nil {
		c.Signals = map[string]float64{}
	}
	if c.Links == nil {
		c.Links = map[string]string{}
	}
	return c, nil
}
