// Package standing is the agent's standing work for each team, beside the
// hourly check: the vault review on a cadence and on wake events, a
// drafted policy and the practice cases scoreboard. Code builds
// what the AI reads and checks what it answers; the worker does the
// reading. Every row and query carries the team's id.
package standing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/budgetsteps"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/review"
	"github.com/mide-clp/mandate/internal/store"
)

// Errors a caller turns into sentences.
var (
	ErrNoVault = errors.New("the treasury has not been read yet, so there is nothing to review")
	ErrBusy    = errors.New("one is already waiting or running for this team")
	ErrNoAI    = errors.New("there is no AI key, so Mandate cannot answer")
	ErrHalted  = errors.New("halted")
)

// Service runs the standing work.
type Service struct {
	Store *store.Store
	CG    *cg.Client
	// AIOn reports whether the AI key is set (read at each use).
	AIOn func() bool
	Now  func() time.Time
	// ReviewEvery is the scheduled review interval (default from
	// MANDATE_REVIEW_HOURS, else 24 hours).
	ReviewEvery time.Duration
	// MovePct is the price move that wakes a review, in percent.
	MovePct float64
	// AgentVersion names the agent in case runs.
	AgentVersion string
	// ReadTeam reads the team's waiting time and recent activity from
	// Solana for a queued review (nil leaves them out).
	ReadTeam func(ctx context.Context, multisig string) (TeamRead, error)
	// Research is what Mandate's research says of a coin (nil: nothing).
	Research func(ctx context.Context, mint string) (holdings.ConditionsSum, bool)
	// OnSigners runs when a finished review answered on the signers, so the
	// suggestion follows its decision.
	OnSigners func(ctx context.Context, teamID int64)
	// OnPropose runs when a finished review proposes a change for a
	// holding, so the sale investigation may look again.
	OnPropose func(ctx context.Context, teamID, reviewID int64, mint string)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) aiOn() bool { return s.AIOn != nil && s.AIOn() }

func (s *Service) every() time.Duration {
	if s.ReviewEvery > 0 {
		return s.ReviewEvery
	}
	return review.ReviewInterval(os.Getenv(review.EnvReviewHours))
}

func (s *Service) movePct() float64 {
	if s.MovePct > 0 {
		return s.MovePct
	}
	return review.MovePct(os.Getenv(review.EnvMovePct))
}

// Step is the team's spending step today.
func (s *Service) Step(ctx context.Context, teamID int64) (budgetsteps.Step, budgetsteps.Limits, error) {
	var daily float64
	if _, _, err := s.Store.Setting(ctx, teamID, "daily_ai_usd", &daily); err != nil {
		return budgetsteps.Off, budgetsteps.Limits{}, err
	}
	l := budgetsteps.Limits{DailyUSD: daily}.Normalised()
	spent, err := s.Store.AISpentToday(ctx, teamID)
	if err != nil {
		return budgetsteps.Off, l, err
	}
	return budgetsteps.StepOf(spent, l), l, nil
}

// state is what the digest and the wake marks are built from.
type state struct {
	in       measures.Inputs
	checkID  int64
	snap     store.SnapshotView
	policy   *store.Policy
	stable   map[string]bool
	readings map[int64]store.ReadingRow
}

func (s *Service) load(ctx context.Context, teamID int64) (*state, error) {
	st := &state{stable: map[string]bool{}}
	snap, err := s.Store.LatestSnapshot(ctx, teamID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNoVault
	}
	if err != nil {
		return nil, err
	}
	st.snap = snap
	st.checkID, err = s.Store.LatestInputs(ctx, teamID, &st.in)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNoVault
	}
	if err != nil {
		return nil, err
	}
	stables := st.in.StableMints
	if p, err := s.Store.ActivePolicy(ctx, teamID); err == nil {
		st.policy = &p
		stables = p.StableMints
		if st.readings, err = s.Store.LatestReadings(ctx, teamID, p.ID); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if len(stables) == 0 {
		stables = check.DefaultStables
	}
	for _, m := range stables {
		st.stable[m] = true
	}
	return st, nil
}

