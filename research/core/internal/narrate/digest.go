package narrate

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Counts are the headline's numbers: narrate.CountsFrom folds them from the
// window's events and the ledger's figure for the UTC day.
type Counts struct {
	Candidates int     `json:"candidates"`
	Scouted    int     `json:"scouted"`
	Researched int     `json:"researched"`
	SpentUSD   float64 `json:"spent_usd"`
	NeedsYou   int     `json:"needs_you"`
}

// Mark is the one highlighter mark: which ranked line (counted from 1) and
// which entity name inside it the console wraps.
type Mark struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Link is the one underlined link inside the digest body.
type Link struct {
	Line int    `json:"line"`
	Text string `json:"text"`
	Href string `json:"href"`
}

// FooterLink is one of the digest footer's fixed links.
type FooterLink struct {
	Text string `json:"text"`
	Href string `json:"href"`
}

// Note is the rendered desk note. On the wire Lines is "sentences"; the
// console reads Mark and Link as sent and never derives them.
type Note struct {
	Label    string       `json:"label"`
	Headline string       `json:"headline"`
	Quiet    bool         `json:"quiet"`
	Lines    []Row        `json:"sentences"`
	Footer   []FooterLink `json:"footer"`
	Mark     *Mark        `json:"mark"`
	Link     *Link        `json:"link"`
}

// Text is the note as plain text: label, headline, ranked lines and the
// footer joined with newlines, with no brackets and no markup. The quiet
// note is its one headline line.
func (n Note) Text() string {
	if n.Quiet {
		return n.Headline
	}
	parts := []string{}
	if n.Label != "" {
		parts = append(parts, n.Label)
	}
	parts = append(parts, n.Headline)
	for _, l := range n.Lines {
		parts = append(parts, l.Sentence)
	}
	if len(n.Footer) > 0 {
		var texts []string
		for _, f := range n.Footer {
			texts = append(texts, f.Text)
		}
		parts = append(parts, strings.Join(texts, Separator))
	}
	return strings.Join(parts, "\n")
}

// Needs is the headline's last sentence.
func Needs(n int) string {
	switch n {
	case 0:
		return "No action items"
	case 1:
		return "One action item"
	}
	return fmt.Sprintf("%d action items", n)
}

// Quiet is the headline when nothing happened.
func Quiet(since, nextFeed time.Time) string {
	return fmt.Sprintf("Quiet since %s. The next feed check is at %s.", ClockOrDate(since, nextFeed), Clock(nextFeed))
}

// Headline renders "Since 08:10 Mandate looked at 61 candidates,
// scouted 6, researched 2, and spent $4.92. One needs you." A clause whose
// count is 0 is dropped; the spend clause stays; with every count at 0 and
// nothing spent it is the quiet form.
func Headline(since time.Time, c Counts, nextFeed time.Time) string {
	return headline(ClockOrDate(since, nextFeed), since, c, nextFeed)
}

func headline(from string, since time.Time, c Counts, nextFeed time.Time) string {
	var clauses []string
	if c.Candidates > 0 {
		clauses = append(clauses, "looked at "+plural(c.Candidates, "idea"))
	}
	if c.Scouted > 0 {
		clauses = append(clauses, fmt.Sprintf("screened %d", c.Scouted))
	}
	if c.Researched > 0 {
		clauses = append(clauses, fmt.Sprintf("researched %d", c.Researched))
	}
	if len(clauses) == 0 && c.SpentUSD == 0 {
		return Quiet(since, nextFeed)
	}
	spend := "spent " + FormatUSD(c.SpentUSD)
	var body string
	switch len(clauses) {
	case 0:
		body = spend
	case 1:
		body = clauses[0] + " and " + spend
	default:
		body = strings.Join(clauses, ", ") + ", and " + spend
	}
	return fmt.Sprintf("Since %s we %s. %s.", from, body, Needs(c.NeedsYou))
}

// MaxLines is the most ranked sentences a digest renders.
const MaxLines = 7

// ranked is one candidate digest line before ordering.
type ranked struct {
	row  Row
	rank int
	cost float64
	at   time.Time
	// entities named in the sentence, in sentence order, each with the
	// Needs you key it would carry and the href of its target
	names []named
}

