// Package suggest turns a broken rule into a suggested change for a team's
// Squads. Mandate holds no key and is not a member, so it never builds,
// signs or sends a transaction for a Squads: it says what to change, why
// (the rule and the number read from Solana), the exact values to enter
// and the steps to take in the Squads app. A member proposes and approves
// it there.
//
// A suggestion is open until Solana shows the change, then done: for a
// sale, when the team's next check reads the rule back inside its limit
// (the breach closes); for the threshold, when the multisig's threshold
// reads at least the suggested one. A member may dismiss it.
package suggest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
)

const (
	// DefaultSlippageBps is the slippage a suggested sale allows (0.5%).
	DefaultSlippageBps = 50
	// DefaultMaxPerDay is used when max_proposals_per_day cannot be read.
	DefaultMaxPerDay = 2
	// USDCMint is what a sale is for when the plan names nothing else.
	USDCMint = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
	// Line is said wherever a suggestion is shown.
	Line = "Mandate suggests the change; a member proposes and approves it in Squads."
)

// SquadsURL is where a member opens the team in the Squads app.
func SquadsURL(multisig string) string { return "https://app.squads.so/squads/" + multisig + "/home" }

// Value is one value to enter in Squads: what the card shows, and the
// exact text to copy.
type Value struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Copy  string `json:"copy"`
}

// Card is a suggestion's stored values and steps.
type Card struct {
	Values  []Value  `json:"values"`
	Steps   []string `json:"steps"`
	Reading string   `json:"reading"`
	// After says where the rule ends up once the change is made.
	After  string `json:"after,omitempty"`
	Rule   string `json:"rule,omitempty"`
	RuleNo int    `json:"rule_number,omitempty"`
	// From and To are the threshold's "1 of 3" and target (threshold only).
	From string `json:"from,omitempty"`
	To   int    `json:"to,omitempty"`
	// Now and Target are the short figures before and after the change:
	// "1 of 2" and "2 of 3", or "100%" and "about 40%".
	Now    string `json:"now,omitempty"`
	Target string `json:"target,omitempty"`
	// Why is the investigation's own reasoning, with its sources and date.
	Why *Why `json:"why,omitempty"`
}

// Suggester is the configuration.
type Suggester struct {
	Store *store.Store
	Now   func() time.Time
}

