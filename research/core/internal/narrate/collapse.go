package narrate

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Window is the fixed burst window, measured from the first row.
const Window = 5 * time.Minute

// BurstCap closes a burst; the next row opens a new one.
const BurstCap = 50

// Collapse folds runs of rows with the same actor, verb and source inside
// a fixed five-minute window into one burst row, Knock's batch rule. Only
// failed_gate, sighted, scouted and retried burst; a bundle or operator
// row never collapses. A burst needs at least two rows. Rows are returned
// in time order with each burst at its first row's time.
func Collapse(rows []Row) []Row {
	sorted := make([]Row, len(rows))
	copy(sorted, rows)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })

	type open struct {
		key   string
		rows  []Row
		first time.Time
	}
	var opens []*open
	var out []Row
	for _, r := range sorted {
		if !r.bursts {
			out = append(out, r)
			continue
		}
		key := r.Actor + "|" + string(r.Verb) + "|" + r.source
		var o *open
		for _, c := range opens {
			if c.key == key && len(c.rows) < BurstCap && r.At.Before(c.first.Add(Window)) {
				o = c
				break
			}
		}
		if o == nil {
			o = &open{key: key, first: r.At}
			opens = append(opens, o)
		}
		o.rows = append(o.rows, r)
	}
	for _, o := range opens {
		if len(o.rows) < 2 {
			out = append(out, o.rows...)
			continue
		}
		out = append(out, burst(o.rows))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// burst renders one row per bursting verb, the narration skill's table:
//
//	Gate rejected 14 candidates from DexScreener (12 on liquidity, 2 on age)
//	DexScreener sighted 33 candidates
//	Scout rated 5 candidates (1 strong, 2 fair, 2 weak)
//	Project researcher retried 3 runs on DeepSeek after Anthropic 529 (3 succeeded)
func burst(rows []Row) Row {
	first := rows[0]
	b := Row{
		Actor: first.Actor, Verb: first.Verb, At: first.At, End: rows[len(rows)-1].At,
		Burst: len(rows), Rows: rows, Detail: fmt.Sprintf("Show %d rows", len(rows)),
		source: first.source, Seq: first.Seq,
	}
	n := plural(len(rows), first.nounSingle)
	switch first.Verb {
	case events.FailedGate:
		core := fmt.Sprintf("%s rejected %s", first.Actor, n)
		if first.source != "" {
			core += " from " + first.source
		}
		b.Sentence, _ = assemble(core, " (", reasons(rows, true), "")
	case events.Sighted:
		b.Sentence, _ = assemble(fmt.Sprintf("%s sighted %s", first.Actor, n), "", "", "")
	case events.Scouted:
		bands := map[string]int{}
		for _, r := range rows {
			bands[r.reason]++
		}
		var parts []string
		for _, band := range []string{"strong", "fair", "weak"} {
			if bands[band] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", bands[band], band))
			}
		}
		b.Sentence, _ = assemble(fmt.Sprintf("%s rated %s", first.Actor, n), " (", strings.Join(parts, ", "), "")
	case events.Retried:
		p := payload(first.payloadRef)
		core := fmt.Sprintf("%s retried %s on %s after %s %s", first.Actor, n, events.ProviderName(p.str("provider")),
			events.ProviderName(p.str("failed_provider")), codeOf(p))
		ok, failed := 0, 0
		for _, r := range rows {
			if r.reason == "succeeded" {
				ok++
			} else {
				failed++
			}
		}
		var parts []string
		if ok > 0 {
			parts = append(parts, fmt.Sprintf("%d succeeded", ok))
		}
		if failed > 0 {
			parts = append(parts, fmt.Sprintf("%d failed", failed))
		}
		b.Sentence, _ = assemble(core, " (", strings.Join(parts, ", "), "")
	default:
		b.Sentence, _ = assemble(fmt.Sprintf("%s %s %s", first.Actor, Surface[first.Verb], n), "", "", "")
	}

	var sum float64
	known, unpriced := false, false
	for _, r := range rows {
		if r.costUnpr {
			unpriced = true
		}
		if r.costKnown {
			known = true
			sum += r.costValue
		}
	}
	switch {
	case unpriced:
		b.Cost = "unpriced"
		b.costUnpr = true
	case known:
		b.Cost = FormatUSD(sum)
		b.costKnown, b.costValue = true, sum
	}
	for _, r := range rows {
		if r.Unread {
			b.Unread = true
		}
	}
	return b
}

// reasons counts the rows' reasons and prints at most two, then "and
// {m} more" for the rest. withOn prints "12 on liquidity"; scout bands
// print as "3 weak".
func reasons(rows []Row, withOn bool) string {
	counts := map[string]int{}
	var order []string
	for _, r := range rows {
		if r.reason == "" {
			continue
		}
		if _, seen := counts[r.reason]; !seen {
			order = append(order, r.reason)
		}
		counts[r.reason]++
	}
	if len(order) == 0 {
		return ""
	}
	sort.SliceStable(order, func(i, j int) bool { return counts[order[i]] > counts[order[j]] })
	var parts []string
	covered := 0
	for i, reason := range order {
		if i == 2 {
			break
		}
		if withOn {
			parts = append(parts, fmt.Sprintf("%d on %s", counts[reason], reason))
		} else {
			parts = append(parts, fmt.Sprintf("%d %s", counts[reason], reason))
		}
		covered += counts[reason]
	}
	if rest := len(rows) - covered; rest > 0 && len(order) > 2 {
		parts = append(parts, fmt.Sprintf("and %d more", rest))
	}
	return strings.Join(parts, ", ")
}

// TopReasons returns the reasons of the rows in descending count, for the
// digest's gate line.
func TopReasons(rows []Row) (order []string, counts map[string]int) {
	counts = map[string]int{}
	for _, r := range rows {
		if r.reason == "" {
			continue
		}
		if _, seen := counts[r.reason]; !seen {
			order = append(order, r.reason)
		}
		counts[r.reason]++
	}
	sort.SliceStable(order, func(i, j int) bool { return counts[order[i]] > counts[order[j]] })
	return order, counts
}