type named struct {
	text, need, href string
	failedBundle     bool
	provider         bool
}

// Digest renders the desk note from the collapsed rows in the window: the
// micro-label, the headline, one to seven ranked sentences in the rank
// table's order (within a rank, cost descending then time ascending), and
// the footer. It carries no spend line: Home's two spend numbers belong to
// the ledger's spend block. Mark and Link sit on the entity name of the
// highest-ranked sentence whose entity still has an open Needs you row.
func Digest(rows []Row, marker time.Time, c Counts, nextFeed time.Time, firstVisit bool) Note {
	n := Note{Label: "SINCE YOU LOOKED · " + ClockOrDate(marker, nextFeed), Headline: Headline(marker, c, nextFeed),
		Footer: []FooterLink{{Text: "Money", Href: "/money"}, {Text: "Research", Href: "/research"}}}
	if firstVisit {
		n.Label = "SINCE START · " + ClockOrDate(marker, nextFeed)
	}
	if strings.HasPrefix(n.Headline, "Quiet since") {
		return Note{Headline: n.Headline, Quiet: true}
	}
	flat := flatten(rows)
	by := map[events.Verb][]Row{}
	for _, r := range flat {
		by[r.Verb] = append(by[r.Verb], r)
	}
	var cands []ranked
	cands = append(cands, errorLines(by[events.Errored])...)
	cands = append(cands, cooldownLines(by[events.CooledDown], by[events.Released], by[events.Retried])...)
	cands = append(cands, stopLines(by[events.Stopped], notControls(by[events.Resumed]))...)
	cands = append(cands, topUpLines(by[events.ToppedUp])...)
	if l, ok := bundlesLine(by[events.Finished], by[events.Synthesised]); ok {
		cands = append(cands, l)
	}
	if l, ok := runningLine(by[events.Started], by[events.Finished], by[events.Errored]); ok {
		cands = append(cands, l)
	}
	if l, ok := scoutsLine(by[events.Scouted]); ok {
		cands = append(cands, l)
	}
	if l, ok := gateLine(by[events.FailedGate], by[events.Sighted]); ok {
		cands = append(cands, l)
	}
	if l, ok := sightingsLine(by[events.Sighted]); ok {
		cands = append(cands, l)
	}
	cands = append(cands, operatorLines(by[events.Promoted], by[events.Vetoed], by[events.Released], by[events.Cancelled])...)
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.cost != b.cost {
			return a.cost > b.cost
		}
		return a.at.Before(b.at)
	})
	if len(cands) > MaxLines {
		cands = cands[:MaxLines]
	}
	end := marker
	for _, r := range flat {
		if r.At.After(end) {
			end = r.At
		}
	}
	open := map[string]bool{}
	for _, need := range OpenNeeds(flat, end) {
		open[need.Key()] = true
	}
	for i, cand := range cands {
		n.Lines = append(n.Lines, cand.row)
		for _, nm := range cand.names {
			if nm.need != "" && open[nm.need] && n.Mark == nil {
				n.Mark = &Mark{Line: i + 1, Text: nm.text}
				n.Link = &Link{Line: i + 1, Text: nm.text, Href: NeedHref(nm.need)}
			}
		}
	}
	if n.Link == nil {
		for _, want := range []func(named) bool{func(x named) bool { return x.failedBundle }, func(x named) bool { return x.provider }} {
			for i, cand := range cands {
				for _, nm := range cand.names {
					if n.Link == nil && want(nm) && nm.href != "" {
						n.Link = &Link{Line: i + 1, Text: nm.text, Href: nm.href}
					}
				}
			}
		}
	}
	return n
}

// Away turns a fresh note into the away form, for a marker older than the
// seven day cap: the label names the day the window starts, the headline
// opens with that day, and the footer gains the link to the older Activity log.
func Away(n Note, since time.Time, c Counts, nextFeed time.Time) Note {
	if n.Quiet {
		return n
	}
	day := fmt.Sprintf("%d %s", since.UTC().Day(), since.UTC().Format("Jan"))
	n.Label = "LAST 7 DAYS · SINCE " + strings.ToUpper(day)
	n.Headline = headline(day, since, c, nextFeed)
	n.Footer = append(n.Footer, FooterLink{Text: "Open the Activity log before " + day, Href: "/tape?before=" + since.UTC().Format("2006-01-02")})
	return n
}