func (s *Suggester) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Tick writes a suggestion for every ready plan and for every team whose
// threshold is below the standard, and closes the suggestions Solana now
// shows done. Errors on one item do not stop the others.
func (s *Suggester) Tick(ctx context.Context) error {
	var errs []error
	plans, err := station.ReadyToFile(ctx, s.Store, 0)
	if err != nil {
		errs = append(errs, err)
	}
	for _, rp := range plans {
		if _, err := s.Sell(ctx, rp); err != nil {
			errs = append(errs, fmt.Errorf("breach %d: %w", rp.BreachID, err))
		}
	}
	if err := s.thresholds(ctx); err != nil {
		errs = append(errs, err)
	}
	if err := s.Settle(ctx, 0); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// allowed says whether the team takes a new suggestion now: Controls may
// pause "propose", and max_proposals_per_day caps new ones.
func (s *Suggester) allowed(ctx context.Context, teamID int64) (bool, error) {
	if halted, _ := s.Store.Halted(ctx, teamID, "propose"); halted {
		return false, nil
	}
	max := DefaultMaxPerDay
	if _, _, err := s.Store.Setting(ctx, teamID, "max_proposals_per_day", &max); err != nil {
		max = DefaultMaxPerDay
	}
	var n int
	if err := s.Store.Pool.QueryRow(ctx, `select count(*) from mandate.proposal where team_id = $1 and status in ('open', 'done', 'dismissed')
		and created_at >= date_trunc('day', now() at time zone 'utc') at time zone 'utc'`, teamID).Scan(&n); err != nil {
		return false, err
	}
	return n < max, nil
}

func i64p(v int64) *int64 { return &v }

// Sell stores the suggested sale for one ready plan. It returns 0 when the
// team takes no suggestion now (the plan waits).
func (s *Suggester) Sell(ctx context.Context, rp station.ReadyPlan) (int64, error) {
	ok, err := s.allowed(ctx, rp.TeamID)
	if err != nil || !ok {
		return 0, err
	}
	tr, err := s.Store.TreasuryOf(ctx, rp.TeamID)
	if err != nil {
		return 0, err
	}
	line, err := s.Store.LineByID(ctx, rp.TeamID, rp.LineID)
	if err != nil {
		return 0, err
	}
	p := rp.Plan
	title, card := SellCard(p, tr, line)
	reason := strings.TrimSpace(p.Sentence)
	if run, err := s.Store.Run(ctx, rp.TeamID, rp.RunID); err == nil {
		head, body := memoText(run.Memo)
		at := run.CreatedAt
		if run.FinishedAt != nil {
			at = *run.FinishedAt
		}
		if w, err := s.WhyOf(ctx, rp.TeamID, strings.TrimSpace(head+" "+body), store.MemoFactIDs(run.Memo), at, "propose", fmt.Sprintf("run:%d", run.ID)); err == nil && w.Text != "" {
			card.Why = w
			reason = w.Text
		}
	}
	if reason == "" {
		reason = card.Reading
	}
	id, err := s.Store.InsertSuggestion(ctx, rp.TeamID, store.SuggestionIn{RunID: i64p(rp.RunID), PlanID: i64p(p.ID), BreachID: i64p(rp.BreachID),
		TreasuryID: tr.ID, Kind: "sell", Title: title, Reason: clip(reason, 600), Evidence: p.FactIDs, Card: card})
	if err != nil {
		return 0, err
	}
	if err := s.Store.SetBreachStation(ctx, rp.TeamID, rp.BreachID, "proposed", "done", ""); err != nil {
		return id, err
	}
	sentence := "Mandate suggests a change: " + title + "."
	_ = s.Store.AddDecision(ctx, rp.TeamID, store.DecisionIn{BreachID: i64p(rp.BreachID), RunID: i64p(rp.RunID), ProposalID: &id,
		Kind: "proposed", Sentence: sentence, Detail: map[string]any{"suggestion": id}})
	_, _ = s.Store.Emit(ctx, rp.TeamID, "suggestion", fmt.Sprintf("suggestion:%d", id), sentence)
	return id, nil
}

// SellCard is a sale's title and card: "Sell 1,234.5 SOL from Vault 1 for
// USDC", the values to enter and the steps in Squads.
func SellCard(p store.PlanRow, tr store.Treasury, line store.Line) (string, Card) {
	sell, buy := p.SellSymbol, p.BuySymbol
	if sell == "" {
		sell = "tokens"
	}
	buyMint := p.BuyMint
	if buy == "" || buyMint == "" {
		buy, buyMint = "USDC", USDCMint
	}
	vault := fmt.Sprintf("Vault %d", tr.VaultIndex+1)
	amount := FewTokens(p.SellAmount)
	title := clip(fmt.Sprintf("Sell %s %s from %s for %s", amount, sell, vault, buy), 200)
	if p.ExpectedOut > 0 {
		title = clip(fmt.Sprintf("Sell %s %s from %s for about %s %s", amount, sell, vault, FewTokens(p.ExpectedOut), buy), 200)
	}
	slip := float64(DefaultSlippageBps) / 100
	c := Card{Rule: line.Sentence, RuleNo: line.Number, Reading: readingOf(line)}
	if line.LastValue != nil {
		c.Now = reading.Value(*line.LastValue, line.Unit)
	}
	if p.ReadingAfter != nil {
		to, lim := reading.Value(*p.ReadingAfter, line.Unit), reading.Value(line.Threshold, line.Unit)
		c.Target = "about " + to
		if p.RestoresLine {
			c.After = fmt.Sprintf("Selling %s %s brings it to about %s, within your limit.", amount, sell, to)
		} else {
			c.After = fmt.Sprintf("Selling %s %s brings it to about %s, closer to your %s limit.", amount, sell, to, lim)
		}
	}
	c.Values = []Value{
		{Label: "Vault", Value: vault, Copy: tr.Vault},
		{Label: "Sell", Value: amount + " " + sell, Copy: plain(fewFloor(p.SellAmount))},
		{Label: "Token to sell", Value: sell, Copy: p.SellMint},
		{Label: "For", Value: buy, Copy: buyMint},
	}
	if p.ExpectedOut > 0 {
		min := math.Floor(p.ExpectedOut * (1 - slip/100))
		c.Values = append(c.Values, Value{Label: "Accept at least", Value: FewTokens(min) + " " + buy, Copy: plain(min)})
	}
	c.Values = append(c.Values, Value{Label: "Slippage", Value: reading.Value(slip, "percent"), Copy: plain(slip)})
	c.Steps = []string{
		"Open this team in Squads and sign in with a member's wallet.",
		fmt.Sprintf("Choose %s and start a swap.", vault),
		fmt.Sprintf("Sell %s %s for %s, with slippage at %s.", amount, sell, buy, reading.Value(slip, "percent")),
		"Create the proposal. The members approve it in Squads, and a member who can carry it out does so.",
	}
	return title, c
}

// readingOf is the rule's last reading as a sentence: "Read on 7 Dec 13:00
// UTC from Solana and CoinGecko: 62%. The rule allows at most 40%."
func readingOf(line store.Line) string {
	if line.LastValue == nil {
		return fmt.Sprintf("%s is broken.", reading.RuleName(line.Metric))
	}
	at := ""
	if line.LastCheckedAt != nil {
		at = " on " + reading.When(*line.LastCheckedAt) + " UTC"
	}
	return fmt.Sprintf("Read%s from %s: %s. The rule allows %s %s.", at, reading.ReadFrom(line.Metric),
		reading.Value(*line.LastValue, line.Unit), allows(line.Op), reading.Value(line.Threshold, line.Unit))
}

func allows(op string) string {
	switch op {
	case "lte":
		return "at most"
	case "lt":
		return "under"
	case "gte":
		return "at least"
	case "gt":
		return "over"
	}
	return "exactly"
}

// thresholds suggests raising a team's threshold when one signature is
// enough to move the treasury: the standard asks never 1 of N.
func (s *Suggester) thresholds(ctx context.Context) error {
	rows, err := s.Store.Pool.Query(ctx, `select t.id from mandate.team t where t.status = 'active'`)
	if err != nil {
		return err
	}
	var teams []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			teams = append(teams, id)
		}
	}
	rows.Close()
	var errs []error
	for _, id := range teams {
		if _, err := s.Threshold(ctx, id); err != nil {
			errs = append(errs, fmt.Errorf("team %d: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// Threshold stores a threshold suggestion for one team when its threshold
// is below the standard and none is open (or was dismissed for the same
// reading). It returns 0 when there is nothing to suggest.
func (s *Suggester) Threshold(ctx context.Context, teamID int64) (int64, error) {
	tr, err := s.Store.TreasuryOf(ctx, teamID)
	if errors.Is(err, store.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	title, card, ok := ThresholdCard(tr)
	if !ok {
		return 0, nil
	}
	// Only the closer look's own decision suggests it: it read the team's
	// signers, waiting time and activity and proposed the change for this
	// same reading. Watch or decline suggests nothing.
	v, err := s.Store.LatestSignersVerdict(ctx, teamID)
	if errors.Is(err, store.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if v.Decision != "propose" || v.From != card.From {
		return 0, nil
	}
	if done, err := s.Store.ThresholdSuggested(ctx, teamID, card.From); err != nil || done {
		return 0, err
	}
	w, err := s.WhyOf(ctx, teamID, v.Why, v.FactIDs, v.At, v.Decision, fmt.Sprintf("review:%d", v.ReviewID))
	if err != nil {
		return 0, err
	}
	card.Why = w
	if ok, err := s.allowed(ctx, teamID); err != nil || !ok {
		return 0, err
	}
	reason := card.Reading
	if w.Text != "" {
		reason = clip(w.Text, 600)
	}
	id, err := s.Store.InsertSuggestion(ctx, teamID, store.SuggestionIn{TreasuryID: tr.ID, Kind: "threshold", Title: title,
		Reason: reason, Card: card})
	if err != nil {
		return 0, err
	}
	_, _ = s.Store.Emit(ctx, teamID, "suggestion", fmt.Sprintf("suggestion:%d", id), "Mandate suggests a change: "+title+".")
	return id, nil
}

// ThresholdCard is the threshold suggestion for a treasury as last read,
// ok false when its threshold already meets the standard (never 1 of N).
// With only 2 signers, 2 of 2 would leave no signer to spare, so the card
// first adds a third signer, as the check-up says.
func ThresholdCard(tr store.Treasury) (string, Card, bool) {
	voters := tr.Signers()
	if tr.Status != "ok" || tr.Threshold != 1 || voters < 2 {
		return "", Card{}, false
	}
	to, of := 2, voters
	if of < 3 {
		of = 3
	}
	from := fmt.Sprintf("%d of %d", tr.Threshold, voters)
	at := ""
	if tr.ReadAt != nil {
		at = " on " + tr.ReadAt.UTC().Format("2 Jan, 15:04") + " UTC"
	}
	c := Card{From: from, To: to, Now: from, Target: fmt.Sprintf("%d of %d", to, of), After: fmt.Sprintf("Then %d of %d must approve, as the standard asks.", to, of),
		Reading: fmt.Sprintf("Read from Solana%s: %s signers must approve, so one signer alone can move the treasury. The Solana security standard never lets one signer move money alone.",
			at, from)}
	title := fmt.Sprintf("Raise the threshold to %d of %d", to, of)
	c.Steps = []string{"Open this team in Squads and sign in with a member's wallet."}
	if of > voters {
		title = fmt.Sprintf("Add a signer, then raise the threshold to %d of %d", to, of)
		c.Values = append(c.Values, Value{Label: "Signers", Value: fmt.Sprint(of), Copy: fmt.Sprint(of)})
		c.Steps = append(c.Steps,
			"Open Settings and add a member who can vote: a different person, with their own wallet.",
			"Create that proposal; the members approve it and a member who can carry it out does so.")
	}
	c.Values = append(c.Values, Value{Label: "Threshold", Value: fmt.Sprintf("%d of %d", to, of), Copy: fmt.Sprint(to)})
	c.Steps = append(c.Steps,
		"Open Settings and choose to change the threshold.",
		fmt.Sprintf("Enter %d.", to),
		"Create the proposal. The members approve it in Squads, and a member who can carry it out does so.")
	return title, c, true
}

// Settle marks done every open suggestion Solana now shows carried out:
// a sale whose breach closed (the rule reads inside its limit again), a
// threshold the multisig now meets. teamID 0 settles every team's.
func (s *Suggester) Settle(ctx context.Context, teamID int64) error {
	open, err := s.Store.OpenSuggestions(ctx, teamID)
	if err != nil {
		return err
	}
	var errs []error
	for _, g := range open {
		done := false
		switch g.Kind {
		case "threshold":
			tr, err := s.Store.TreasuryOf(ctx, g.TeamID)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			_, _, still := ThresholdCard(tr)
			done = !still && tr.Status == "ok"
		default:
			if g.BreachID == nil {
				continue
			}
			b, err := s.Store.Breach(ctx, g.TeamID, *g.BreachID)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			done = b.ClosedAt != nil
		}
		if !done {
			continue
		}
		if err := s.Store.EndSuggestion(ctx, g.TeamID, g.ID, "done", "", s.now()); err != nil && !errors.Is(err, store.ErrNotOpen) {
			errs = append(errs, err)
			continue
		}
		_, _ = s.Store.Emit(ctx, g.TeamID, "suggestion", fmt.Sprintf("suggestion:%d", g.ID), "Solana shows the change: "+g.Title+". The suggestion is done.")
	}
	return errors.Join(errs...)
}

// Dismiss ends an open suggestion for a member.
func (s *Suggester) Dismiss(ctx context.Context, teamID, id int64, by string) error {
	g, err := s.Store.Suggestion(ctx, teamID, id)
	if err != nil {
		return err
	}
	if err := s.Store.EndSuggestion(ctx, teamID, id, "dismissed", by, s.now()); err != nil {
		return err
	}
	_, _ = s.Store.Emit(ctx, teamID, "suggestion", fmt.Sprintf("suggestion:%d", id), "A member dismissed the suggestion: "+g.Title+".")
	return nil
}

// FewTokens writes a whole-token amount for a title: whole from 1,000 up,
// else up to two decimals, rounded down (an amount is never overstated).
func FewTokens(v float64) string {
	if v >= 1000 {
		return guard.FormatAmount(uint64(math.Floor(v)), 0)
	}
	return guard.FormatAmount(uint64(math.Floor(v*100)), 2)
}

// fewFloor is the amount FewTokens writes, as a number.
func fewFloor(v float64) float64 {
	if v >= 1000 {
		return math.Floor(v)
	}
	return math.Floor(v*100) / 100
}

// SwapTitle is "Sell 3,790,000 ORBT for at least 153,960 USDC", or "Sell
// 3,790,000 ORBT for USDC" with no minimum.
func SwapTitle(sellAmount float64, sellSym, buySym string, minReceived *float64) string {
	if sellSym == "" {
		sellSym = "tokens"
	}
	if buySym == "" {
		buySym = "USDC"
	}
	sell := FewTokens(sellAmount)
	if minReceived == nil {
		return clip(fmt.Sprintf("Sell %s %s for %s", sell, sellSym, buySym), 200)
	}
	return clip(fmt.Sprintf("Sell %s %s for at least %s %s", sell, sellSym, FewTokens(*minReceived), buySym), 200)
}

// plain is a number to paste: no grouping, at most 6 decimals, rounded
// down.
func plain(v float64) string {
	s := fmt.Sprintf("%.6f", math.Floor(v*1e6)/1e6)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" {
		return "0"
	}
	return s
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}