// largestPool is the deepest pool of a mint.
func largestPool(in measures.Inputs, mint string) *measures.Pool {
	var best *measures.Pool
	for i := range in.Pools {
		p := &in.Pools[i]
		if p.Mint == mint && (best == nil || p.ReserveUSD > best.ReserveUSD) {
			best = p
		}
	}
	return best
}

func toFact(f store.ToolFact) *review.Fact {
	return &review.Fact{ID: f.ID, Name: f.Name, Label: f.Label, Subject: f.Subject, Value: f.Value, TextValue: f.TextValue,
		Unit: f.Unit, Display: f.Display, AsOf: f.AsOf}
}

// change returns the derived fact for a price change over days, from the
// stored ends of the history, or 0 when the ends are not stored facts.
func (s *Service) change(ctx context.Context, sc store.Scope, in measures.Inputs, mint, symbol string, days int) (int64, error) {
	pts := append([]measures.PricePoint{}, in.History[mint]...)
	if len(pts) < 2 {
		return 0, nil
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].At.Before(pts[j].At) })
	last := pts[len(pts)-1]
	var first *measures.PricePoint
	cut := last.At.AddDate(0, 0, -days)
	for i := range pts {
		if !pts[i].At.Before(cut.Add(-36*time.Hour)) && !pts[i].At.After(cut.Add(36*time.Hour)) && pts[i].FactID != 0 {
			first = &pts[i]
			break
		}
	}
	if first == nil || last.FactID == 0 || first.PriceUSD <= 0 {
		return 0, nil
	}
	v := last.PriceUSD/first.PriceUSD - 1
	return s.Store.AddDerived(ctx, sc, store.Derived{Name: fmt.Sprintf("price_change_%dd", days), Label: fmt.Sprintf("%s %d-day change", symbol, days),
		Subject: mint, SubjectLabel: symbol, Unit: "share", Value: &v, Formula: "price now ÷ price then − 1",
		Worked:  fmt.Sprintf("%s ÷ %s − 1", reading.Price(last.PriceUSD), reading.Price(first.PriceUSD)),
		Parents: []int64{last.FactID, first.FactID}, At: last.At})
}