// flatten expands bursts back into their rows.
func flatten(rows []Row) []Row {
	var out []Row
	for _, r := range rows {
		if r.Burst > 0 {
			out = append(out, r.Rows...)
			continue
		}
		out = append(out, r)
	}
	return out
}

func line(sentence string, verb events.Verb, entity, id string) Row {
	s, d := assemble(sentence, "", "", "")
	return Row{Sentence: s, Detail: d, Verb: verb, Entity: entity, EntityID: id}
}

func costSum(rows []Row) (float64, bool, bool) {
	sum, known, unpriced := 0.0, false, false
	for _, r := range rows {
		if r.costUnpr {
			unpriced = true
		}
		if r.costKnown {
			sum += r.costValue
			known = true
		}
	}
	return sum, known, unpriced
}

// moneyClause is ", $x" for a known sum, ", unpriced" when any row is
// unpriced, and nothing when no row carries a cost.
func moneyClause(sum float64, known, unpriced bool) string {
	switch {
	case unpriced:
		return ", unpriced"
	case known:
		return ", " + FormatUSD(sum)
	}
	return ""
}

func bundleSubject(r Row) string {
	p := payload(r.payloadRef)
	subj := subjectOf(Event{Entity: r.Entity, EntityID: r.EntityID, Actor: r.Actor}, p)
	if subj == "n/a" {
		if i := strings.Index(r.Actor, " on "); i > 0 {
			subj = r.Actor[i+4:]
		}
	}
	return subj
}

// subjectKey is the Needs you key of a subject: its id when the payload
// carries one, else its display name.
func subjectKey(r Row) string {
	p := payload(r.payloadRef)
	if id := p.str("subject_id"); id != "" {
		return id
	}
	if r.Entity == "subject" && r.EntityID != "" {
		return r.EntityID
	}
	return bundleSubject(r)
}

// errorLines, rank 1: one line per failed bundle up to three, "Bundle
// {bundle} on {subject} failed at {role} ({cause}), ${x}."; from four, "{n}
// bundles failed ({A}, {B} and {k} more), ${x}." A role failure has no line
// of its own; its bundle's line or the retry clause carries it.
func errorLines(errored []Row) []ranked {
	var bundles []Row
	for _, r := range errored {
		if r.Entity == "bundle" || strings.HasPrefix(r.Actor, deepDiveActor) {
			bundles = append(bundles, r)
		}
	}
	if len(bundles) == 0 {
		return nil
	}
	href := func(r Row) string { return "/deep-dives/" + r.EntityID }
	if len(bundles) <= 3 {
		var out []ranked
		for _, r := range bundles {
			sum, known, unpriced := costSum([]Row{r})
			l := line(r.Sentence+moneyClause(sum, known, unpriced)+".", events.Errored, r.Entity, r.EntityID)
			l.Error, l.Actor = true, r.Actor
			label := r.Actor
			if !strings.HasPrefix(label, deepDiveActor) {
				label = bundlePrefix(Event{Entity: r.Entity, EntityID: r.EntityID}, payload(r.payloadRef), "", bundleSubject(r))
			}
			out = append(out, ranked{row: l, rank: 1, cost: sum, at: r.At,
				names: []named{{text: strings.TrimPrefix(strings.SplitN(label, " on ", 2)[0], deepDiveActor), href: href(r), failedBundle: true}}})
		}
		return out
	}
	sum, known, unpriced := costSum(bundles)
	var names []string
	for _, r := range bundles {
		names = append(names, bundleSubject(r))
	}
	core := fmt.Sprintf("%d deep dives failed (%s and %d more)", len(bundles), strings.Join(names[:2], ", "), len(names)-2)
	l := line(core+moneyClause(sum, known, unpriced)+".", events.Errored, bundles[0].Entity, bundles[0].EntityID)
	l.Error = true
	return []ranked{{row: l, rank: 1, cost: sum, at: bundles[0].At, names: []named{{text: names[0], href: href(bundles[0]), failedBundle: true}}}}
}

