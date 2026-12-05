// Package trading is the core side of trading: the authorization path
// every decision goes through (automatic from the promoter, manual from the
// API), the book the policy reads, the paper gate that stands between a
// policy version and live mode, and the HTTP handlers. The trader container
// consumes the orders this package queues; the wallet key never enters the
// core.
package trading

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/tokens"
	"github.com/mide-clp/mandate/research/core/internal/trading/policy"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// PolicyRow is the active policy_versions row.
type PolicyRow struct {
	ID          string        `json:"id"`
	Version     string        `json:"version"`
	Params      policy.Params `json:"params"`
	Mode        string        `json:"mode"`
	Active      bool          `json:"active"`
	ActivatedAt time.Time     `json:"activated_at"`
	LiveSince   *time.Time    `json:"live_since"`
	Author      string        `json:"author"`
	Note        string        `json:"note"`
	CreatedAt   time.Time     `json:"created_at"`
}

const selectPolicy = `select id::text, version, params, mode, active, coalesce(activated_at, created_at), live_since, author, coalesce(note, ''), created_at from policy_versions`

func scanPolicy(row pgx.Row) (*PolicyRow, error) {
	var p PolicyRow
	var params []byte
	if err := row.Scan(&p.ID, &p.Version, &params, &p.Mode, &p.Active, &p.ActivatedAt, &p.LiveSince, &p.Author, &p.Note, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.Params = policy.DefaultParams()
	if err := json.Unmarshal(params, &p.Params); err != nil {
		return nil, fmt.Errorf("policy %s params: %w", p.ID, err)
	}
	return &p, nil
}

// ActivePolicy returns the active row, seeding the latest registered version
// with its default parameters in paper mode when no row exists yet.
func ActivePolicy(ctx context.Context, pool *pgxpool.Pool) (*PolicyRow, error) {
	p, err := scanPolicy(pool.QueryRow(ctx, selectPolicy+` where active`))
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if _, err := InsertPolicyVersion(ctx, pool, policy.Latest, policy.DefaultParams(), "mandate", "seeded on first start"); err != nil {
		return nil, err
	}
	return scanPolicy(pool.QueryRow(ctx, selectPolicy+` where active`))
}

// InsertPolicyVersion inserts a version in paper mode and makes it the
// active one. Live mode is only ever reached through SetMode after the
// paper gate; a parameter change is a new row, never an update.
func InsertPolicyVersion(ctx context.Context, pool *pgxpool.Pool, version string, params policy.Params, author, note string) (*PolicyRow, error) {
	if _, ok := policy.Get(version); !ok {
		return nil, fmt.Errorf("policy version %q is not registered (have %v)", version, policy.Versions())
	}
	if err := validateParams(params); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(params)
	var id string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update policy_versions set active = false where active`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `insert into policy_versions (version, params, mode, active, activated_at, author, note)
			values ($1, $2, 'paper', true, now(), $3, nullif($4, '')) returning id::text`, version, b, author, note).Scan(&id)
	})
	if err != nil {
		return nil, err
	}
	return scanPolicy(pool.QueryRow(ctx, selectPolicy+` where id = $1`, id))
}

func validateParams(p policy.Params) error {
	switch {
	case p.MaxPositionSOL <= 0:
		return errors.New("max_position_sol must be positive")
	case p.MinPositionSOL < 0 || p.MinPositionSOL > p.MaxPositionSOL:
		return errors.New("min_position_sol must be between 0 and max_position_sol")
	case p.MaxExposureSOL < p.MaxPositionSOL:
		return errors.New("max_exposure_sol must be at least max_position_sol")
	case p.DailyLossSOL <= 0:
		return errors.New("daily_loss_sol must be positive")
	case p.MinScore < 0 || p.MinScore > 100 || p.MinConfidence < 0 || p.MinConfidence > 1:
		return errors.New("min_score must be 0 to 100 and min_confidence 0 to 1")
	case p.MaxPriceImpactPct <= 0 || p.HardPriceImpactPct < p.MaxPriceImpactPct:
		return errors.New("max_price_impact_pct must be positive and hard_price_impact_pct at least it")
	case p.MaxReportAgeHours <= 0:
		return errors.New("max_report_age_hours must be positive")
	case p.SizeCurve.ScoreFull <= p.MinScore || p.SizeCurve.ConfidenceFull <= p.MinConfidence:
		return errors.New("size_curve score_full and confidence_full must exceed the minimums")
	case p.SizeCurve.Floor < 0 || p.SizeCurve.Floor > 1:
		return errors.New("size_curve floor must be 0 to 1")
	case p.SlippageBps <= 0 || p.SlippageBps > 1000:
		return errors.New("slippage_bps must be 1 to 1000")
	}
	return nil
}

// HaltState is what stops new buys: the trading halt (PUT /api/trading/halt)
// or Mandate kill switch (POST /api/kill, scripts/kill_switch.sh). Either
// one halts trading; exits still run.
type HaltState struct {
	TradingHalt bool `json:"trading_halt"`
	KillSwitch  bool `json:"kill_switch"`
}

// On reports whether trading is halted by either setting.
func (h HaltState) On() bool { return h.TradingHalt || h.KillSwitch }

// Reason names what halted trading, for a decision's reasons.
func (h HaltState) Reason() string {
	switch {
	case h.TradingHalt && h.KillSwitch:
		return "trading halt and kill switch are on"
	case h.KillSwitch:
		return "the kill switch is on"
	case h.TradingHalt:
		return "trading halt is on"
	}
	return ""
}

// ReadHalt reads both settings.
func ReadHalt(ctx context.Context, pool *pgxpool.Pool) (HaltState, error) {
	var h HaltState
	err := pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'trading_halt'), false),
		coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)`).Scan(&h.TradingHalt, &h.KillSwitch)
	return h, err
}

