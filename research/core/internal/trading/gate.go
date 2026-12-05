package trading

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Paper gate thresholds: what paper trading must show before live mode.
const (
	PaperDays            = 14
	PaperAuthorizations  = 30
	PaperReconcileShare  = 0.8
	PaperReconcileWindow = 2 // times the modelled slippage
)

// GateCounts are the facts the paper gate is judged on, read from the book.
type GateCounts struct {
	Version          string    `json:"version"`
	PolicyVersionID  string    `json:"policy_version_id"`
	Mode             string    `json:"mode"`
	ActivatedAt      time.Time `json:"activated_at"`
	Now              time.Time `json:"now"`
	Authorizations   int       `json:"authorizations"`
	PaperFills       int       `json:"paper_fills"`
	Reconciled       int       `json:"reconciled"`
	ReconciledWithin int       `json:"reconciled_within"`
	TrailingStops    int       `json:"trailing_stop_exits"`
	TakeProfits      int       `json:"take_profit_exits"`
	OrdersOverCap    int       `json:"orders_over_cap"`
	SizesOverCap     int       `json:"authorizations_over_cap"`
}

// GateReport is the evaluation recorded on the row when live is accepted.
type GateReport struct {
	GateCounts
	DaysInPaper            float64  `json:"days_in_paper"`
	DaysRequired           int      `json:"days_required"`
	AuthorizationsRequired int      `json:"authorizations_required"`
	ReconcileShare         float64  `json:"reconcile_share"`
	ReconcileRequired      float64  `json:"reconcile_required"`
	Reconciliation         string   `json:"reconciliation"`
	ExitCriteria           string   `json:"exit_criteria"`
	Passed                 bool     `json:"passed"`
	Reasons                []string `json:"reasons"`
}

// EvaluatePaperGate is the rule, pure over the counts: at least 14 days in
// paper and at least 30 authorizations (whichever is later, so both), 80
// percent of reconciled paper fills within twice the modelled slippage, one
// trailing-stop and one take-profit exit from the risk loop, and no order or
// authorization over the position cap.
func EvaluatePaperGate(c GateCounts) GateReport {
	r := GateReport{GateCounts: c, DaysRequired: PaperDays, AuthorizationsRequired: PaperAuthorizations, ReconcileRequired: PaperReconcileShare}
	r.DaysInPaper = c.Now.Sub(c.ActivatedAt).Hours() / 24
	if c.Reconciled > 0 {
		r.ReconcileShare = float64(c.ReconciledWithin) / float64(c.Reconciled)
	}
	fail := func(f string, a ...any) { r.Reasons = append(r.Reasons, fmt.Sprintf(f, a...)) }
	if c.Mode != "paper" {
		fail("version is already in %s mode", c.Mode)
	}
	if r.DaysInPaper < PaperDays {
		fail("%.1f days in paper, need %d", r.DaysInPaper, PaperDays)
	}
	if c.Authorizations < PaperAuthorizations {
		fail("%d authorizations, need %d", c.Authorizations, PaperAuthorizations)
	}
	if c.Reconciled == 0 {
		fail("no paper fill has been reconciled against a later live quote yet")
	} else if r.ReconcileShare < PaperReconcileShare {
		fail("%.0f%% of %d reconciled paper fills within twice the modelled slippage, need %.0f%%", r.ReconcileShare*100, c.Reconciled, PaperReconcileShare*100)
	}
	r.Reconciliation = fmt.Sprintf("%d paper fills, %d reconciled, %d within %dx modelled slippage (%.0f%%)", c.PaperFills, c.Reconciled, c.ReconciledWithin, PaperReconcileWindow, r.ReconcileShare*100)
	if c.TrailingStops < 1 {
		fail("the risk loop has not produced a trailing-stop exit")
	}
	if c.TakeProfits < 1 {
		fail("the risk loop has not produced a take-profit exit")
	}
	r.ExitCriteria = fmt.Sprintf("%d trailing-stop and %d take-profit exits", c.TrailingStops, c.TakeProfits)
	if c.OrdersOverCap > 0 || c.SizesOverCap > 0 {
		fail("%d orders and %d authorizations escaped the position cap", c.OrdersOverCap, c.SizesOverCap)
	}
	r.Passed = len(r.Reasons) == 0
	return r
}