// responsesPhrase is "three 529 responses" for a cooldown's count and code.
func responsesPhrase(count int, code string) string {
	if count < 1 {
		count = 1
	}
	word := "responses"
	if count == 1 {
		word = "response"
	}
	return fmt.Sprintf("%s %s %s", countWord(count), code, word)
}

// cooldownLines, rank 1: a provider still cooling, "{provider} has been on
// cooldown since {hh:mm} ({count} {code} responses); {n} runs fell back to
// {provider}, ${x}."; one released inside the window, "{provider} was on
// cooldown {hh:mm} to {hh:mm} (...)"; retries with no cooldown in the
// window, "{n} runs retried on {provider} after {failed provider} errors,
// ${x}."
func cooldownLines(cooled, released, retried []Row) []ranked {
	var out []ranked
	seen := map[string]bool{}
	retriedFrom := func(provider string) []Row {
		var rs []Row
		for _, t := range retried {
			if events.ProviderName(payload(t.payloadRef).str("failed_provider")) == provider {
				rs = append(rs, t)
			}
		}
		return rs
	}
	for _, r := range cooled {
		prov := r.Actor
		if seen[prov] {
			continue
		}
		seen[prov] = true
		count, code := 0, ""
		var phrase string
		for _, c := range cooled {
			if c.Actor != prov {
				continue
			}
			p := payload(c.payloadRef)
			n, _ := p.num("count")
			if n == 0 {
				n = 1
			}
			count += int(n)
			if code == "" && codeOf(p) != "error" {
				code = codeOf(p)
			}
			if phrase == "" {
				phrase = responses(p)
			}
		}
		state := fmt.Sprintf("%s has been on cooldown since %s", prov, Clock(r.At))
		for _, rel := range released {
			if rel.At.After(r.At) && providerOf(Event{Entity: rel.Entity, EntityID: rel.EntityID}, payload(rel.payloadRef)) == prov {
				state = fmt.Sprintf("%s was on cooldown %s to %s", prov, Clock(r.At), Clock(rel.At))
				break
			}
		}
		after := phrase
		if code != "" {
			after = responsesPhrase(count, code)
		}
		core := state
		if after != "" {
			core += " (" + after + ")"
		}
		rs := retriedFrom(prov)
		sum, known, unpriced := costSum(rs)
		if len(rs) > 0 {
			to := events.ProviderName(payload(rs[0].payloadRef).str("provider"))
			core += fmt.Sprintf("; %s fell back to %s", plural(len(rs), "run"), to) + moneyClause(sum, known, unpriced)
		}
		key := ""
		if p := payload(r.payloadRef); p.str("provider") != "" {
			key = "release:" + strings.ToLower(p.str("provider"))
		} else if r.Entity == "provider" {
			key = "release:" + strings.ToLower(r.EntityID)
		}
		out = append(out, ranked{row: line(core+".", events.CooledDown, "provider", r.EntityID), rank: 1, cost: sum, at: r.At,
			names: []named{{text: prov, need: key, href: "/ops#provider-" + strings.ToLower(r.EntityID), provider: true}}})
	}
	// retries whose failed provider never cooled down in the window
	groups := map[string][]Row{}
	var order []string
	for _, t := range retried {
		p := payload(t.payloadRef)
		failed := events.ProviderName(p.str("failed_provider"))
		if seen[failed] {
			continue
		}
		key := events.ProviderName(p.str("provider")) + "|" + failed
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], t)
	}
	for _, key := range order {
		rs := groups[key]
		parts := strings.SplitN(key, "|", 2)
		sum, known, unpriced := costSum(rs)
		core := fmt.Sprintf("%s retried on %s after %s errors", plural(len(rs), "run"), parts[0], parts[1]) + moneyClause(sum, known, unpriced)
		out = append(out, ranked{row: line(core+".", events.Retried, "", ""), rank: 1, cost: sum, at: rs[0].At})
	}
	return out
}