// Halted reports whether trading is halted by the trading_halt setting or
// the kill switch.
func Halted(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	h, err := ReadHalt(ctx, pool)
	return h.On(), err
}

// SetHalt writes the trading_halt setting and narrates it. The kill switch
// is its own setting and is not touched.
func SetHalt(ctx context.Context, pool *pgxpool.Pool, on bool, actor, reason string) error {
	v := "false"
	if on {
		v = "true"
	}
	if _, err := pool.Exec(ctx, `insert into settings (key, value, updated_at) values ('trading_halt', $1::jsonb, now())
		on conflict (key) do update set value = excluded.value, updated_at = now()`, v); err != nil {
		return err
	}
	verb := events.Resumed
	if on {
		verb = events.Stopped
	}
	emit(ctx, pool, actor, verb, "trading.halt", "setting", "trading_halt", map[string]any{"value": on, "reason": reason, "actor": actor})
	return nil
}

// emit writes one events row through events.EmitAs, so the verb is checked
// against the enum and the tape is woken.
func emit(ctx context.Context, pool *pgxpool.Pool, actor string, verb events.Verb, topic, entity, entityID string, payload map[string]any) {
	events.EmitAs(ctx, pool, actor, verb, topic, entity, entityID, payload)
}

// Caps are the three numbers that make up the trading budget.
type Caps struct {
	MaxPositionSOL float64 `json:"max_position_sol"`
	MaxExposureSOL float64 `json:"max_exposure_sol"`
	DailyLossSOL   float64 `json:"daily_loss_sol"`
}

// CapsOf reads the budget out of a parameter set.
func CapsOf(p policy.Params) Caps {
	return Caps{MaxPositionSOL: p.MaxPositionSOL, MaxExposureSOL: p.MaxExposureSOL, DailyLossSOL: p.DailyLossSOL}
}

// Binding is the exact text a budget confirm token is bound to.
func (c Caps) Binding() string {
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	return "max_position_sol=" + f(c.MaxPositionSOL) + ",max_exposure_sol=" + f(c.MaxExposureSOL) + ",daily_loss_sol=" + f(c.DailyLossSOL)
}

// Raised lists the caps in next that are above the same cap in c.
func (c Caps) Raised(next Caps) []string {
	var out []string
	if next.MaxPositionSOL > c.MaxPositionSOL {
		out = append(out, "max_position_sol")
	}
	if next.MaxExposureSOL > c.MaxExposureSOL {
		out = append(out, "max_exposure_sol")
	}
	if next.DailyLossSOL > c.DailyLossSOL {
		out = append(out, "daily_loss_sol")
	}
	return out
}

// ErrNotTradeable marks a report whose subject the trader cannot buy.
var ErrNotTradeable = errors.New("subject is not a Solana token")

// Manual marks a decision taken by an operator through the API.
type Manual struct {
	Actor  string
	Reason string
}

