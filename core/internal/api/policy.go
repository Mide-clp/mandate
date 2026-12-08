package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/monitor"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/valuation"
)

const maxCheck = 3 * time.Minute

func itoa(n int) string { return strconv.Itoa(n) }

func (s *Server) getTreasury(w http.ResponseWriter, r *http.Request, c Ctx) {
	t, err := s.Store.TreasuryOf(r.Context(), c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	var members []struct {
		Address     string   `json:"address"`
		Permissions []string `json:"permissions"`
	}
	_ = json.Unmarshal(t.Members, &members)
	type memberOut struct {
		Address     string   `json:"address"`
		Label       string   `json:"label"`
		Permissions []string `json:"permissions"`
	}
	out := []memberOut{}
	labels := s.Store.MemberLabels(r.Context(), c.Team.ID)
	roles := map[string]string{}
	signers := 0
	for i, m := range members {
		label := fmt.Sprintf("Member %d", i+1)
		if l, ok := labels[m.Address]; ok && l.Name != "" {
			label, roles[m.Address] = l.Name, l.Role
		}
		if contains(m.Permissions, "vote") {
			signers++
		}
		out = append(out, memberOut{m.Address, label, m.Permissions})
	}
	sq := "https://app.squads.so/squads/" + t.Multisig + "/home"
	ex := "https://explorer.solana.com/address/" + t.Multisig
	squads, explorer := &sq, &ex
	writeJSON(w, http.StatusOK, map[string]any{
		"name": t.Name, "multisig": t.Multisig, "vault": t.Vault, "vault_index": t.VaultIndex,
		"threshold": t.Threshold, "signers": signers, "members": out,
		"status": t.Status, "read_at": t.ReadAt,
		"squads_url": squads, "explorer_url": explorer, "roles": roles,
	})
}

func (s *Server) getVault(w http.ResponseWriter, r *http.Request, c Ctx) {
	ctx := r.Context()
	v, err := s.Store.LatestSnapshot(ctx, c.Team.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	var ids []int64
	add := func(p *int64) {
		if p != nil {
			ids = append(ids, *p)
		}
	}
	add(v.TotalFactID)
	for _, h := range v.Holdings {
		add(h.AmountFact)
		add(h.PriceAFact)
		add(h.PriceBFact)
		add(h.ValueFact)
	}
	refs, err := s.Store.FactRefs(ctx, c.Team.ID, ids)
	if err != nil {
		internalError(w, err)
		return
	}
	ref := func(p *int64) any {
		if p == nil {
			return nil
		}
		if f, ok := refs[*p]; ok {
			return f
		}
		return nil
	}
	hs := []map[string]any{}
	for _, h := range v.Holdings {
		var safety any
		if len(h.Safety) > 0 {
			safety = json.RawMessage(h.Safety)
		}
		hs = append(hs, map[string]any{
			"mint": h.Mint, "symbol": h.Symbol, "name": h.Name, "amount": h.Amount, "decimals": h.Decimals, "stable": h.Stable,
			"amount_fact": ref(h.AmountFact), "price_a": ref(h.PriceAFact), "price_b": ref(h.PriceBFact), "gap_pct": h.GapPct,
			"price_usd": h.PriceUSD, "value_usd": h.ValueUSD, "value_fact": ref(h.ValueFact), "share": h.Share,
			"flag": h.Flag, "flag_sentence": h.FlagSentence, "safety": safety,
		})
	}
	tol := valuation.DefaultTolerance
	if s.Runner != nil && s.Runner.Tolerance > 0 {
		tol = s.Runner.Tolerance
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gap_limit":   tol,
		"snapshot_id": v.ID, "taken_at": v.TakenAt, "slot": v.Slot, "status": v.Status,
		"total_usd": v.TotalUSD, "total_fact": ref(v.TotalFactID), "total_note": v.TotalNote, "holdings": hs,
	})
}

// getVaultSnapshots lists the vault as it stood at each check since a time
// (?hours=, default 30, at most 7 days): the Treasury's "The same bar, every
// few hours since yesterday".
func (s *Server) getVaultSnapshots(w http.ResponseWriter, r *http.Request, c Ctx) {
	hours := 30
	if n, err := strconv.Atoi(r.URL.Query().Get("hours")); err == nil && n > 0 && n <= 24*7 {
		hours = n
	}
	pts, err := s.Store.Snapshots(r.Context(), c.Team.ID, time.Now().Add(-time.Duration(hours)*time.Hour), 200)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pts)
}