// stopLines, rank 2: the budget stop, "Budget stopped Mandate at
// {hh:mm} (daily cap ${cap} reached, ${spent} spent)."; the operator's,
// "You stopped Mandate at {hh:mm} and resumed at {hh:mm}." or, not yet
// resumed, "You stopped Mandate at {hh:mm}; {n} queued jobs dropped."
func stopLines(stopped, resumed []Row) []ranked {
	var out []ranked
	for _, r := range stopped {
		p := payload(r.payloadRef)
		var core, need string
		if r.Actor == events.ActorBudget {
			cap, _ := p.num("cap_usd")
			spent, _ := p.num("spent_usd")
			core = fmt.Sprintf("Budget stopped everything at %s (daily cap %s reached, %s spent)", Clock(r.At), FormatUSD(cap), FormatUSD(spent))
			need = "budget:budget"
		} else {
			core = fmt.Sprintf("You stopped everything at %s", Clock(r.At))
			resumedAt := time.Time{}
			for _, s := range resumed {
				if s.At.After(r.At) {
					resumedAt = s.At
					break
				}
			}
			if !resumedAt.IsZero() {
				core += " and resumed at " + Clock(resumedAt)
			} else {
				q, _ := p.num("queued")
				core += "; " + plural(int(q), "queued job") + " dropped"
			}
		}
		var names []named
		if need != "" {
			names = []named{{text: "Budget", need: need}}
		}
		out = append(out, ranked{row: line(core+".", events.Stopped, r.Entity, r.EntityID), rank: 2, at: r.At, names: names})
	}
	return out
}

// topUpLines, rank 2: "You topped up {provider} by ${amount} at {hh:mm}
// (balance ${balance})."
func topUpLines(rows []Row) []ranked {
	var out []ranked
	for _, r := range rows {
		p := payload(r.payloadRef)
		a, _ := p.num("amount_usd")
		prov := providerOf(Event{Entity: r.Entity, EntityID: r.EntityID}, p)
		core := fmt.Sprintf("You topped up %s by %s at %s", prov, FormatUSD(a), Clock(r.At))
		if b, ok := p.num("balance_usd"); ok {
			core += " (balance " + FormatUSD(b) + ")"
		}
		out = append(out, ranked{row: line(core+".", events.ToppedUp, r.Entity, r.EntityID), rank: 2, at: r.At})
	}
	return out
}

// bundlesLine, rank 3: "Researched {A} and {B}, ${x}: {A} {score}
// {direction}, {B} {score} {direction}." A and B by score descending, ties
// by finish time ascending; ${x} sums every finished bundle.
func bundlesLine(finished, synthesised []Row) (ranked, bool) {
	if len(finished) == 0 {
		return ranked{}, false
	}
	type item struct {
		subject, key, direction string
		score                   float64
		hasScore                bool
		at                      time.Time
	}
	var items []item
	index := map[string]int{}
	for _, r := range finished {
		subj := bundleSubject(r)
		p := payload(r.payloadRef)
		it := item{subject: subj, key: "promote:" + subjectKey(r), at: r.At}
		if s, ok := p.num("score"); ok {
			it.score, it.hasScore = s, true
		}
		it.direction = p.str("direction")
		for _, s := range synthesised {
			sp := payload(s.payloadRef)
			if subjectOf(Event{Entity: s.Entity, EntityID: s.EntityID}, sp) != subj {
				continue
			}
			if v, ok := sp.num("score"); ok {
				it.score, it.hasScore = v, true
			}
			if d := sp.str("direction"); d != "" {
				it.direction = d
			}
		}
		if i, ok := index[subj]; ok {
			items[i] = it // a later finished on the same subject replaces it
			continue
		}
		index[subj] = len(items)
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].score != items[j].score {
			return items[i].score > items[j].score
		}
		return items[i].at.Before(items[j].at)
	})
	sum, known, unpriced := costSum(finished)
	verdict := func(it item, withName bool) string {
		if !it.hasScore {
			return ""
		}
		v := fmt.Sprintf("%d", int(math.Round(it.score)))
		if it.direction != "" {
			v += " " + it.direction
		}
		if withName {
			v = it.subject + " " + v
		}
		return v
	}
	var core string
	var verdicts []string
	switch len(items) {
	case 1:
		core = "Researched " + items[0].subject
		verdicts = append(verdicts, verdict(items[0], false))
	case 2:
		core = "Researched " + items[0].subject + " and " + items[1].subject
		verdicts = append(verdicts, verdict(items[0], true), verdict(items[1], true))
	default:
		core = fmt.Sprintf("Researched %s, %s and %d more", items[0].subject, items[1].subject, len(items)-2)
		verdicts = append(verdicts, verdict(items[0], true), verdict(items[1], true))
	}
	core += moneyClause(sum, known, unpriced)
	var vs []string
	for _, v := range verdicts {
		if v != "" {
			vs = append(vs, v)
		}
	}
	s, d := assemble(core, ": ", strings.Join(vs, ", "), "")
	if d == "" {
		s += "."
	}
	var names []named
	for i, it := range items {
		if i < 2 {
			names = append(names, named{text: it.subject, need: it.key})
		}
	}
	return ranked{row: Row{Sentence: s, Detail: d, Verb: events.Finished, Entity: finished[0].Entity, EntityID: finished[0].EntityID},
		rank: 3, cost: sum, at: finished[0].At, names: names}, true
}