// Digest builds what the reviewer (or drafter) reads from the latest
// check, and the current marks a later wake compares against.
func (s *Service) Digest(ctx context.Context, teamID int64, step budgetsteps.Step, wake *review.Wake) (review.Digest, review.Marks, error) {
	st, err := s.load(ctx, teamID)
	if err != nil {
		return review.Digest{}, review.Marks{}, err
	}
	sc := store.Scope{TeamID: teamID, CheckID: st.checkID}
	amounts, err := s.Store.HoldingFactIDs(ctx, teamID, st.snap.ID)
	if err != nil {
		return review.Digest{}, review.Marks{}, err
	}
	type ids struct{ amount, a, b, value, share, ch30, depth, vol int64 }
	per := map[string]*ids{}
	var all []int64
	add := func(id int64) {
		if id != 0 {
			all = append(all, id)
		}
	}
	var totalID int64
	if st.snap.TotalFactID != nil {
		totalID = *st.snap.TotalFactID
		add(totalID)
	}
	for _, h := range st.snap.Holdings {
		x := &ids{amount: amounts[h.Mint]}
		if h.PriceAFact != nil {
			x.a = *h.PriceAFact
		}
		if h.PriceBFact != nil {
			x.b = *h.PriceBFact
		}
		if h.ValueFact != nil {
			x.value = *h.ValueFact
		}
		if h.Share != nil && x.value != 0 && totalID != 0 {
			v := *h.Share
			x.share, err = s.Store.AddDerived(ctx, sc, store.Derived{Name: "share", Label: h.Symbol + " share of the vault", Subject: h.Mint,
				SubjectLabel: h.Symbol, Unit: "share", Value: &v, Formula: "holding value ÷ treasury", Parents: []int64{x.value, totalID}, At: st.snap.TakenAt})
			if err != nil {
				return review.Digest{}, review.Marks{}, err
			}
		}
		if !h.Stable {
			if x.ch30, err = s.change(ctx, sc, st.in, h.Mint, h.Symbol, 30); err != nil {
				return review.Digest{}, review.Marks{}, err
			}
		}
		if p := largestPool(st.in, h.Mint); p != nil && len(p.FactIDs) >= 2 {
			x.depth, x.vol = p.FactIDs[0], p.FactIDs[1]
		}
		per[h.Mint] = x
		for _, id := range []int64{x.amount, x.a, x.b, x.value, x.share, x.ch30, x.depth, x.vol} {
			add(id)
		}
	}
	if st.policy != nil {
		for _, l := range st.policy.Lines {
			if rd, ok := st.readings[l.ID]; ok && len(rd.FactIDs) > 0 {
				add(rd.FactIDs[0])
			}
		}
	}
	facts, err := s.Store.ToolFacts(ctx, teamID, all)
	if err != nil {
		return review.Digest{}, review.Marks{}, err
	}
	get := func(id int64) *review.Fact {
		if f, ok := facts[id]; ok {
			return toFact(f)
		}
		return nil
	}
	in := review.Inputs{At: st.snap.TakenAt, VaultTotal: get(totalID), Step: step, Wake: wake}
	marks := review.Marks{}
	for _, h := range st.snap.Holdings {
		x := per[h.Mint]
		amt := get(x.amount)
		if amt == nil {
			v := h.Amount
			amt = &review.Fact{Name: "balance", Label: h.Symbol + " balance", Subject: h.Mint, Value: &v, Unit: "tokens",
				Display: reading.Display(h.Amount, "tokens"), AsOf: st.snap.TakenAt}
		}
		in.Holdings = append(in.Holdings, review.Holding{Mint: h.Mint, Symbol: h.Symbol, Stable: h.Stable || st.stable[h.Mint], Amount: *amt,
			PriceA: get(x.a), PriceB: get(x.b), Value: get(x.value), Share: get(x.share), Change30d: get(x.ch30),
			PoolDepth: get(x.depth), Volume24h: get(x.vol), Flag: h.Flag})
		hm := review.HoldingMark{Mint: h.Mint, Symbol: h.Symbol, PriceUSD: h.PriceUSD}
		if p := largestPool(st.in, h.Mint); p != nil {
			d := p.ReserveUSD
			hm.PoolDepthUSD = &d
		}
		for _, sr := range st.in.Safety {
			if sr.Mint == h.Mint {
				hm.MintAuthority, hm.FreezeAuthority = authMark(sr.MintAuthority), authMark(sr.FreezeAuthority)
			}
		}
		marks.Holdings = append(marks.Holdings, hm)
	}
	if st.policy != nil {
		for _, l := range st.policy.Lines {
			var rf *review.Fact
			if rd, ok := st.readings[l.ID]; ok && len(rd.FactIDs) > 0 {
				rf = get(rd.FactIDs[0])
			}
			sentence := l.Sentence
			if sentence == "" {
				sentence = reading.Clause(l.Metric, l.Op, l.Threshold, l.Unit)
			}
			in.Lines = append(in.Lines, review.Line{Number: l.Number, Sentence: sentence, State: l.State, Reading: rf, TripCount: l.TripCount,
				Threshold: l.Threshold, Unit: l.Unit})
			marks.Lines = append(marks.Lines, review.LineMark{Number: l.Number, State: l.State, Sentence: sentence})
		}
	}
	if marks.Executed, err = s.Store.ExecutedProposals(ctx, teamID, nil); err != nil {
		return review.Digest{}, review.Marks{}, err
	}
	marks.Signers = s.signersMark(ctx, teamID)
	return review.BuildDigest(in), marks, nil
}

// authMark maps a safety state to a wake mark: none → "", live → "live",
// unknown → not read.
func authMark(state string) *string {
	switch state {
	case "none":
		e := ""
		return &e
	case "live":
		l := "live"
		return &l
	}
	return nil
}

