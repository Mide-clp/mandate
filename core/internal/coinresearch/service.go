package coinresearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/news"
	"github.com/mide-clp/mandate/internal/notes"
)

// CacheFor is how long a built answer is kept: a busy coin page builds the
// read once a minute, whoever opens it.
const CacheFor = time.Minute

// Service builds GET /api/coin/{q}/research.
type Service struct {
	Store *Store
	// Desk reads the coin as the coin page has it: its name, note,
	// conditions, social numbers and news, from Mandate's own stores.
	Desk func(ctx context.Context, q string) (desk.Coin, error)
	// Engine reads the written research (nil: Mandate runs without it).
	Engine *Engine
	// Kick wakes the gatherer when a coin is opened for the first time.
	Kick func()
	// AsksPerDay is how many questions a wallet may ask a day.
	AsksPerDay int
	Now        func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	at  time.Time
	out Out
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

// ErrNotFound is a name or address Mandate cannot find on Solana.
var ErrNotFound = errors.New("no such coin")

// Research builds the shared read for a coin.
func (s *Service) Research(ctx context.Context, q string) (Out, error) {
	c, err := s.Desk(ctx, q)
	if err != nil {
		return Out{}, err
	}
	if c.State == desk.StateNotFound || c.State == desk.StateNotSolana || c.Mint == "" {
		return Out{}, ErrNotFound
	}
	now := s.now()
	s.mu.Lock()
	hit, ok := s.cache[c.Mint]
	s.mu.Unlock()
	if ok && now.Sub(hit.at) < CacheFor {
		return hit.out, nil
	}
	o := s.build(ctx, &c, now)
	s.mu.Lock()
	if s.cache == nil {
		s.cache = map[string]cached{}
	}
	if len(s.cache) > 2000 {
		s.cache = map[string]cached{}
	}
	s.cache[c.Mint] = cached{now, o}
	s.mu.Unlock()
	return o, nil
}

func (s *Service) build(ctx context.Context, c *desk.Coin, now time.Time) Out {
	o := empty()
	sym := c.Symbol
	if sym == "" {
		sym = "this coin"
	}
	o.Coin = CoinRef{Mint: c.Mint, Symbol: c.Symbol, Name: c.Name}
	if c.State == desk.StateDead {
		o.State = "dead"
		o.Line = sym + " has no live market, so Mandate does not research it."
		if c.Rule == "delisted" {
			o.Line = sym + " is no longer listed, so Mandate does not research it."
		}
		for _, k := range sectionKeys {
			o.Sections[k] = Part{State: None, Line: o.Line}
		}
		return o
	}

	row, known, err := s.Store.Get(ctx, c.Mint)
	if err != nil {
		log.Printf("coin research: read %s: %v", c.Mint, err)
	}
	if !known {
		if err := s.Store.Enrol(ctx, c.Mint); err == nil && s.Kick != nil {
			s.Kick()
		}
		row.FirstAt = now
	}
	s.Store.Opened(ctx, c.Mint, now)
	p := row.Pack
	if p != nil {
		if p.Symbol != "" && o.Coin.Symbol == "" {
			o.Coin.Symbol, sym = p.Symbol, p.Symbol
		}
		if o.Coin.Name == "" {
			o.Coin.Name = p.Name
		}
		if p.Image != "" {
			o.Coin.Image = &p.Image
		}
		p.Symbol = sym // one ticker in every sentence
	}

	// the facts: sections 1, 2 and 7
	gatherLine := "Mandate is reading the facts on " + sym + " for the first time. This takes about a minute."
	factsPart := Part{State: Gathering, Line: gatherLine}
	if p == nil && row.Failed && row.Tries > 0 {
		next := now.Add(retryAfter)
		if row.TriedAt != nil {
			next = row.TriedAt.Add(retryAfter)
		}
		factsPart = Part{State: Stopped, DueAt: &next, Line: "Mandate could not read the facts on " + sym + ". It tries again at " + clock(next) + "."}
	}
	if p != nil {
		overview(&o, p, row.FirstAt, 0, now)
		onchain(&o, p, now)
		at, due := p.At, p.At.Add(PackAge)
		factsPart = Part{State: Ready, At: &at}
		// the next read is promised only while it is still to come: facts
		// past their day are not being read again on a schedule
		if due.After(now) {
			factsPart.DueAt = &due
			o.NextRefreshAt = &due
		}
	}
	o.Sections["overview"], o.Sections["onchain"] = factsPart, factsPart
	var solChart *Chart
	if c.Mint != SOLMint {
		if sr, ok, _ := s.Store.Get(ctx, SOLMint); ok {
			solChart = sr.Chart
		}
	}
	pricePart := priceSection(&o, p, row.Chart, solChart)
	if row.Chart != nil {
		if due := row.Chart.At.Add(ChartAgeOpen); due.After(now) {
			pricePart.DueAt = &due
		}
	}
	o.Sections["price"] = pricePart

	// the call: section 3
	o.Sections["thesis"] = s.thesis(&o, c, sym, now)

	// the written research: sections 4, 5 and 6
	resPart, valPart := s.written(ctx, &o, c, p, sym, now)
	o.Sections["research"], o.Sections["valuation"] = resPart, valPart
	o.Questions = Questions{Open: s.Engine != nil && c.Research != nil, FreshReading: s.Engine != nil && c.Research != nil, PerDay: s.AsksPerDay, Suggested: suggested(&o, sym)}
	qp := Part{State: Ready}
	if !o.Questions.Open {
		qp = Part{State: None, Line: "Questions open once Mandate has researched " + sym + "."}
	}
	o.Sections["questions"] = qp

	// what happened, and the record: sections 8 and 9
	rec := &o.Record
	rec.NewsReadAt = c.NewsReadAt
	rec.Social = socialFigures(c, p)
	if p != nil {
		rec.FindIt = findIt(p)
		for _, l := range p.Links {
			rec.Project = append(rec.Project, Link{l.Label, l.URL, l.Kind, l.From})
		}
		rec.Gaps = append(rec.Gaps, p.Gaps...)
	}
	for _, m := range c.Missing {
		// A gap in the note's own facts is no gap for the reader when
		// this page read the same thing itself.
		// SOL is the chain's own coin: it has no account of its own to read.
		if p != nil && (p.Chain != nil || p.Mint == SOLMint) && strings.Contains(m.Reason, "on Solana") {
			continue
		}
		rec.Gaps = append(rec.Gaps, Gap{What: m.Group, Line: m.Reason})
	}
	rec.Sources = sources(&o, p, c)
	s.history(&o, c, row, sym, now)
	o.Recent = recent(&o, c, sym)
	recPart := Part{State: Ready, At: factsPart.At}
	if p == nil {
		recPart = factsPart
	}
	o.Sections["record"] = recPart
	rp := Part{State: Ready, At: c.NewsReadAt}
	if len(o.Recent) == 0 {
		rp = Part{State: None, At: c.NewsReadAt, Line: "Nothing has happened on " + sym + " since Mandate started reading it."}
		if c.NewsReadAt == nil {
			rp.Line = "Mandate has not read the news on " + sym + " yet. It reads the news every 6 hours."
			rp.State = Coming
		}
	}
	o.Sections["recent"] = rp

	o.Research.Conclusions = conclusions(&o, sym)
	if p != nil {
		o.Price.Low52, o.Price.High52 = p.Market.Low52, p.Market.High52
	}
	priceFloor(&o, sym)
	valueToday(&o, sym)
	o.AllConditions = sumConditions(sym, o.Thesis.Conditions, o.Research.View.Conditions)
	leads(&o, sym)

	// the whole
	switch {
	case p == nil:
		o.State, o.Line = "gathering", factsPart.Line
	case o.Sections["thesis"].State == Ready && resPart.State == Ready:
		o.State = "ready"
		o.Line = "Mandate's research on " + sym + ", shared by everyone who opens it."
	default:
		o.State = "partial"
		o.Line = "The facts on " + sym + " are here now."
		for _, k := range []string{"research", "thesis"} {
			if l := o.Sections[k].Line; l != "" {
				o.Line += " " + l
				break
			}
		}
	}
	var built *time.Time
	for _, k := range sectionKeys {
		if at := o.Sections[k].At; at != nil && (built == nil || at.After(*built)) {
			t := *at
			built = &t
		}
	}
	o.BuiltAt = built
	if c.NextUpdateAt != nil && (o.NextRefreshAt == nil || c.NextUpdateAt.Before(*o.NextRefreshAt)) {
		o.NextRefreshAt = c.NextUpdateAt
	}
	return o
}

var sectionKeys = []string{"overview", "price", "thesis", "research", "valuation", "questions", "onchain", "recent", "record"}

func midnight(now time.Time) time.Time {
	return now.UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
}

// thesis fills section 3 from the coin's note and its conditions.
func (s *Service) thesis(o *Out, c *desk.Coin, sym string, now time.Time) Part {
	th := &o.Thesis
	th.Benchmark = "SOL"
	th.NextCheckAt = c.NextUpdateAt
	n := c.Note
	if n == nil {
		switch c.State {
		case desk.StateWriting:
			due := now.Add(5 * time.Minute)
			if c.WritingSince != nil {
				due = c.WritingSince.Add(8 * time.Minute)
			}
			return Part{State: Gathering, DueAt: &due, Line: "Mandate is writing its note on " + sym + " now."}
		case desk.StateLimit:
			due := midnight(now)
			return Part{State: Coming, DueAt: &due, Line: "Mandate writes its note on " + sym + " after 00:00 UTC."}
		case desk.StateStopped:
			due := midnight(now)
			return Part{State: Stopped, DueAt: &due, Line: "Mandate could not finish its note on " + sym + ". You can ask for it again."}
		case desk.StateThin:
			return Part{State: None, Line: "Mandate has too few facts on " + sym + " to make a call on it."}
		}
		return Part{State: None, Line: "Mandate has made no call on " + sym + " yet. It writes one when someone signed in asks for it."}
	}
	th.Claim = n.Headline
	if th.Claim == "" && n.Call != nil && n.Call.SaidWords != "" {
		// a note with no headline: the call itself, as a sentence
		// "Mandate expects JUP to end the week to 13 Dec within 5% of SOL's
		// move, up or down."; "expected" once the week is over
		until, expects := "", "expects"
		if n.Call.DueAt != nil {
			until = " to " + day(*n.Call.DueAt)
			if !n.Call.DueAt.After(now) {
				expects = "expected"
			}
		}
		rest := strings.TrimPrefix(lowerFirst(trimDot(n.Call.SaidWords)), "ends the week ")
		th.Claim = fmt.Sprintf("Mandate %s %s to end the week%s %s.", expects, sym, until, rest)
	}
	th.WrittenAt = n.WrittenAt
	v := n.Version
	th.Version = &v
	days := 7
	th.HorizonDays = &days
	if n.Call != nil {
		if n.Call.Benchmark != "" {
			th.Benchmark = n.Call.Benchmark
		}
		conf := n.Call.Confidence
		th.Confidence = &conf
		st := map[string]string{notes.Ahead: "ahead", notes.Behind: "behind"}[n.Call.Said]
		if st == "" {
			st = "level"
		}
		th.Stance = &st
		if n.Call.DueAt != nil && n.WrittenAt != nil {
			if d := int(n.Call.DueAt.Sub(*n.WrittenAt).Hours()/24 + 0.5); d > 0 {
				th.HorizonDays = &d
			}
		}
	}
	broken, out := []string{}, []string{}
	for _, k := range c.Conditions {
		cd := Condition{ID: strconv.Itoa(k.N), Text: plainTerms(k.Text), Limit: k.Limit, NowDisplay: k.Now, BrokenAt: k.BrokenAt, Status: "unknown",
			Weight: map[string]string{"fatal": "must_hold", "structural": "structural", "watch": "watch"}[k.Severity],
			Kind:   "number", Why: noteWhy(k.BreachMeans, n.WrittenAt), WhenWritten: k.ValueAtFreeze, WhenWrittenDisplay: k.AtFreeze,
			Streak: k.Streak, Needed: max(k.Persistence, 1), Readings: []TrendPoint{}}
		if k.Kind == "event" {
			cd.Kind = "news"
		}
		if i := strings.IndexAny(k.LimitText, "$0123456789-"); i >= 0 && cd.Kind == "number" {
			cd.LimitDisplay = k.LimitText[i:]
		}
		switch lt := strings.ToLower(k.LimitText); {
		case cd.Kind == "news":
		case strings.Contains(lt, "at least"), strings.Contains(lt, "above"):
			cd.Direction = "above"
		case strings.Contains(lt, "at most"), strings.Contains(lt, "below"):
			cd.Direction = "below"
		}
		if k.Fact != nil && *k.Fact >= 1 && *k.Fact <= len(c.Facts) {
			cd.Measure = c.Facts[*k.Fact-1].Key
			seen := false
			for _, m := range th.Measures {
				seen = seen || m == cd.Measure
			}
			if !seen && cd.Measure != "" {
				th.Measures = append(th.Measures, cd.Measure)
			}
		}
		for _, ch := range k.Checks {
			if ch.Value != nil {
				cd.Readings = append(cd.Readings, TrendPoint{ch.At, *ch.Value})
			}
		}
		sort.SliceStable(cd.Readings, func(i, j int) bool { return cd.Readings[i].At.Before(cd.Readings[j].At) })
		if len(k.Checks) > 0 {
			last := k.Checks[len(k.Checks)-1]
			for _, ch := range k.Checks {
				if ch.At.After(last.At) {
					last = ch
				}
			}
			at := last.At
			cd.CheckedAt, cd.Now = &at, last.Value
		}
		if cd.Now == nil && cd.WhenWritten != nil && len(k.Checks) == 0 {
			cd.Now = cd.WhenWritten // not checked since it was written
		}
		if cd.Now != nil && cd.Limit != nil && *cd.Limit != 0 && cd.Direction != "" {
			gap := (*cd.Now - *cd.Limit) / math.Abs(*cd.Limit) * 100
			switch {
			case math.Abs(gap) < 0.05:
				cd.GapDisplay = "at its limit"
			case gap > 0:
				cd.GapDisplay = pct(gap) + " above its limit"
			default:
				cd.GapDisplay = pct(-gap) + " below its limit"
			}
		}
		against := ""
		if k.LimitText != "" {
			against = " against a limit of " + k.LimitText
		}
		has := ""
		if k.Now != "" {
			has = ": " + k.Now + against
		}
		switch k.State {
		case desk.Holds:
			cd.Status, cd.Line = "holds", "Within its limit"+has+"."
		case desk.Out:
			cd.Status, cd.Line = "close", "Outside its limit"+has+". It counts as broken if it stays there."
			out = append(out, k.Text)
		case desk.Broken:
			cd.Status, cd.Line = "broken", "Broken"+has+"."
			if k.BrokenAt != nil {
				cd.Line = "Broken on " + day(*k.BrokenAt) + has + "."
			}
			broken = append(broken, k.Text)
		default:
			cd.Line = "Mandate could not check this at the last check."
		}
		th.Conditions = append(th.Conditions, cd)
	}
	state := "holds"
	if len(broken) > 0 {
		state = "broken"
	} else if len(out) > 0 {
		state = "close"
	}
	th.State = &state
	th.Changes = append(th.Changes, n.WhatChanged...)
	for _, v := range c.Versions {
		tv := ThesisVersion{Version: v.Version, WrittenAt: v.WrittenAt, Claim: v.SaidWords, State: "open"}
		switch {
		case v.Current:
			tv.State = "current"
		case v.Result != nil && v.Result.Right:
			tv.State = "right"
		case v.Result != nil:
			tv.State = "wrong"
		}
		th.Versions = append(th.Versions, tv)
	}
	sort.SliceStable(th.Versions, func(i, j int) bool { return th.Versions[i].Version > th.Versions[j].Version })
	fh := &th.ForHolders
	next := ""
	if c.NextUpdateAt != nil {
		next = " Mandate checks again on " + day(*c.NextUpdateAt) + " at " + clock(*c.NextUpdateAt) + "."
	}
	switch {
	case len(broken) > 0:
		fh.Status = "act"
		fh.Line = fmt.Sprintf("%s of the %s Mandate set for %s %s broken. The call no longer stands.", countWord(len(broken)), plural(len(c.Conditions), "condition", "conditions"), sym, hasHave(len(broken)))
		fh.Steps = []string{"Read what broke: " + trimDot(broken[0]) + ".", "Decide whether to keep, cut or sell your " + sym + ".",
			"If a team treasury holds " + sym + ", Mandate suggests the change; a member proposes and approves it in Squads."}
	case len(out) > 0:
		fh.Status = "look"
		fh.Line = fmt.Sprintf("%s of %d conditions on %s is outside its limit. Nothing to do yet, but look at it.%s", countWord(len(out)), len(c.Conditions), sym, next)
		if len(out) > 1 {
			fh.Line = fmt.Sprintf("%s of %d conditions on %s are outside their limits. Nothing to do yet, but look at them.%s", countWord(len(out)), len(c.Conditions), sym, next)
		}
		fh.Steps = []string{"Watch: " + trimDot(out[0]) + "."}
	case len(c.Conditions) > 0:
		fh.Status = "steady"
		fh.Line = fmt.Sprintf("All %d conditions on %s hold. Nothing to do.%s", len(c.Conditions), sym, next)
		if len(c.Conditions) == 1 {
			fh.Line = fmt.Sprintf("The one condition on %s holds. Nothing to do.%s", sym, next)
		}
	}
	return Part{State: Ready, At: n.WrittenAt, DueAt: c.NextUpdateAt}
}

func countWord(n int) string {
	words := []string{"None", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return strconv.Itoa(n) + " " + many
}

func hasHave(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}

func trimDot(s string) string { return strings.TrimRight(strings.TrimSpace(s), ".") }

// written fills the research and valuation sections and says where each
// stands.
func (s *Service) written(ctx context.Context, o *Out, c *desk.Coin, p *Pack, sym string, now time.Time) (Part, Part) {
	none := Part{State: None, Line: "Mandate has not researched " + sym + " in depth yet."}
	// in line, with no time to promise while deep research is not starting
	held := func() (Part, Part) {
		return Part{State: Coming, Line: sym + " is in line for research in depth. Mandate gives no time for it yet."},
			Part{State: Coming, Line: "Mandate values " + sym + " once its research in depth is written."}
	}
	inLine := func() (Part, Part) {
		due := now.Add(30 * time.Minute)
		return Part{State: Coming, DueAt: &due, Line: sym + " is in line for research in depth. Expected by " + clock(due) + "."},
			Part{State: Coming, DueAt: &due, Line: "Mandate values " + sym + " when its research is written. Expected by " + clock(due) + "."}
	}
	if s.Engine == nil {
		return none, Part{State: None, Line: "Mandate values " + sym + " once it has researched it in depth."}
	}
	soon := now.Add(time.Hour).Truncate(time.Hour)
	if c.Research == nil || c.Research.SubjectID == "" {
		if c.Researching {
			if s.Engine.OnHold(ctx) {
				return held()
			}
			return inLine()
		}
		return none, Part{State: None, Line: "Mandate values " + sym + " once it has researched it in depth."}
	}
	f, err := s.Engine.Read(ctx, c.Research.SubjectID)
	if err != nil {
		return Part{State: Coming, DueAt: &soon, Line: "Mandate's written research on " + sym + " cannot be shown right now. The facts on this page are current. It tries again by " + clock(soon) + "."},
			Part{State: Coming, DueAt: &soon, Line: "Mandate's valuation of " + sym + " cannot be shown right now. It tries again by " + clock(soon) + "."}
	}
	written(o, f, p, sym, now)
	writing, stopped := false, false
	if len(f.Dives) > 0 {
		writing = f.Dives[0].Status == "running" || f.Dives[0].Status == "queued"
		stopped = o.Research.Dives[0].State == "stopped"
	}
	writing = writing || c.Researching
	if f.Report != nil {
		at := f.Report.Report.CreatedAt.UTC()
		// No time is given for the next dive: the engine researches a coin
		// again when a condition breaks or its facts change, not by the clock.
		rp := Part{State: Ready, At: &at}
		vp := rp
		if !o.Valuation.Valued {
			// the valuation's own reason ("Mandate can't put a fair value on
			// SOL yet: it was researched before …"), not a generic line
			line := o.Valuation.Line
			if line == "" {
				line = "Mandate's research on " + sym + " did not find enough to value it."
			}
			vp = Part{State: None, At: &at, Line: line}
		}
		return rp, vp
	}
	running := len(f.Dives) > 0 && f.Dives[0].Status == "running"
	if !running && s.Engine.OnHold(ctx) {
		return held()
	}
	switch {
	case writing && !running:
		return inLine()
	case writing:
		due := f.Dives[0].StartedAt.Add(15 * time.Minute)
		if due.Before(now) {
			due = now.Add(5 * time.Minute)
		}
		return Part{State: Gathering, DueAt: &due, Line: "Mandate is researching " + sym + " in depth now. Expected by " + clock(due) + "."},
			Part{State: Gathering, DueAt: &due, Line: "Mandate values " + sym + " when its research is written. Expected by " + clock(due) + "."}
	case stopped:
		// nothing starts it again by itself: Research it now does
		return Part{State: Stopped, Line: "Mandate could not finish its research on " + sym + "."},
			Part{State: Stopped, Line: "Mandate could not value " + sym + " because its research did not finish."}
	}
	// the engine knows the coin but nothing is written or on its way:
	// research in depth starts only when someone presses Research it now
	return none, Part{State: None, Line: "Mandate values " + sym + " once it has researched it in depth."}
}

// suggested are questions Mandate offers, in its own words.
func suggested(o *Out, sym string) []string {
	out := []string{"What would change Mandate's view on " + sym + "?", "What is the biggest risk in holding " + sym + " now?"}
	if o.Onchain.Holders.Top10Share != nil && *o.Onchain.Holders.Top10Share > top10Look {
		out = append(out, "Who are the largest holders of "+sym+", and could they sell?")
	}
	if len(o.Research.Ways) > 0 {
		out = append(out, "What has to happen for the bull case on "+sym+"?")
	}
	return out
}

// conclusions are plain sentences a holder can act on, composed from what
// the page already shows.
func conclusions(o *Out, sym string) []string {
	out := []string{}
	if l := o.Research.View.Line; l != "" {
		out = append(out, l)
	}
	if l := o.Thesis.ForHolders.Line; l != "" {
		out = append(out, l)
	}
	worst := ""
	for _, lvl := range []string{"risk", "look"} {
		for _, c := range o.Onchain.Checks {
			if c.Level == lvl && worst == "" {
				worst = c.Line
			}
		}
	}
	if worst != "" {
		out = append(out, "Watch this: "+worst)
	}
	if w := o.Research.Strength.Word; w != nil && *w == "thin" {
		out = append(out, "The evidence behind this research is thin, so treat it as a first read and not a reason to buy or sell.")
	}
	if l := o.Valuation.Line; l != "" && o.Valuation.FairValueUSD != nil && len(out) < 4 {
		out = append(out, l)
	}
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// history fills the record's history and past calls.
func (s *Service) history(o *Out, c *desk.Coin, row Row, sym string, now time.Time) {
	rec := &o.Record
	bench := o.Thesis.Benchmark
	for _, v := range c.Versions {
		if v.WrittenAt == nil {
			continue
		}
		text := fmt.Sprintf("Mandate wrote its call on %s.", sym)
		if v.Version > 1 {
			text = fmt.Sprintf("Mandate wrote call number %d on %s.", v.Version, sym)
		}
		if v.SaidWords != "" {
			text = strings.TrimRight(text, ".") + ": " + lowerFirst(trimDot(v.SaidWords)) + "."
		}
		rec.History = append(rec.History, HistoryRow{*v.WrittenAt, text})
		if v.Result != nil {
			mark := "wrong"
			if v.Result.Right {
				mark = "right"
			}
			rec.History = append(rec.History, HistoryRow{v.Result.At, fmt.Sprintf("The call of %s was marked %s: %s.", day(*v.WrittenAt), mark, trimDot(v.Result.Words))})
		}
		if v.Current && v.Result == nil {
			continue
		}
		pc := PastCall{WrittenAt: *v.WrittenAt, Line: v.SaidWords, Benchmark: bench, HorizonDays: 7, Outcome: "open"}
		if v.DueAt != nil {
			if d := int(v.DueAt.Sub(*v.WrittenAt).Hours()/24 + 0.5); d > 0 {
				pc.HorizonDays = d
			}
		}
		if v.Result != nil {
			at := v.Result.At
			pc.CheckedAt, pc.ResultLine = &at, v.Result.Words
			pc.Outcome = "wrong"
			if v.Result.Right {
				pc.Outcome = "right"
			}
		}
		rec.PastCalls = append(rec.PastCalls, pc)
	}
	for _, d := range o.Research.Dives {
		switch {
		case d.State == "ready" && d.FinishedAt != nil:
			rec.History = append(rec.History, HistoryRow{*d.FinishedAt, "Mandate finished a deep dive on " + sym + "."})
		case d.State == "stopped" && d.FinishedAt != nil:
			rec.History = append(rec.History, HistoryRow{*d.FinishedAt, "A deep dive on " + sym + " did not finish."})
		}
	}
	if !row.FirstAt.IsZero() && row.Pack != nil {
		rec.History = append(rec.History, HistoryRow{row.FirstAt, "Mandate started reading the facts on " + sym + "."})
	}
	sort.SliceStable(rec.History, func(i, j int) bool { return rec.History[i].At.After(rec.History[j].At) })
	sort.SliceStable(rec.PastCalls, func(i, j int) bool { return rec.PastCalls[i].WrittenAt.After(rec.PastCalls[j].WrittenAt) })
}

// recent lists what happened, newest first.
func recent(o *Out, c *desk.Coin, sym string) []Recent {
	out := []Recent{}
	for _, n := range c.News {
		at, err := time.Parse(time.RFC3339, n.Published)
		if err != nil || news.Noise(n.Title) {
			continue // an article with no date cannot be placed; a price converter is not news
		}
		src := &Source{Name: n.Publisher, Kind: "news"}
		if u := httpURL(n.URL); u != "" {
			src.URL = &u
		}
		if src.Name == "" {
			src.Name = sourceName(n.URL)
		}
		out = append(out, Recent{At: at, Kind: "news", Text: n.Title, Source: src})
	}
	for _, e := range c.Events {
		text := e.Head
		if e.Text != "" {
			text = strings.TrimSpace(e.Head + " " + e.Text)
		}
		out = append(out, Recent{At: e.At, Kind: "condition", Text: text})
	}
	for _, h := range o.Record.History {
		if strings.Contains(h.Text, "started reading") {
			continue
		}
		out = append(out, Recent{At: h.At, Kind: "research", Text: h.Text})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

// Handler serves GET /api/coin/{q}/research. Any other request goes to next.
func (s *Service) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method == http.MethodGet && p == "/api/coin/broken" && r.URL.Query().Has("mints") {
			s.broken(w, r)
			return
		}
		if r.Method != http.MethodGet || !strings.HasPrefix(p, "/api/coin/") || !strings.HasSuffix(p, "/research") {
			next.ServeHTTP(w, r)
			return
		}
		q := strings.TrimSuffix(strings.TrimPrefix(p, "/api/coin/"), "/research")
		if len(q) > 64 || strings.TrimSpace(q) == "" || strings.Contains(q, "/") {
			problem(w, http.StatusBadRequest, "bad_coin", "That is not a coin's ticker or address.")
			return
		}
		out, err := s.Research(r.Context(), q)
		switch {
		case errors.Is(err, ErrNotFound):
			problem(w, http.StatusNotFound, "not_found", "Mandate found no Solana coin by that name or address.")
		case err != nil:
			log.Printf("coin research: %v", err)
			problem(w, http.StatusBadGateway, "source", "Mandate could not open this coin's research just now. Try again in a minute.")
		default:
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "public, max-age=30")
			_ = json.NewEncoder(w).Encode(out)
		}
	})
}

func problem(w http.ResponseWriter, code int, kind, sentence string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": kind, "sentence": sentence})
}

// priceFloor is the price at which a condition on the price breaks: one on
// the price itself, or on how far it stands above its 52-week low.
func priceFloor(o *Out, sym string) {
	find := func(of string, cs []Condition) bool {
		for _, c := range cs {
			if c.Limit == nil || c.Status == "broken" {
				continue
			}
			var usd float64
			switch {
			case c.Measure == "price_usd" || c.Measure == "price.usd":
				usd = *c.Limit
			case strings.Contains(c.Measure, "pct_from_52w_low") && o.Price.Low52 != nil:
				usd = *o.Price.Low52 * (1 + *c.Limit/100)
			default:
				continue
			}
			if usd <= 0 {
				continue
			}
			d := price(&usd)
			o.Price.Floor = &PriceFloor{USD: usd, Display: d, Of: of, ID: c.ID,
				Line: "Below " + d + " a condition on " + sym + "'s price breaks."}
			return true
		}
		return false
	}
	if !find("thesis", o.Thesis.Conditions) {
		find("view", o.Research.View.Conditions)
	}
}

// leads gives every ready section the one sentence that leads it.
func leads(o *Out, sym string) {
	set := func(k, line string) {
		p, ok := o.Sections[k]
		if !ok || p.State != Ready || p.Line != "" || line == "" {
			return
		}
		p.Line = line
		o.Sections[k] = p
	}
	fig := func(fs []Figure, key string) string {
		for _, f := range fs {
			if f.Key == key {
				return f.Display
			}
		}
		return ""
	}
	// overview
	if mc := fig(o.Overview.Figures, "market_cap"); mc != "" {
		l := sym + " is worth " + mc + " in all"
		if r := fig(o.Overview.Figures, "rank"); r != "" {
			l += ", " + lowerFirst(r) + " among all coins"
		}
		set("overview", l+".")
	}
	// price
	if o.Price.USD != nil {
		l := sym + " trades at " + price(o.Price.USD)
		if ch := o.Price.ChangePct["7d"]; ch != nil {
			switch {
			case *ch > 0.05:
				l += ", up " + pct(*ch) + " in 7 days"
			case *ch < -0.05:
				l += ", down " + pct(-*ch) + " in 7 days"
			default:
				l += ", level over 7 days"
			}
		}
		set("price", l+".")
	}
	set("thesis", o.Thesis.ForHolders.Line)
	if len(o.Research.Conclusions) > 0 {
		set("research", o.Research.Conclusions[0])
	} else {
		set("research", o.Research.View.Line)
	}
	set("valuation", firstSentence(o.Valuation.Line))
	set("questions", "Ask Mandate anything about "+sym+"; it answers from this research.")
	// on-chain: the worst check leads
	risk, look := 0, 0
	for _, c := range o.Onchain.Checks {
		switch c.Level {
		case "risk":
			risk++
		case "look":
			look++
		}
	}
	if n := len(o.Onchain.Checks); n > 0 {
		switch {
		case risk > 0:
			verb := "show"
			if risk == 1 {
				verb = "shows"
			}
			set("onchain", fmt.Sprintf("%d of Mandate's %d on-chain checks on %s %s a risk.", risk, n, sym, verb))
		case look > 0:
			are := "are"
			if look == 1 {
				are = "is"
			}
			set("onchain", fmt.Sprintf("%d of Mandate's %d on-chain checks on %s %s worth a look; none shows a risk.", look, n, sym, are))
		case n == 2:
			set("onchain", "Both of Mandate's on-chain checks on "+sym+" pass.")
		case n == 1:
			set("onchain", "Mandate's one on-chain check on "+sym+" passes.")
		default:
			set("onchain", fmt.Sprintf("All %d of Mandate's on-chain checks on %s pass.", n, sym))
		}
	}
	if n := len(o.Recent); n > 0 {
		set("recent", fmt.Sprintf("%d things happened on %s lately, newest first.", n, sym))
	}
	opened, all := 0, 0
	for _, s := range o.Record.Sources {
		opened, all = opened+s.Opened, all+s.Count
	}
	if all > 0 {
		set("record", fmt.Sprintf("Mandate opened %d of the %d pages and reads behind this itself.", opened, all))
	}
}

// firstSentence is s up to its first full stop.
func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
}

