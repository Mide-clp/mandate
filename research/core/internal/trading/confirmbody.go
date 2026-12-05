package trading

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/confirm"
)

// The confirm dialogs for halt, budget and live: GET /api/confirm/{action}
// in core/internal/api serves these bodies, in the same shape as the stop
// and resume ones (kind, title, back_out, confirm, body plus the sentence
// inputs), and adds confirm_token and confirm_expires_at for the commit.

// Query is the query string GET /api/confirm/budget takes for these caps.
func (c Caps) Query() string {
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	v := url.Values{}
	v.Set("max_position_sol", f(c.MaxPositionSOL))
	v.Set("max_exposure_sol", f(c.MaxExposureSOL))
	v.Set("daily_loss_sol", f(c.DailyLossSOL))
	return "?" + v.Encode()
}

func sol(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + " SOL" }

func issue(out map[string]any, store *confirm.Store, action, binding string) {
	out["confirm_token"], out["confirm_expires_at"] = nil, nil
	if store == nil {
		return
	}
	tok, exp := store.Issue(action, binding)
	out["confirm_token"], out["confirm_expires_at"] = tok, exp.UTC().Format(time.RFC3339)
	out["confirm_header"] = confirm.Header
}

// ConfirmHalt is the halt dialog: what a trading halt blocks and what it
// leaves running.
func ConfirmHalt(ctx context.Context, pool *pgxpool.Pool, store *confirm.Store) (map[string]any, error) {
	pv, err := ActivePolicy(ctx, pool)
	if err != nil {
		return nil, err
	}
	h, err := ReadHalt(ctx, pool)
	if err != nil {
		return nil, err
	}
	var open, buys, sells int
	var exposure, pending float64
	if err := pool.QueryRow(ctx, `select count(*), coalesce(sum(cost_sol), 0)::float8 from positions where mode = $1 and status <> 'closed'`, pv.Mode).Scan(&open, &exposure); err != nil {
		return nil, err
	}
	if err := pool.QueryRow(ctx, `select count(*) filter (where side = 'buy'), count(*) filter (where side = 'sell'),
		coalesce(sum(amount_in_sol) filter (where side = 'buy'), 0)::float8 from orders where status = 'queued'`).Scan(&buys, &sells, &pending); err != nil {
		return nil, err
	}
	out := map[string]any{
		"action": confirm.Halt, "mode": pv.Mode, "policy_version": pv.Version,
		"trading_halt": h.TradingHalt, "kill_switch": h.KillSwitch, "halted": h.On(),
		"open_positions": open, "exposure_sol": exposure, "queued_buys": buys, "queued_buys_sol": pending, "queued_sells": sells,
		"kind": "HALT TRADING", "title": "Halt trading now?", "back_out": "Keep trading", "confirm": "Halt trading",
	}
	body := fmt.Sprintf("No new position opens while the halt is on: %d queued buy(s) worth %s will be blocked and the policy says no to every new report. "+
		"The %d open %s position(s) (%s at cost) keep their stops and take profits, and %d queued sell(s) still go through.",
		buys, sol(pending), open, pv.Mode, sol(exposure), sells)
	if h.On() {
		body = "Trading is already halted (" + h.Reason() + "). " + body
	}
	out["body"] = body
	issue(out, store, confirm.Halt, "")
	return out, nil
}

// ConfirmBudget is the budget dialog: the active caps against the proposed
// ones (query parameters max_position_sol, max_exposure_sol and
// daily_loss_sol; a missing one keeps the active value), naming the ones
// that rise. The token is bound to the exact proposed caps.
func ConfirmBudget(ctx context.Context, pool *pgxpool.Pool, store *confirm.Store, q url.Values) (map[string]any, error) {
	pv, err := ActivePolicy(ctx, pool)
	if err != nil {
		return nil, err
	}
	cur := CapsOf(pv.Params)
	next := cur
	for key, dst := range map[string]*float64{"max_position_sol": &next.MaxPositionSOL, "max_exposure_sol": &next.MaxExposureSOL, "daily_loss_sol": &next.DailyLossSOL} {
		if raw := q.Get(key); raw != "" {
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || v <= 0 {
				return nil, fmt.Errorf("%w: %s must be a positive number", ErrBadConfirm, key)
			}
			*dst = v
		}
	}
	raised := cur.Raised(next)
	out := map[string]any{
		"action": confirm.Budget, "mode": pv.Mode, "policy_version": pv.Version, "policy_version_id": pv.ID,
		"current": cur, "proposed": next, "raised": raised,
		"kind": "RAISE TRADING BUDGET", "title": "Raise the trading budget?", "back_out": "Keep the current caps", "confirm": "Raise the caps",
	}
	if len(raised) == 0 {
		out["body"] = "None of the caps rises, so this change needs no confirm."
		out["confirm_token"], out["confirm_expires_at"] = nil, nil
		return out, nil
	}
	var parts []string
	for _, k := range raised {
		switch k {
		case "max_position_sol":
			parts = append(parts, fmt.Sprintf("the largest position from %s to %s", sol(cur.MaxPositionSOL), sol(next.MaxPositionSOL)))
		case "max_exposure_sol":
			parts = append(parts, fmt.Sprintf("the total exposure from %s to %s", sol(cur.MaxExposureSOL), sol(next.MaxExposureSOL)))
		case "daily_loss_sol":
			parts = append(parts, fmt.Sprintf("the daily loss limit from %s to %s", sol(cur.DailyLossSOL), sol(next.DailyLossSOL)))
		}
	}
	out["body"] = fmt.Sprintf("This raises %s. It becomes a new policy version in paper mode; the paper gate starts again before it can go live.",
		strings.Join(parts, ", "))
	issue(out, store, confirm.Budget, next.Binding())
	return out, nil
}

// ConfirmLive is the live dialog: the paper gate report for the active
// version. A token is issued only when the gate has passed and the version
// is in paper; it is bound to that version.
func ConfirmLive(ctx context.Context, pool *pgxpool.Pool, store *confirm.Store) (map[string]any, error) {
	report, pv, err := PaperGate(ctx, pool)
	if err != nil {
		return nil, err
	}
	caps := CapsOf(pv.Params)
	out := map[string]any{
		"action": confirm.Live, "mode": pv.Mode, "policy_version": pv.Version, "policy_version_id": pv.ID,
		"gate": report, "passed": report.Passed, "caps": caps,
		"kind": "GO LIVE", "title": "Trade real money?", "back_out": "Stay in paper", "confirm": "Go live",
	}
	if !report.Passed {
		out["body"] = "The paper gate has not passed, so this version cannot go live: " + strings.Join(report.Reasons, "; ") + "."
		out["confirm_token"], out["confirm_expires_at"] = nil, nil
		return out, nil
	}
	out["body"] = fmt.Sprintf("Policy %s will buy and sell with real SOL from the hot wallet, up to %s a position, %s in total and %s of loss a day. "+
		"Losses are real and trades cannot be undone. Fund the wallet with the exposure cap only.",
		pv.Version, sol(caps.MaxPositionSOL), sol(caps.MaxExposureSOL), sol(caps.DailyLossSOL))
	issue(out, store, confirm.Live, pv.ID)
	return out, nil
}

// ErrBadConfirm marks a confirm request with bad inputs.
var ErrBadConfirm = errors.New("bad confirm request")