func markRows(m review.Marks) []store.WakeMarkRow {
	var out []store.WakeMarkRow
	for _, h := range m.Holdings {
		auth := "mint=" + markWord(h.MintAuthority) + ";freeze=" + markWord(h.FreezeAuthority)
		out = append(out, store.WakeMarkRow{Mint: h.Mint, Price: h.PriceUSD, Depth: h.PoolDepthUSD, Authority: &auth})
	}
	return out
}

func markWord(p *string) string {
	switch {
	case p == nil:
		return "unknown"
	case *p == "":
		return "none"
	}
	return "live"
}

func parseAuth(raw *string) (mint, freeze *string) {
	if raw == nil {
		return nil, nil
	}
	for _, part := range strings.Split(*raw, ";") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "mint":
			mint = authMark(v)
		case "freeze":
			freeze = authMark(v)
		}
	}
	return
}

// lastMarks reads the marks of the last review: holdings from wake_mark,
// clause states from the last review's digest, executed proposals before it.
func (s *Service) lastMarks(ctx context.Context, teamID int64) (review.Marks, bool, error) {
	var m review.Marks
	rows, err := s.Store.WakeMarks(ctx, teamID)
	if err != nil {
		return m, false, err
	}
	for _, r := range rows {
		hm := review.HoldingMark{Mint: r.Mint, PriceUSD: r.Price, PoolDepthUSD: r.Depth}
		hm.MintAuthority, hm.FreezeAuthority = parseAuth(r.Authority)
		m.Holdings = append(m.Holdings, hm)
	}
	last, err := s.Store.LastReview(ctx, teamID)
	if errors.Is(err, store.ErrNotFound) {
		return m, len(rows) > 0, nil
	}
	if err != nil {
		return m, false, err
	}
	var d review.Digest
	_ = json.Unmarshal(last.Digest, &d)
	for _, l := range d.Lines {
		m.Lines = append(m.Lines, review.LineMark{Number: l.Number, State: l.State, Sentence: l.Sentence})
	}
	if d.Team != nil && d.Team.BelowStandard {
		m.Signers = d.Team.From
	}
	at := last.CreatedAt
	if m.Executed, err = s.Store.ExecutedProposals(ctx, teamID, &at); err != nil {
		return m, false, err
	}
	return m, true, nil
}

// Tick runs one pass of the review cadence for a team: it starts a review
// (queued for the worker) when one is due or a wake event waits, and
// returns the decision and the review id (0 when none started).
func (s *Service) Tick(ctx context.Context, team store.Team) (review.Tick, int64, error) {
	now := s.now()
	step, _, err := s.Step(ctx, team.ID)
	if err != nil {
		return review.Tick{}, 0, err
	}
	stopped := s.Store.ServicePaused(ctx, "kill_switch") || s.Store.Bool(ctx, team.ID, "kill_switch")
	watch, _ := s.Store.Halted(ctx, team.ID, "watch")
	inFlight, err := s.Store.ReviewInFlight(ctx, team.ID)
	if err != nil {
		return review.Tick{}, 0, err
	}
	last, err := s.Store.LastReviewStart(ctx, team.ID)
	if err != nil {
		return review.Tick{}, 0, err
	}
	// The digest of today, and the marks it gives.
	_, cur, err := s.Digest(ctx, team.ID, step, nil)
	if errors.Is(err, ErrNoVault) {
		return review.Tick{Reason: ErrNoVault.Error()}, 0, nil
	}
	if err != nil {
		return review.Tick{}, 0, err
	}
	prev, had, err := s.lastMarks(ctx, team.ID)
	if err != nil {
		return review.Tick{}, 0, err
	}
	var wakes []review.Wake
	if had {
		wakes = review.Wakes(prev, cur, s.movePct())
	}
	t := review.Next(last, now, step, s.every(), wakes, review.Gate{Stopped: stopped, WatchPaused: watch && !stopped, InFlight: inFlight})
	if t.DropWakes {
		return t, 0, s.Store.SetWakeMarks(ctx, team.ID, markRows(cur), now)
	}
	if !t.Start {
		return t, 0, nil
	}
	if !s.aiOn() {
		t.Start = false
		t.Reason = ErrNoAI.Error()
		return t, 0, nil
	}
	id, err := s.queue(ctx, team.ID, string(t.Trigger), t.Wake, step, cur, now)
	return t, id, err
}