func sumConditions(sym string, sets ...[]Condition) ConditionsSum {
	var c ConditionsSum
	for _, set := range sets {
		for _, k := range set {
			c.Total++
			switch k.Status {
			case "broken":
				c.Broken++
			case "close":
				c.Close++
			case "holds", "holding":
				c.Holding++
			default:
				c.NotChecked++
			}
		}
	}
	switch {
	case c.Total == 0:
		c.State = "none"
		return c
	case c.Broken > 0:
		c.State = "broken"
		c.Line = fmt.Sprintf("%d of the %d conditions on %s broke.", c.Broken, c.Total, sym)
	case c.Close > 0:
		c.State = "close"
		c.Line = fmt.Sprintf("%d of the %d conditions on %s is close to its limit; none has broken.", c.Close, c.Total, sym)
		if c.Close > 1 {
			c.Line = fmt.Sprintf("%d of the %d conditions on %s are close to their limits; none has broken.", c.Close, c.Total, sym)
		}
	case c.Holding == 0:
		c.State = "unchecked"
		c.Line = fmt.Sprintf("None of the %d conditions on %s has been checked yet.", c.Total, sym)
	default:
		c.State = "holds"
		c.Line = fmt.Sprintf("%d of the %d conditions on %s hold; none has broken.", c.Holding, c.Total, sym)
		if c.NotChecked > 0 {
			c.Line = fmt.Sprintf("%d of the %d conditions on %s hold and %d wait for their first check; none has broken.", c.Holding, c.Total, sym, c.NotChecked)
		}
	}
	return c
}