// runningLine, rank 3: bundles started in the window with no finished and
// no failed row, "Still running: {n} bundles on {A} and {B}." The started
// rows carry no ledger rows, so no figure is printed.
func runningLine(started, finished, errored []Row) (ranked, bool) {
	ended := map[string]bool{}
	for _, r := range append(append([]Row{}, finished...), errored...) {
		ended[bundleOf(Event{Entity: r.Entity, EntityID: r.EntityID}, payload(r.payloadRef))] = true
	}
	var subjects []string
	var first time.Time
	for _, r := range started {
		b := bundleOf(Event{Entity: r.Entity, EntityID: r.EntityID}, payload(r.payloadRef))
		if ended[b] {
			continue
		}
		if first.IsZero() {
			first = r.At
		}
		subjects = append(subjects, subjectOf(Event{Entity: r.Entity, EntityID: r.EntityID}, payload(r.payloadRef)))
	}
	if len(subjects) == 0 {
		return ranked{}, false
	}
	var core string
	switch len(subjects) {
	case 1:
		core = "Still running: 1 deep dive on " + subjects[0]
	case 2:
		core = fmt.Sprintf("Still running: 2 deep dives on %s and %s", subjects[0], subjects[1])
	default:
		core = fmt.Sprintf("Still running: %d deep dives on %s, %s and %d more", len(subjects), subjects[0], subjects[1], len(subjects)-2)
	}
	return ranked{row: line(core+".", events.Started, "", ""), rank: 3, at: first}, true
}

// scoutsLine, rank 4: "Scouted {n} candidates, ${x}: {a} strong, {b} fair,
// {c} weak." zero bands dropped.
func scoutsLine(scouted []Row) (ranked, bool) {
	if len(scouted) == 0 {
		return ranked{}, false
	}
	bands := map[string]int{}
	for _, r := range scouted {
		bands[r.reason]++
	}
	sum, known, unpriced := costSum(scouted)
	core := "Screened " + plural(len(scouted), "idea") + moneyClause(sum, known, unpriced)
	var parts []string
	for _, b := range []string{"strong", "fair", "weak"} {
		if bands[b] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", bands[b], b))
		}
	}
	s, d := assemble(core, ": ", strings.Join(parts, ", "), "")
	if d == "" {
		s += "."
	}
	return ranked{row: Row{Sentence: s, Detail: d, Verb: events.Scouted}, rank: 4, cost: sum, at: scouted[0].At}, true
}

// gateLine, rank 5: "Gate rejected {n} of {m} candidates ({a} on {reason},
// {b} on {reason}, and {c} more)." m is the sightings in the window; the
// gate cannot cost, so no figure.
func gateLine(failed, sighted []Row) (ranked, bool) {
	if len(failed) == 0 {
		return ranked{}, false
	}
	m := len(sighted)
	if m < len(failed) {
		m = len(failed)
	}
	core := fmt.Sprintf("Gate rejected %d of %s", len(failed), plural(m, "idea"))
	s, d := assemble(core, " (", reasons(failed, true), "")
	s += "."
	return ranked{row: Row{Sentence: s, Detail: d, Verb: events.FailedGate}, rank: 5, at: failed[0].At}, true
}