func (s *Service) queue(ctx context.Context, teamID int64, trigger string, wake *review.Wake, step budgetsteps.Step, cur review.Marks, now time.Time) (int64, error) {
	d, _, err := s.Digest(ctx, teamID, step, wake)
	if err != nil {
		return 0, err
	}
	// what the review reads beside the hourly check's facts, read only for
	// a review that starts: the team itself and each coin's research
	if d.Team, err = s.teamBlock(ctx, teamID); err != nil {
		return 0, err
	}
	for i := range d.Holdings {
		if h := &d.Holdings[i]; s.Research != nil && !h.Stable {
			c, ok := s.Research(ctx, h.Mint)
			h.Research = researchWords(c, ok)
		}
	}
	d.Hash = review.Hash(d)
	var w any
	if wake != nil {
		w = wake
	}
	id, err := s.Store.QueueReview(ctx, teamID, trigger, w, "queued", string(step), d, d.Hash, "", now)
	if err != nil {
		return 0, err
	}
	if err := s.Store.SetWakeMarks(ctx, teamID, markRows(cur), now); err != nil {
		return id, err
	}
	sentence := "Mandate started a closer look at the treasury."
	if wake != nil {
		sentence = "Mandate started a closer look at the treasury: " + wake.Sentence
	}
	_, _ = s.Store.Emit(ctx, teamID, "review_queued", fmt.Sprintf("review:%d", id), sentence)
	return id, nil
}

// QueueManual starts a review now (POST /api/reviews).
func (s *Service) QueueManual(ctx context.Context, team store.Team) (int64, error) {
	if halted, why := s.Store.Halted(ctx, team.ID, "watch"); halted {
		return 0, fmt.Errorf("%w: %s", ErrHalted, why)
	}
	if !s.aiOn() {
		return 0, ErrNoAI
	}
	step, _, err := s.Step(ctx, team.ID)
	if err != nil {
		return 0, err
	}
	if step == budgetsteps.Off {
		return 0, fmt.Errorf("%w: closer looks are paused until 00:00 UTC", ErrHalted)
	}
	busy, err := s.Store.ReviewInFlight(ctx, team.ID)
	if err != nil {
		return 0, err
	}
	if busy {
		return 0, ErrBusy
	}
	_, cur, err := s.Digest(ctx, team.ID, step, nil)
	if err != nil {
		return 0, err
	}
	return s.queue(ctx, team.ID, "manual", nil, step, cur, s.now())
}

// AnswerIn is the worker's answer to a review.
type AnswerIn struct {
	Items   []review.Item         `json:"items"`
	Signers *review.SignersAnswer `json:"signers,omitempty"`
	Model   string                `json:"model"`
	CostUSD float64               `json:"cost_usd"`
	Error   string                `json:"error"`
}