// BrokenRow is one condition on a coin that broke or is close to breaking.
type BrokenRow struct {
	Mint      string    `json:"mint"`
	Symbol    string    `json:"symbol"`
	Of        string    `json:"of"`    // thesis: the week's note; view: the longer view
	State     string    `json:"state"` // broken, close
	Condition Condition `json:"condition"`
	Claim     string    `json:"thesis_claim"`
	// Line is what a team's signers read on the proposal: what broke, and
	// that the treasury's holding wants a look. Mandate names no trade.
	Line string `json:"line"`
}

// maxBrokenMints is how many coins one read may name.
const maxBrokenMints = 40

// broken serves GET /api/coin/broken?mints=a,b,c: for a treasury's (or a
// wallet's) coins, every condition that broke, and every one close to it.
// A coin Mandate has not read yet is enrolled for its facts, like any coin
// someone opens; no AI work is started here.
func (s *Service) broken(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Broken    []BrokenRow `json:"broken"`
		Close     []BrokenRow `json:"close"`
		Read      int         `json:"coins_read"`
		NoNote    []string    `json:"no_research"`
		CheckedAt time.Time   `json:"checked_at"`
	}{Broken: []BrokenRow{}, Close: []BrokenRow{}, NoNote: []string{}, CheckedAt: s.now()}
	seen := map[string]bool{}
	for _, m := range strings.Split(r.URL.Query().Get("mints"), ",") {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] || len(m) > 64 {
			continue
		}
		seen[m] = true
		if len(seen) > maxBrokenMints {
			problem(w, http.StatusBadRequest, "too_many", fmt.Sprintf("Ask about at most %d coins at a time.", maxBrokenMints))
			return
		}
		o, err := s.Research(r.Context(), m)
		if err != nil {
			out.NoNote = append(out.NoNote, m)
			continue
		}
		out.Read++
		sym := o.Coin.Symbol
		if o.AllConditions.Total == 0 {
			out.NoNote = append(out.NoNote, m)
			continue
		}
		claim := o.Thesis.Claim
		for of, set := range map[string][]Condition{"thesis": o.Thesis.Conditions, "view": o.Research.View.Conditions} {
			for _, c := range set {
				row := BrokenRow{Mint: o.Coin.Mint, Symbol: sym, Of: of, State: c.Status, Condition: c, Claim: claim}
				what := strings.TrimSuffix(c.Text, ".")
				switch c.Status {
				case "broken":
					row.Line = "A condition on " + sym + " broke: " + what + ". Look at the treasury's " + sym + "."
					out.Broken = append(out.Broken, row)
				case "close":
					row.Line = "A condition on " + sym + " is close to breaking: " + what + "."
					out.Close = append(out.Close, row)
				}
			}
		}
	}
	rank := map[string]int{"must_hold": 0, "structural": 1, "watch": 2, "": 3}
	for _, rows := range [][]BrokenRow{out.Broken, out.Close} {
		sort.SliceStable(rows, func(i, j int) bool { return rank[rows[i].Condition.Weight] < rank[rows[j].Condition.Weight] })
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// valueCut is how far, in percent, a price may stand from Mandate's value
// and still be called close to it.
const valueCut = 10.0

// valueToday measures the gap between Mandate's value for the coin and
// today's price, where the engine measured it against the price on the day
// the valuation was written, and words it from that gap.
func valueToday(o *Out, sym string) {
	v := &o.Valuation
	if v.FairValueUSD == nil || o.Price.USD == nil || *o.Price.USD <= 0 || *v.FairValueUSD <= 0 {
		return
	}
	gap := math.Round((*v.FairValueUSD / *o.Price.USD - 1)*1000) / 10
	v.GapPct = &gap
	word, head := "fair", "Priced close to what Mandate thinks it is worth"
	switch {
	case gap > valueCut:
		word, head = "cheap", "Priced below what Mandate thinks it is worth"
	case gap < -valueCut:
		word, head = "dear", "Priced above what Mandate thinks it is worth"
	}
	v.Word = &word
	v.Line = fmt.Sprintf("%s: about %s against %s today.", head, price(v.FairValueUSD), price(o.Price.USD))
	if v.LowUSD != nil && v.HighUSD != nil {
		v.Line += fmt.Sprintf(" The range is %s to %s.", price(v.LowUSD), price(v.HighUSD))
		if *v.LowUSD > 0 && *v.HighUSD / *v.LowUSD > 3 {
			v.Line += " That range is wide, so read the value as a rough guide."
		}
	}
	if v.WrittenAt != nil {
		v.Line += " Mandate set this value on " + v.WrittenAt.UTC().Format("2 Jan") + "."
	}
}

// noteWhy is a note condition's why with its day when it calls a figure
// current (the note's own day, since the page prints a fresher now).
func noteWhy(why string, at *time.Time) string {
	if at == nil {
		return plainTerms(why)
	}
	return asWritten(plainTerms(why), *at)
}