// Outcome is what Authorize produced.
type Outcome struct {
	AuthorizationID string          `json:"authorization_id"`
	OrderID         string          `json:"order_id,omitempty"`
	Decision        policy.Decision `json:"decision"`
	Inputs          policy.Inputs   `json:"inputs"`
}

// solPrice caches the SOL price for a minute so a pass over twenty reports
// spends its one-a-second budget on tokens and quotes.
var solPrice struct {
	mu  sync.Mutex
	usd float64
	at  time.Time
}

func solUSD(ctx context.Context, jup *clients.Jupiter) (float64, error) {
	solPrice.mu.Lock()
	defer solPrice.mu.Unlock()
	if time.Since(solPrice.at) < time.Minute && solPrice.usd > 0 {
		return solPrice.usd, nil
	}
	p, err := jup.Prices(ctx, []string{clients.SOLMint})
	if err != nil {
		return 0, err
	}
	if p[clients.SOLMint].USDPrice <= 0 {
		return 0, errors.New("jupiter: no SOL price")
	}
	solPrice.usd, solPrice.at = p[clients.SOLMint].USDPrice, time.Now()
	return solPrice.usd, nil
}

type reportRow struct {
	policy.Report
	SubjectID string
	RunID     string
	BundleID  string
}

func loadReport(ctx context.Context, pool *pgxpool.Pool, reportID string) (*reportRow, *policy.Subject, error) {
	var r reportRow
	var comps, risks, unknowns []byte
	var subj policy.Subject
	var chain, ident, name, kind, direction, resolved *string
	err := pool.QueryRow(ctx, `select r.id::text, r.subject_id::text, r.run_id::text, coalesce(r.bundle_id::text, ''),
			coalesce(r.score_total, 0), coalesce(r.score_components, '{}'), coalesce(r.confidence, 0), coalesce(r.risks, '[]'), coalesce(r.unknowns, '[]'),
			r.direction, r.created_at, s.kind, s.chain, s.identifier, s.name,
			(select t.solana_mint from subject_tokens t where t.subject_id = s.id and t.confidence >= $2)
		from reports r join subjects s on s.id = r.subject_id where r.id = $1`, reportID, tokens.MinTradeConfidence).Scan(
		&r.ID, &r.SubjectID, &r.RunID, &r.BundleID, &r.ScoreTotal, &comps, &r.Confidence, &risks, &unknowns,
		&direction, &r.CreatedAt, &kind, &chain, &ident, &name, &resolved)
	if err != nil {
		return nil, nil, err
	}
	r.Direction = deref(direction)
	r.Components = map[string]float64{}
	var sc struct {
		Components map[string]struct {
			Points float64 `json:"points"`
		} `json:"components"`
	}
	if json.Unmarshal(comps, &sc) == nil {
		for k, v := range sc.Components {
			r.Components[k] = v.Points
		}
	}
	var list []json.RawMessage
	if json.Unmarshal(risks, &list) == nil {
		r.RiskCount = len(list)
	}
	list = nil
	if json.Unmarshal(unknowns, &list) == nil {
		r.UnknownCount = len(list)
	}
	subj = policy.Subject{ID: r.SubjectID, Kind: deref(kind), Chain: deref(chain), Mint: deref(ident), Name: deref(name)}
	return &r, ResolvedSubject(subj, deref(resolved)), nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ResolvedSubject is what the trader buys for a subject. A Solana token is
// itself. A project, protocol or coin with a mint the resolver found at or
// above tokens.MinTradeConfidence (subject_tokens) is bought as that token;
// without one it keeps its own kind and Tradeable refuses it.
func ResolvedSubject(s policy.Subject, resolvedMint string) *policy.Subject {
	switch s.Kind {
	case "token", "memecoin":
		return &s
	}
	if resolvedMint != "" {
		s.Kind, s.Chain, s.Mint = "token", "solana", resolvedMint
	}
	return &s
}

// Tradeable reports whether the trader can buy the subject.
func Tradeable(s policy.Subject) bool {
	if s.Mint == "" || len(s.Mint) < 32 {
		return false
	}
	switch s.Chain {
	case "solana", "Solana", "sol":
	default:
		return false
	}
	switch s.Kind {
	case "token", "memecoin":
		return true
	}
	return false
}

func loadBook(ctx context.Context, pool *pgxpool.Pool, mode, mint string) (policy.Book, error) {
	var b policy.Book
	if err := pool.QueryRow(ctx, `select count(*), coalesce(sum(cost_sol), 0)::float8 from positions where mode = $1 and status <> 'closed'`, mode).Scan(&b.OpenPositions, &b.ExposureSOL); err != nil {
		return b, err
	}
	if err := pool.QueryRow(ctx, `select exists(select 1 from positions where mode = $1 and mint = $2 and status <> 'closed')
		or exists(select 1 from orders where mode = $1 and mint = $2 and side = 'buy' and status in ('queued', 'claimed', 'submitted'))`, mode, mint).Scan(&b.HasOpenPosition); err != nil {
		return b, err
	}
	if err := pool.QueryRow(ctx, `select coalesce((select profit_sol::float8 from trading_daily_profit where mode = $1 and day = (now() at time zone 'utc')::date), 0)`, mode).Scan(&b.RealisedTodaySOL); err != nil {
		return b, err
	}
	// Queued and in-flight buys count as exposure already, so two reports in
	// one pass cannot both fill the last slot under the cap.
	var pending float64
	if err := pool.QueryRow(ctx, `select coalesce(sum(amount_in_sol), 0)::float8 from orders where mode = $1 and side = 'buy' and status in ('queued', 'claimed', 'submitted')`, mode).Scan(&pending); err != nil {
		return b, err
	}
	b.ExposureSOL += pending
	if mode == policy.ModeLive {
		var raw []byte
		if err := pool.QueryRow(ctx, `select value from settings where key = 'trading_wallet'`).Scan(&raw); err == nil {
			var w struct {
				BalanceSOL float64   `json:"balance_sol"`
				At         time.Time `json:"at"`
			}
			if json.Unmarshal(raw, &w) == nil && time.Since(w.At) < 15*time.Minute {
				b.WalletSOL, b.WalletKnown = w.BalanceSOL, true
			}
		}
	}
	return b, nil
}

func evidenceIDs(ctx context.Context, pool *pgxpool.Pool, r *reportRow) []int64 {
	var rows pgx.Rows
	var err error
	if r.BundleID != "" {
		rows, err = pool.Query(ctx, `select id from evidence where run_id in (select id from runs where bundle_id = $1) order by id limit 1000`, r.BundleID)
	} else {
		rows, err = pool.Query(ctx, `select id from evidence where run_id = $1 order by id limit 1000`, r.RunID)
	}
	if err != nil {
		return nil
	}
	ids, _ := pgx.CollectRows(rows, pgx.RowTo[int64])
	return ids
}

// Authorize is the one path to a decision. It loads the report and subject,
// asks Jupiter about the token and for a quote at the intended size, reads
// the book and the active policy, calls the policy version, writes the
// authorization row (every decision, including no) and, on a promote in
// paper or live mode, a queued buy order. A manual decision passes Manual
// and is written with manual = true and the operator as actor.
func Authorize(ctx context.Context, pool *pgxpool.Pool, jup *clients.Jupiter, reportID string, manual *Manual) (*Outcome, error) {
	r, subj, err := loadReport(ctx, pool, reportID)
	if err != nil {
		return nil, err
	}
	if !Tradeable(*subj) {
		return nil, fmt.Errorf("%w: kind %q chain %q", ErrNotTradeable, subj.Kind, subj.Chain)
	}
	pv, err := ActivePolicy(ctx, pool)
	if err != nil {
		return nil, err
	}
	fn, ok := policy.Get(pv.Version)
	if !ok {
		return nil, fmt.Errorf("active policy version %q is not registered", pv.Version)
	}
	hs, err := ReadHalt(ctx, pool)
	if err != nil {
		return nil, err
	}
	halt := hs.On()
	book, err := loadBook(ctx, pool, pv.Mode, subj.Mint)
	if err != nil {
		return nil, err
	}
	in := policy.Inputs{Report: r.Report, Subject: *subj, Book: book, Params: pv.Params, Mode: pv.Mode, Halt: halt, Manual: manual != nil, Now: time.Now().UTC()}

	// Token data and the SOL price. A network failure is returned, not
	// recorded: the promoter retries later rather than writing a no that
	// blames the token for Jupiter being down.
	tok, err := jup.Token(ctx, subj.Mint)
	if err != nil {
		return nil, fmt.Errorf("tokens v2 %s: %w", subj.Mint, err)
	}
	usd, err := solUSD(ctx, jup)
	if err != nil {
		return nil, err
	}
	if tok != nil {
		in.Token = policy.Token{Known: true, MintAuthorityDisabled: tok.Audit.MintAuthorityDisabled, FreezeAuthorityDisabled: tok.Audit.FreezeAuthorityDisabled,
			Suspicious: tok.Audit.IsSus, TopHoldersPct: tok.Audit.TopHoldersPercentage, OrganicScore: tok.OrganicScore, Holders: tok.HolderCount,
			LiquidityUSD: tok.Liquidity, SOLPriceUSD: usd, Decimals: tok.Decimals}
	}

	// The quote at the intended size. Below the minimum position there is
	// nothing to quote; the caps already decide.
	size := policy.IntendedSize(in)
	var quoteRaw json.RawMessage
	if size >= pv.Params.MinPositionSOL && size > 0 {
		lamports := uint64(size * 1e9)
		o, err := jup.Order(ctx, clients.OrderRequest{InputMint: clients.SOLMint, OutputMint: subj.Mint, Amount: lamports, SlippageBps: pv.Params.SlippageBps})
		switch {
		case err == nil:
			in.Quote = &policy.Quote{InAmountLamports: o.InAmountU64(), OutAmount: o.OutAmountU64(), PriceImpactPct: o.PriceImpact(),
				SlippageBps: o.SlippageBps, RequestID: o.RequestID, Route: o.RouteLabel()}
			quoteRaw = o.Raw
		case errors.Is(err, clients.ErrNoRoute):
			quoteRaw, _ = json.Marshal(map[string]string{"error": err.Error()})
		default:
			return nil, fmt.Errorf("swap v2 order %s: %w", subj.Mint, err)
		}
	}

	d := fn(in)
	if hs.KillSwitch {
		d.Reasons = append(d.Reasons, hs.Reason())
	}
	// No paper buy on an AI score alone. An automatic decision the policy would promote becomes a
	// prompt; the buy happens only when you accept it (AcceptPrompt).
	if manual == nil && d.Promote() {
		d.Decision = DecisionPrompt
		d.Reasons = append(d.Reasons, "waits for you: the promoter raises a prompt instead of buying")
	}
	actor, reason := "mandate", "open"
	if manual != nil {
		actor, reason = manual.Actor, "manual"
		if manual.Reason != "" {
			d.Reasons = append(d.Reasons, "operator: "+manual.Reason)
		}
	}
	out := &Outcome{Decision: d, Inputs: in}
	gates, _ := json.Marshal(d.Gates)
	comps, _ := json.Marshal(d.Components)
	inputs, _ := json.Marshal(in)
	if quoteRaw == nil {
		quoteRaw = json.RawMessage(`null`)
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var promptStatus *string
		if d.Decision == DecisionPrompt {
			open := "open"
			promptStatus = &open
		}
		if err := tx.QueryRow(ctx, `insert into authorizations (policy_version_id, policy_code, report_id, subject_id, decision, manual, actor, mode,
				size_sol, score_total, components, confidence, gates, inputs, evidence_ids, quote, reasons, prompt_status)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18) returning id::text`,
			pv.ID, d.Version, r.ID, subj.ID, d.Decision, manual != nil, actor, pv.Mode,
			d.SizeSOL, r.ScoreTotal, comps, r.Confidence, gates, inputs, evidenceIDs(ctx, pool, r), quoteRaw, d.Reasons, promptStatus).Scan(&out.AuthorizationID); err != nil {
			return err
		}
		if !d.Promote() {
			return nil
		}
		venue := "jupiter"
		if pv.Mode == policy.ModePaper {
			venue = "paper"
		}
		lamports := uint64(d.SizeSOL * 1e9)
		var expected, minOut *uint64
		if in.Quote != nil && in.Quote.InAmountLamports > 0 {
			// Scale the quote to the final size (it may have been halved).
			e := uint64(float64(in.Quote.OutAmount) * float64(lamports) / float64(in.Quote.InAmountLamports))
			m := e - e*uint64(pv.Params.SlippageBps)/10000
			expected, minOut = &e, &m
		}
		decimals := 6
		if tok != nil && tok.Decimals > 0 {
			decimals = tok.Decimals
		}
		if err := tx.QueryRow(ctx, `insert into orders (authorization_id, side, venue, mode, mint, decimals, amount_in, amount_in_sol, expected_out, min_out, slippage_bps, reason, request_id)
			values ($1, 'buy', $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) returning id::text`,
			out.AuthorizationID, venue, pv.Mode, subj.Mint, decimals, lamports, d.SizeSOL, expected, minOut, pv.Params.SlippageBps, reason, quoteRequestID(in.Quote)).Scan(&out.OrderID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update subjects set status = 'promoted', updated_at = now() where id = $1 and status not in ('position', 'exited')`, subj.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor) values ($1, (select status from subjects where id = $1), 'promoted', $2, $3)`,
			subj.ID, fmt.Sprintf("policy %s: %.4f SOL in %s mode", d.Version, d.SizeSOL, pv.Mode), actor)
		return err
	})
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"decision": d.Decision, "size_sol": d.SizeSOL, "mode": pv.Mode, "policy": d.Version, "manual": manual != nil,
		"subject": subj.Name, "mint": subj.Mint, "report_id": r.ID, "authorization_id": out.AuthorizationID, "reasons": d.Reasons, "actor": actorWord(manual)}
	var verb events.Verb
	switch {
	case d.Promote():
		verb = events.Promoted
	case d.Decision == DecisionPrompt:
		verb = events.Proposed
	}
	emit(ctx, pool, actorWord(manual), verb, "trading.authorized", "authorization", out.AuthorizationID, payload)
	if d.Decision == DecisionPrompt {
		raisePrompt(ctx, pool, out.AuthorizationID, r, subj, d, pv.Mode)
	}
	return out, nil
}