// lineOut is one clause as the Policy page reads it.
func lineOut(l store.Line, rd *store.ReadingRow, refs map[int64]store.FactRef, br *store.OpenBreachRow) map[string]any {
	reading := map[string]any{"value": l.LastValue, "display": nil, "sentence": "Waiting for its first check.", "reason": l.LastReason,
		"fact": nil, "fact_ids": []int64{}, "at": l.LastCheckedAt}
	if rd != nil {
		reading["value"] = rd.Value
		reading["sentence"] = rd.Sentence
		reading["reason"] = rd.Reason
		reading["fact_ids"] = rd.FactIDs
		reading["at"] = rd.At
		if rd.Value != nil {
			reading["display"] = displayOf(*rd.Value, l.Unit)
		}
		if len(rd.FactIDs) > 0 {
			if f, ok := refs[rd.FactIDs[0]]; ok {
				reading["fact"] = f
			}
		}
	}
	var open any
	if br != nil {
		open = br
	}
	params := l.Params
	if params == nil {
		params = map[string]any{}
	}
	return map[string]any{
		"id": l.ID, "line_id": l.LineID, "number": l.Number, "metric": l.Metric, "params": params,
		"name": RuleName(l.Metric), "since": l.FirstTripAt, "checked_at": l.LastCheckedAt,
		"read_from": ruleReadFrom(l.Metric), "if_breaks": ruleIfBreaks(l.Severity),
		"op": l.Op, "threshold": l.Threshold, "unit": l.Unit, "severity": l.Severity,
		"consecutive_checks": l.ConsecutiveChecks, "min_hours": l.MinHours,
		"sentence": clauseSentence(l.Sentence, l.Metric, l.Op, l.Threshold, l.Unit),
		"state":    l.State, "trip_count": l.TripCount, "reading": reading,
		"gauge": gauge(l.Op, l.Threshold, l.Unit, l.LastValue, l.State == monitor.Breached), "open_breach": open,
	}
}

func clauseSentence(written, metric, op string, threshold float64, unit string) string {
	if strings.TrimSpace(written) != "" {
		return written
	}
	return reading.Clause(metric, op, threshold, unit)
}

func displayOf(v float64, unit string) string { return reading.Display(v, unit) }

// gauge is the scale the Policy page draws a reading on.
func gauge(op string, threshold float64, unit string, value *float64, breached bool) map[string]any {
	lo, hi := 0.0, threshold*2
	if unit == "share" {
		// a share is drawn on 0 to 1.75 times its limit (40% on 0 to 70%), never past 100%
		hi = math.Min(1, threshold*1.75)
		if threshold <= 0 {
			hi = 1
		}
	}
	if threshold < 0 {
		lo, hi = threshold*2, 0
	}
	if hi == lo {
		hi = lo + 1
	}
	if value != nil {
		lo = math.Min(lo, *value)
		hi = math.Max(hi, *value*1.1)
	}
	kind := "limit"
	switch {
	case reading.Ceiling(op):
		kind = "at_most"
	case reading.Floor(op):
		kind = "at_least"
	}
	label := "Limit " + reading.Value(threshold, unit)
	if unit == "count" && threshold == 0 {
		label = "None allowed"
	}
	return map[string]any{"min": lo, "max": hi, "threshold": threshold, "value": value, "kind": kind,
		"threshold_label": label, "breached": breached}
}