// sightingsLine, rank 6: "Sighted {n} candidates from {feed} and {m} from
// {feed}." feeds by count descending, two named, then "and {k} from {j}
// more feeds".
func sightingsLine(sighted []Row) (ranked, bool) {
	if len(sighted) == 0 {
		return ranked{}, false
	}
	feeds := map[string]int{}
	var order []string
	for _, r := range sighted {
		if _, ok := feeds[r.Actor]; !ok {
			order = append(order, r.Actor)
		}
		feeds[r.Actor]++
	}
	sort.SliceStable(order, func(i, j int) bool { return feeds[order[i]] > feeds[order[j]] })
	core := fmt.Sprintf("Sighted %s from %s", plural(feeds[order[0]], "idea"), order[0])
	switch {
	case len(order) == 2:
		core += fmt.Sprintf(" and %d from %s", feeds[order[1]], order[1])
	case len(order) > 2:
		rest := 0
		for _, f := range order[2:] {
			rest += feeds[f]
		}
		core += fmt.Sprintf(", %d from %s and %d from %d more feeds", feeds[order[1]], order[1], rest, len(order)-2)
	}
	return ranked{row: line(core+".", events.Sighted, "", ""), rank: 6, at: sighted[0].At}, true
}

// operatorLines, rank 7: "You promoted {A} to {stage} and vetoed {B},
// {hh:mm}."; "You released {provider} at {hh:mm} ({early} min early).";
// "You cancelled {n} jobs ({A}, {B})."
func operatorLines(promoted, vetoed, released, cancelled []Row) []ranked {
	var out []ranked
	if len(promoted)+len(vetoed) > 0 {
		var clauses []string
		var latest time.Time
		var names []named
		if len(promoted) > 0 {
			var subs []string
			stage := payload(promoted[0].payloadRef).or("watchlist", "stage", "to")
			for _, r := range promoted {
				subs = append(subs, subjectOf(Event{Entity: r.Entity, EntityID: r.EntityID}, payload(r.payloadRef)))
				if r.At.After(latest) {
					latest = r.At
				}
			}
			clauses = append(clauses, "promoted "+joinNames(subs)+" to "+stage)
		}
		if len(vetoed) > 0 {
			var subs []string
			for _, r := range vetoed {
				subs = append(subs, subjectOf(Event{Entity: r.Entity, EntityID: r.EntityID}, payload(r.payloadRef)))
				if r.At.After(latest) {
					latest = r.At
				}
			}
			clauses = append(clauses, "vetoed "+joinNames(subs))
		}
		core := "You " + strings.Join(clauses, " and ") + ", " + Clock(latest)
		out = append(out, ranked{row: line(core+".", events.Promoted, "", ""), rank: 7, at: latest, names: names})
	}
	for _, r := range released {
		if r.Actor != events.ActorYou {
			continue
		}
		p := payload(r.payloadRef)
		core := fmt.Sprintf("You released %s at %s", providerOf(Event{Entity: r.Entity, EntityID: r.EntityID}, p), Clock(r.At))
		if e, ok := p.num("early_min"); ok && e > 0 {
			core += fmt.Sprintf(" (%d min early)", int(e))
		}
		out = append(out, ranked{row: line(core+".", events.Released, r.Entity, r.EntityID), rank: 7, at: r.At})
	}
	if len(cancelled) > 0 {
		var subs []string
		for _, r := range cancelled {
			subs = append(subs, subjectOf(Event{Entity: r.Entity, EntityID: r.EntityID}, payload(r.payloadRef)))
		}
		if len(subs) > 2 {
			subs = append(subs[:2], fmt.Sprintf("%d more", len(subs)-2))
		}
		core := fmt.Sprintf("You cancelled %s (%s)", plural(len(cancelled), "job"), strings.Join(subs, ", "))
		out = append(out, ranked{row: line(core+".", events.Cancelled, "", ""), rank: 7, at: cancelled[0].At})
	}
	return out
}

func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return "n/a"
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// notControls drops pause switch rows: a section resumed from Controls is
// not Mandate resumed after Stop everything.
func notControls(rows []Row) []Row {
	var out []Row
	for _, r := range rows {
		if r.Entity != EntityControls {
			out = append(out, r)
		}
	}
	return out
}