func actorWord(m *Manual) string {
	if m != nil {
		return "You"
	}
	return "Policy"
}

func quoteRequestID(q *policy.Quote) *string {
	if q == nil || q.RequestID == "" {
		return nil
	}
	return &q.RequestID
}

// Veto marks an authorization vetoed, cancels its queued buy and, when a
// position was already opened from it, queues a full exit. A veto is a row
// on the same authorization, never a deletion.
func Veto(ctx context.Context, pool *pgxpool.Pool, authorizationID, actor, reason string) (map[string]any, error) {
	res := map[string]any{"authorization_id": authorizationID, "cancelled_orders": 0, "exit_order_id": nil}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var subjectID, mode string
		if err := tx.QueryRow(ctx, `update authorizations set veto = true, veto_reason = $2, vetoed_at = now(), decision = 'veto'
			where id = $1 returning coalesce(subject_id::text, ''), coalesce(mode, 'paper')`, authorizationID, reason).Scan(&subjectID, &mode); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `update orders set status = 'cancelled', error = $2, updated_at = now() where authorization_id = $1 and side = 'buy' and status = 'queued'`, authorizationID, "veto: "+reason)
		if err != nil {
			return err
		}
		res["cancelled_orders"] = tag.RowsAffected()
		// A position opened from this authorization (its buy filled) exits.
		var posID, mint string
		var decimals int
		err = tx.QueryRow(ctx, `select p.id::text, p.mint, p.decimals from positions p
			where p.status in ('open', 'opening') and p.id in (select position_id from orders where authorization_id = $1 and side = 'buy' and status = 'filled') limit 1`, authorizationID).Scan(&posID, &mint, &decimals)
		if errors.Is(err, pgx.ErrNoRows) {
			if subjectID != "" {
				_, _ = tx.Exec(ctx, `update subjects set status = 'dropped', updated_at = now() where id = $1 and status = 'promoted'`, subjectID)
			}
			return nil
		}
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from orders where position_id = $1 and side = 'sell' and status in ('queued', 'claimed', 'submitted'))`, posID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return nil
		}
		venue := "jupiter"
		if mode == policy.ModePaper {
			venue = "paper"
		}
		var orderID string
		if err := tx.QueryRow(ctx, `insert into orders (authorization_id, position_id, side, venue, mode, mint, decimals, amount_in, sell_pct, slippage_bps, reason)
			values ($1, $2, 'sell', $3, $4, $5, $6, 0, 100, 300, 'veto') returning id::text`, authorizationID, posID, venue, mode, mint, decimals).Scan(&orderID); err != nil {
			return err
		}
		res["exit_order_id"] = orderID
		_, err = tx.Exec(ctx, `update positions set status = 'closing', exit_reason = 'veto', updated_at = now() where id = $1`, posID)
		return err
	})
	if err != nil {
		return nil, err
	}
	emit(ctx, pool, "You", events.Vetoed, "trading.vetoed", "authorization", authorizationID, map[string]any{"reason": reason, "actor": actor, "result": res})
	return res, nil
}