// gateCounts reads the facts for the active version from the book.
func gateCounts(ctx context.Context, pool *pgxpool.Pool, pv *PolicyRow) (GateCounts, error) {
	c := GateCounts{Version: pv.Version, PolicyVersionID: pv.ID, Mode: pv.Mode, ActivatedAt: pv.ActivatedAt, Now: time.Now().UTC()}
	q := func(dst *int, sql string, args ...any) error { return pool.QueryRow(ctx, sql, args...).Scan(dst) }
	if err := q(&c.Authorizations, `select count(*) from authorizations where policy_version_id = $1`, pv.ID); err != nil {
		return c, err
	}
	if err := q(&c.PaperFills, `select count(*) from fills where mode = 'paper' and filled_at >= $1`, pv.ActivatedAt); err != nil {
		return c, err
	}
	if err := q(&c.Reconciled, `select count(*) from fills where mode = 'paper' and filled_at >= $1 and reconciled_at is not null`, pv.ActivatedAt); err != nil {
		return c, err
	}
	if err := q(&c.ReconciledWithin, `select count(*) from fills where mode = 'paper' and filled_at >= $1 and reconciled_within`, pv.ActivatedAt); err != nil {
		return c, err
	}
	if err := q(&c.TrailingStops, `select count(*) from risk_events where kind = 'trailing_stop' and ts >= $1`, pv.ActivatedAt); err != nil {
		return c, err
	}
	if err := q(&c.TakeProfits, `select count(*) from risk_events where kind = 'take_profit' and ts >= $1`, pv.ActivatedAt); err != nil {
		return c, err
	}
	if err := q(&c.OrdersOverCap, `select count(*) from orders where side = 'buy' and created_at >= $1 and amount_in_sol > $2`, pv.ActivatedAt, pv.Params.MaxPositionSOL); err != nil {
		return c, err
	}
	if err := q(&c.SizesOverCap, `select count(*) from authorizations where policy_version_id = $1 and decision = 'promote' and size_sol > $2`, pv.ID, pv.Params.MaxPositionSOL); err != nil {
		return c, err
	}
	return c, nil
}

// PaperGate evaluates the active version.
func PaperGate(ctx context.Context, pool *pgxpool.Pool) (*GateReport, *PolicyRow, error) {
	pv, err := ActivePolicy(ctx, pool)
	if err != nil {
		return nil, nil, err
	}
	c, err := gateCounts(ctx, pool, pv)
	if err != nil {
		return nil, pv, err
	}
	r := EvaluatePaperGate(c)
	return &r, pv, nil
}

// SetMode moves the active version to paper (always allowed) or live (only
// past the paper gate). The gate report is recorded on the row either way.
func SetMode(ctx context.Context, pool *pgxpool.Pool, mode, actor, note string) (*PolicyRow, *GateReport, error) {
	report, pv, err := PaperGate(ctx, pool)
	if err != nil {
		return nil, nil, err
	}
	switch mode {
	case "paper":
		if _, err := pool.Exec(ctx, `update policy_versions set mode = 'paper', note = coalesce(nullif($2, ''), note) where id = $1`, pv.ID, note); err != nil {
			return nil, report, err
		}
		emit(ctx, pool, actor, events.Stopped, "trading.mode", "policy_version", pv.ID, map[string]any{"mode": "paper", "note": note, "actor": actor})
	case "live":
		if !report.Passed {
			return pv, report, fmt.Errorf("paper gate not passed: %v", report.Reasons)
		}
		b := mustJSON(report)
		if _, err := pool.Exec(ctx, `update policy_versions set mode = 'live', live_since = now(), paper_gate = $2, note = coalesce(nullif($3, ''), note) where id = $1 and mode = 'paper'`, pv.ID, b, note); err != nil {
			return nil, report, err
		}
		emit(ctx, pool, actor, events.Resumed, "trading.mode", "policy_version", pv.ID, map[string]any{"mode": "live", "note": note, "actor": actor, "gate": report})
	default:
		return nil, nil, fmt.Errorf("mode must be paper or live, got %q", mode)
	}
	pv, err = scanPolicy(pool.QueryRow(ctx, selectPolicy+` where id = $1`, pv.ID))
	return pv, report, err
}