// Answer checks and stores the worker's answer to a running review.
func (s *Service) Answer(ctx context.Context, teamID, reviewID int64, a AnswerIn) (review.Result, error) {
	r, err := s.Store.Review(ctx, teamID, reviewID)
	if err != nil {
		return review.Result{}, err
	}
	if r.Status != "running" {
		return review.Result{}, store.ErrNotFound
	}
	now := s.now()
	cost := math.Max(0, a.CostUSD)
	if strings.TrimSpace(a.Error) != "" {
		e := strings.TrimSpace(a.Error)
		if len(e) > 500 {
			e = e[:500]
		}
		res := review.Result{Status: "failed", Items: []review.Checked{}, Refused: []review.Refusal{}, Summary: "The closer look did not finish: " + e}
		if err := s.Store.FinishReview(ctx, teamID, reviewID, "failed", res.Summary, nil, a.Model, cost, e, nil, now); err != nil {
			return res, err
		}
		_, _ = s.Store.Emit(ctx, teamID, "review_failed", fmt.Sprintf("review:%d", reviewID), res.Summary)
		return res, nil
	}
	var d review.Digest
	if err := json.Unmarshal(r.Digest, &d); err != nil {
		return review.Result{}, err
	}
	res := review.Validate(review.Reply{Items: a.Items, Signers: a.Signers}, d)
	var items []store.ReviewItemRow
	for _, it := range res.Items {
		row := store.ReviewItemRow{Mint: it.Mint, Symbol: it.Symbol, Instruction: string(it.Instruction), Note: it.Note, FactIDs: it.FactIDs}
		if !it.Instruction.Known() {
			row.Instruction = string(review.Nothing)
		}
		if it.Refused != "" {
			x := it.Refused
			row.Refused = &x
		}
		items = append(items, row)
	}
	if err := s.Store.FinishReview(ctx, teamID, reviewID, res.Status, res.Summary, res.NumberCheck, a.Model, cost, "", items, now); err != nil {
		return res, err
	}
	if res.Signers != nil {
		if err := s.Store.SetReviewSigners(ctx, teamID, reviewID, res.Signers); err != nil {
			return res, err
		}
	}
	_, _ = s.Store.Emit(ctx, teamID, "review_"+res.Status, fmt.Sprintf("review:%d", reviewID), res.Summary)
	if res.Status == review.StatusDone {
		for _, it := range res.Items {
			if it.Refused != "" || (it.Instruction != review.Propose && it.Instruction != review.Escalate) {
				continue
			}
			sym := it.Symbol
			if sym == "" {
				sym = it.Mint
			}
			sentence := fmt.Sprintf("The closer look suggests a change for %s. Mandate looks into it before it suggests anything.", sym)
			if it.Instruction == review.Escalate {
				sentence = fmt.Sprintf("The closer look asks the signers to look at %s.", sym)
			}
			ref := fmt.Sprintf("review:%d", reviewID)
			_, _ = s.Store.Emit(ctx, teamID, "review_"+string(it.Instruction), ref, sentence)
			if it.Instruction == review.Propose && s.OnPropose != nil {
				s.OnPropose(ctx, teamID, reviewID, it.Mint)
			}
		}
		if res.Signers != nil && s.OnSigners != nil {
			s.OnSigners(ctx, teamID)
		}
	}
	return res, nil
}

// Loop runs the review cadence for every active team every interval.
func (s *Service) Loop(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = 5 * time.Minute
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		teams, err := s.Store.ActiveTeams(ctx)
		if err != nil {
			log.Printf("review loop: %v", err)
			continue
		}
		for _, team := range teams {
			if _, _, err := s.Tick(ctx, team); err != nil {
				log.Printf("review loop: team %d: %v", team.ID, err)
			}
		}
	}
}

// NextDue is when the team's next scheduled closer look comes due, as the
// cadence in Tick would decide it: the last start plus the interval of the
// team's spend step. It is zero when none is scheduled: no closer look has
// run yet, the AI is off, the team or the service is stopped, checks are
// paused, or the spend step allows no scheduled look.
func (s *Service) NextDue(ctx context.Context, teamID int64) (time.Time, error) {
	if !s.aiOn() {
		return time.Time{}, nil
	}
	if s.Store.ServicePaused(ctx, "kill_switch") || s.Store.Bool(ctx, teamID, "kill_switch") {
		return time.Time{}, nil
	}
	if watch, _ := s.Store.Halted(ctx, teamID, "watch"); watch {
		return time.Time{}, nil
	}
	step, _, err := s.Step(ctx, teamID)
	if err != nil {
		return time.Time{}, err
	}
	eff := budgetsteps.EffectsOf(step, s.every())
	if !eff.Calls || !eff.Scheduled {
		return time.Time{}, nil
	}
	last, err := s.Store.LastReviewStart(ctx, teamID)
	if err != nil || last == nil {
		return time.Time{}, err
	}
	return last.UTC().Add(eff.Interval), nil
}