func (s *Server) getPolicy(w http.ResponseWriter, r *http.Request, c Ctx) {
	ctx := r.Context()
	watchPaused, _ := s.Store.Halted(ctx, c.Team.ID, "watch")
	last, err := s.Store.LastCheck(ctx, c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	var lastOut, next any
	if last != nil {
		lastOut = map[string]any{"id": last.ID, "at": last.StartedAt, "status": last.Status, "trigger": last.Trigger}
		if !watchPaused && s.CheckMinutes > 0 {
			next = last.StartedAt.Add(time.Duration(s.CheckMinutes) * time.Minute)
		}
	}
	var total *float64
	if v, err := s.Store.LatestSnapshot(ctx, c.Team.ID); err == nil {
		total = v.TotalUSD
	}
	p, err := s.Store.ActivePolicy(ctx, c.Team.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"policy_id": nil, "version": nil, "in_force_since": nil, "monthly_burn_usd": nil,
			"stable_mints": []string{}, "last_check": lastOut, "next_check_at": next, "vault_total_usd": total,
			"watch_paused": watchPaused, "summary": "No rules yet. Write one, or ask Mandate to suggest rules from your treasury.",
			"lifecycle": nil, "lines": []any{}})
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	rds, err := s.Store.LatestReadings(ctx, c.Team.ID, p.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	brs, err := s.Store.OpenBreaches(ctx, c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	var ids []int64
	for _, rd := range rds {
		if len(rd.FactIDs) > 0 {
			ids = append(ids, rd.FactIDs[0])
		}
	}
	refs, err := s.Store.FactRefs(ctx, c.Team.ID, ids)
	if err != nil {
		internalError(w, err)
		return
	}
	// ?range=24h|7d|30d adds each line's hourly series, ending at the last check
	var series map[int64][]*float64
	var seriesTo any
	if n := rangeHours(r.URL.Query().Get("range")); n > 0 {
		to := time.Now()
		if last != nil {
			to = last.StartedAt
		}
		if series, err = s.Store.HourlySeries(ctx, c.Team.ID, p.ID, to, n); err != nil {
			internalError(w, err)
			return
		}
		seriesTo = to.UTC().Truncate(time.Hour)
	}
	lines := []map[string]any{}
	count := map[string]int{}
	var lifecycle any
	for _, l := range p.Lines {
		var rd *store.ReadingRow
		if x, ok := rds[l.ID]; ok {
			rd = &x
		}
		var br *store.OpenBreachRow
		if x, ok := brs[l.ID]; ok {
			br = &x
			if lifecycle == nil {
				lifecycle = lifecycleOf(l, x)
			}
		}
		count[l.State]++
		lo := lineOut(l, rd, refs, br)
		lo["suggestion_id"], lo["no_suggestion"] = suggestionOf(l, br, total)
		if rd == nil && next != nil { // no reading yet: when its first check is due
			if m, ok := lo["reading"].(map[string]any); ok {
				m["next_check_at"] = next
			}
		}
		if series != nil {
			sr := series[l.ID]
			if sr == nil {
				sr = make([]*float64, rangeHours(r.URL.Query().Get("range")))
			}
			lo["series"] = sr
		}
		lines = append(lines, lo)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"policy_id": p.ID, "version": p.Version, "in_force_since": p.CreatedAt, "monthly_burn_usd": p.MonthlyBurnUSD,
		"stable_mints": p.StableMints, "last_check": lastOut, "next_check_at": next, "vault_total_usd": total,
		"watch_paused": watchPaused, "summary": policySummary(count, len(p.Lines), watchPaused), "lifecycle": lifecycle, "lines": lines,
		"series_to": seriesTo,
	})
}

// MinSuggestUSD is the least a treasury holds for Mandate to suggest a sale.
const MinSuggestUSD = 10.0

// suggestionOf is a rule's own suggestion (its id) when it is outside its
// limit and one is open, else why there is none; both nil for a rule
// within its limit. A suggestion about something else is never paired
// with this rule.
func suggestionOf(l store.Line, br *store.OpenBreachRow, total *float64) (any, any) {
	switch l.State {
	case monitor.Tripping:
		return nil, fmt.Sprintf("No change is suggested yet: Mandate suggests one if it stays outside its limit on %d checks in a row.", max(1, l.ConsecutiveChecks))
	case monitor.Breached:
	default:
		return nil, nil
	}
	if br != nil && br.ProposalID != nil {
		return *br.ProposalID, nil
	}
	if total != nil && *total < MinSuggestUSD {
		return nil, "No change is suggested for this rule: the treasury holds " + reading.Money(*total) + ", too little for a sale."
	}
	if br != nil && (br.Station == "breached" || br.Station == "investigated") {
		return nil, "No change is suggested yet: Mandate is working one out for this rule."
	}
	return nil, "No change is suggested for this rule: no sale fits within the limits on pool depth and a day's trading."
}

// rangeHours is the number of hourly points a ?range= asks for, 0 for none.
func rangeHours(v string) int {
	switch v {
	case "24h":
		return 24
	case "7d":
		return 168
	case "30d":
		return 720
	}
	return 0
}

var stations = []string{"written", "checked", "tripping", "breached", "investigated", "sized", "guarded", "proposed", "signed", "executed", "checked_again"}

func lifecycleOf(l store.Line, b store.OpenBreachRow) map[string]any {
	var reached []string
	for _, st := range stations {
		reached = append(reached, st)
		if st == b.Station {
			break
		}
	}
	return map[string]any{"current": b.Station, "reached": reached, "exit": nil, "breach_id": b.BreachID,
		"run_id": b.RunID, "suggestion_id": b.ProposalID, "line_number": l.Number}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

func policySummary(count map[string]int, total int, paused bool) string {
	var parts []string
	if n := count[monitor.Breached]; n > 0 {
		parts = append(parts, plural(n, "rule is broken", "rules are broken"))
	}
	if n := count[monitor.Tripping]; n > 0 {
		parts = append(parts, plural(n, "rule is outside its limit", "rules are outside their limits"))
	}
	if n := count[monitor.Unevaluable]; n > 0 {
		parts = append(parts, plural(n, "rule could not be checked", "rules could not be checked"))
	}
	out := ""
	if len(parts) == 0 {
		out = "All " + itoa(total) + " rules are within their limits."
		if total == 1 {
			out = "Your rule is within its limit."
		}
		if total == 0 {
			out = "There are no rules yet."
		}
	} else {
		out = strings.Join(parts, ", ") + "."
		out = strings.ToUpper(out[:1]) + out[1:]
	}
	if paused {
		out += " Checks are paused, so no check runs."
	}
	return out
}

// LineInput is one clause to save or preview.
type LineInput struct {
	LineID            string         `json:"line_id"`
	Metric            string         `json:"metric"`
	Params            map[string]any `json:"params"`
	Op                string         `json:"op"`
	Threshold         float64        `json:"threshold"`
	Unit              string         `json:"unit"`
	Severity          string         `json:"severity"`
	ConsecutiveChecks int            `json:"consecutive_checks"`
	MinHours          float64        `json:"min_hours"`
	Sentence          string         `json:"sentence"`
}

// Validate returns the problem with a clause as a sentence, or "".
func (l LineInput) Validate() string {
	if p := measures.Validate(l.Metric, l.Op, l.Threshold, l.Unit); p != "" {
		return p
	}
	switch l.Severity {
	case "act", "warn", "watch":
	default:
		return "A rule's severity is act, warn or watch."
	}
	if l.ConsecutiveChecks < 1 || l.ConsecutiveChecks > 48 {
		return "A rule needs from 1 to 48 checks in a row."
	}
	if l.MinHours < 0 || l.MinHours > 720 {
		return "The minimum hours is from 0 to 720."
	}
	if math.IsNaN(l.Threshold) || math.IsInf(l.Threshold, 0) {
		return "The limit must be a number."
	}
	if len(l.Sentence) > 300 {
		return "A rule's sentence is at most 300 characters."
	}
	return ""
}

func (s *Server) putPolicy(w http.ResponseWriter, r *http.Request, c Ctx) {
	var in struct {
		MonthlyBurnUSD float64     `json:"monthly_burn_usd"`
		StableMints    []string    `json:"stable_mints"`
		Lines          []LineInput `json:"lines"`
	}
	if err := readJSON(r, &in); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send monthly_burn_usd, stable_mints and lines.")
		return
	}
	if in.MonthlyBurnUSD < 0 || math.IsNaN(in.MonthlyBurnUSD) {
		problem(w, http.StatusBadRequest, "bad_burn", "The monthly spend is a number of dollars, zero or more.")
		return
	}
	if len(in.Lines) > 20 {
		problem(w, http.StatusBadRequest, "too_many", "A team can have at most 20 rules.")
		return
	}
	if len(in.StableMints) > 20 {
		problem(w, http.StatusBadRequest, "too_many", "Name at most 20 stablecoins.")
		return
	}
	seen := map[string]bool{}
	var lines []store.NewLine
	for i, l := range in.Lines {
		if p := l.Validate(); p != "" {
			problem(w, http.StatusBadRequest, "bad_line", fmt.Sprintf("%s: %s", postedRule(i, l.Metric), p))
			return
		}
		id := strings.TrimSpace(l.LineID)
		if id == "" {
			id = fmt.Sprintf("%s-%d", l.Metric, i+1)
		}
		if seen[id] {
			problem(w, http.StatusBadRequest, "bad_line", fmt.Sprintf("%s: two rules share the id %q.", postedRule(i, l.Metric), id))
			return
		}
		seen[id] = true
		lines = append(lines, store.NewLine{LineID: id, Metric: l.Metric, Params: l.Params, Op: l.Op, Threshold: l.Threshold, Unit: l.Unit,
			Sentence: strings.TrimSpace(l.Sentence), Severity: l.Severity, ConsecutiveChecks: l.ConsecutiveChecks, MinHours: l.MinHours})
	}
	t, err := s.Store.TreasuryOf(r.Context(), c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	p, err := s.Store.SavePolicy(r.Context(), c.Team.ID, t.ID, in.MonthlyBurnUSD, in.StableMints, lines, by(c))
	if err != nil {
		internalError(w, err)
		return
	}
	_, _ = s.Store.Emit(r.Context(), c.Team.ID, "policy_saved", "policy:"+itoa(p.Version), "Your rules changed.")
	s.getPolicy(w, r, c)
}

// previewLine reads a clause against the latest check without saving it.
func (s *Server) previewLine(w http.ResponseWriter, r *http.Request, c Ctx) {
	var l LineInput
	if err := readJSON(r, &l); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send one rule.")
		return
	}
	if l.Severity == "" {
		l.Severity = "warn"
	}
	if l.ConsecutiveChecks == 0 {
		l.ConsecutiveChecks = 3
	}
	sentence := ""
	if measures.Validate(l.Metric, l.Op, l.Threshold, l.Unit) == "" {
		sentence = reading.Clause(l.Metric, l.Op, l.Threshold, l.Unit)
	}
	if p := l.Validate(); p != "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "problem": p, "sentence": sentence, "reading": nil})
		return
	}
	var in measures.Inputs
	checkID, err := s.Store.LatestInputs(r.Context(), c.Team.ID, &in)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "problem": nil, "sentence": sentence,
			"reading": map[string]any{"value": nil, "display": nil, "sentence": "Mandate has not checked the treasury yet.", "reason": nil, "fact": nil, "fact_ids": []int64{}, "at": nil}})
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	res := measures.Compute(l.Metric, measures.Params(l.Params), in)
	at := in.Now
	ev := monitor.Evaluate(monitor.Rule{Metric: l.Metric, Op: l.Op, Threshold: l.Threshold, Unit: l.Unit, Required: 1}, monitor.State{},
		monitor.Observation{Value: res.Value, Reason: res.Reason, Subject: res.Subject, FactIDs: res.FactIDs}, at, time.Hour)
	var disp any
	if res.Value != nil {
		disp = reading.Display(*res.Value, res.Unit)
	}
	var reason any
	if res.Reason != "" {
		reason = res.Reason
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "problem": nil, "sentence": sentence, "check_id": checkID,
		"reading": map[string]any{"value": res.Value, "display": disp, "sentence": ev.Sentence, "reason": reason,
			"fact": nil, "fact_ids": orEmptyIDs(res.FactIDs), "at": at, "worked": res.Worked, "would_breach": ev.Breach}})
}

func (s *Server) getMetrics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, reading.Metrics())
}

func (s *Server) getLine(w http.ResponseWriter, r *http.Request, c Ctx) {
	ctx := r.Context()
	p, err := s.Store.ActivePolicy(ctx, c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	want := r.PathValue("line_id")
	for _, l := range p.Lines {
		if l.LineID != want && strconv.FormatInt(l.ID, 10) != want {
			continue
		}
		rds, err := s.Store.LineReadings(ctx, c.Team.ID, l.ID, 100)
		if err != nil {
			internalError(w, err)
			return
		}
		evs, err := s.Store.LineEvents(ctx, c.Team.ID, l.ID, 100)
		if err != nil {
			internalError(w, err)
			return
		}
		var ids []int64
		for _, rd := range rds {
			if len(rd.FactIDs) > 0 {
				ids = append(ids, rd.FactIDs[0])
			}
		}
		refs, err := s.Store.FactRefs(ctx, c.Team.ID, ids)
		if err != nil {
			internalError(w, err)
			return
		}
		brs, _ := s.Store.OpenBreaches(ctx, c.Team.ID)
		var br *store.OpenBreachRow
		if x, ok := brs[l.ID]; ok {
			br = &x
		}
		var latest *store.ReadingRow
		if len(rds) > 0 {
			latest = &rds[0]
		}
		out := []map[string]any{}
		for _, rd := range rds {
			var disp any
			if rd.Value != nil {
				disp = reading.Display(*rd.Value, l.Unit)
			}
			out = append(out, map[string]any{"check_id": rd.CheckID, "at": rd.At, "value": rd.Value, "display": disp,
				"state": rd.State, "counted": rd.Counted, "sentence": rd.Sentence, "fact_ids": rd.FactIDs})
		}
		writeJSON(w, http.StatusOK, map[string]any{"line": lineOut(l, latest, refs, br), "readings": out, "events": evs})
		return
	}
	problem(w, http.StatusNotFound, "not_found", "There is no such rule among the rules in force.")
}

func (s *Server) getChecks(w http.ResponseWriter, r *http.Request, c Ctx) {
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	cs, err := s.Store.Checks(r.Context(), c.Team.ID, limit)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) postCheck(w http.ResponseWriter, r *http.Request, c Ctx) {
	if halted, why := s.Store.Halted(r.Context(), c.Team.ID, "watch"); halted {
		problem(w, http.StatusConflict, "paused", why+" No check runs.")
		return
	}
	if !s.limit(w, r, "team:"+itoa(int(c.Team.ID)), "check") {
		return
	}
	if !s.startCheck(c.Team, "manual") {
		problem(w, http.StatusConflict, "busy", "A check is already running for this team.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"sentence": "A check has started. The page updates when it finishes."})
}

func (s *Server) getFact(w http.ResponseWriter, r *http.Request, c Ctx) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusBadRequest, "bad_id", "A fact id is a number.")
		return
	}
	f, err := s.Store.GetFact(r.Context(), c.Team.ID, id)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) getResponse(w http.ResponseWriter, r *http.Request, c Ctx) {
	h := r.PathValue("hash")
	if len(h) != 64 || strings.Trim(h, "0123456789abcdef") != "" {
		problem(w, http.StatusBadRequest, "bad_hash", "A response is named by its SHA-256 in hex.")
		return
	}
	resp, err := s.Store.GetResponse(r.Context(), c.Team.ID, h)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func orEmpty(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

func orEmptyIDs(xs []int64) []int64 {
	if xs == nil {
		return []int64{}
	}
	return xs
}
