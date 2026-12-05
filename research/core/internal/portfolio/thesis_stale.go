package portfolio

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// A standing thesis that newer research contradicts (operator, 13 Oct 2026,
// ONDS: the 13 Oct deep dive concluded overvalued, with Q2 margins and a
// share count far past what the 10 Aug thesis argued, while the asset page
// still showed that thesis as active and holding: "dated"). Nothing here
// changes or replaces a version the operator accepted; it only says, on the
// thesis block, the chips and What needs you, that the version is out of
// date and why, and offers Build again (a proposed successor).
//
// A standing version is out of date only when a research report on the same
// asset is newer than it (and is not the report it was built from), and
// either
//
//	(a) the report disagrees with it, concretely one of:
//	    - direction: the report calls it overvalued while the stance is
//	      accumulate or hold, or undervalued while the stance is trim, exit
//	      or avoid;
//	    - valuation flip: the version priced at least 10% upside and the
//	      report's value verdict is overvalued, or at least 10% downside and
//	      the verdict is undervalued;
//	    - targets: the version's mid target sits outside the report's whole
//	      value range (its anchor price moved by its low and high percent);
//	    - figures superseded: the report cites SEC filings (periodic reports
//	      or 8-Ks) filed after the version was written;
//	or
//	(b) the version is older than thesis_stale_days (default 45) and
//	    material filings (10-Q, 10-K, or an 8-K with item 2.02) have been
//	    filed since it was written.

// StaleReason is one rule that fired, short for the chip sentence and long
// for the card.
type StaleReason struct {
	Rule  string `json:"rule"` // direction, valuation, targets, filings, age_filings
	Short string `json:"short"`
	Text  string `json:"text"`
}

// ThesisStale says why a standing version is out of date.
type ThesisStale struct {
	// Short is "the 13 Oct research disagrees (overvalued vs hold)";
	// Sentence the whole line the block shows.
	Short    string        `json:"short"`
	Sentence string        `json:"sentence"`
	Reasons  []StaleReason `json:"reasons"`
	ReportID string        `json:"report_id"`
	ReportAt time.Time     `json:"report_at"`
	AgeDays  int           `json:"age_days"`
}

// staleFiling is one SEC filing as the rules read it.
type staleFiling struct {
	Form      string
	Filed     time.Time
	Items     string
	Accession string
}

// staleReport is the newest report on an asset.
type staleReport struct {
	ID        string
	At        time.Time
	Direction string
	ValueWord string
	Benchmark string
	GapPct    *float64
	LowPct    *float64
	HighPct   *float64
	Anchor    *float64
	// Cited are the SEC filings its claims cite: the accession from the URL,
	// the date from EDGAR when known, else from the claim's published date.
	Cited []staleFiling
}

// staleVersion is the part of a standing version the rules read.
type staleVersion struct {
	ID        string
	At        time.Time
	Stance    string
	ReportID  string
	TargetLow *float64
	TargetMid *float64
	TargetHi  *float64
	Upside    *float64
}

// staleInput is everything one decision needs; evaluateStale is pure.
type staleInput struct {
	V       staleVersion
	R       *staleReport
	Filings []staleFiling // the company's filings from EDGAR; nil when unknown
	Now     time.Time
	Days    int
}

// StaleDaysDefault is the age past which material filings alone make a
// version out of date (the thesis_stale_days knob).
const StaleDaysDefault = 45

var bullish = map[string]bool{"accumulate": true, "hold": true}
var bearish = map[string]bool{"trim": true, "exit": true, "avoid": true}

// side is a value verdict as -1 (overvalued), 0 or 1 (undervalued).
func side(word string) int {
	w := strings.ToLower(word)
	switch {
	case strings.Contains(w, "undervalued"):
		return 1
	case strings.Contains(w, "overvalued"):
		return -1
	}
	return 0
}

// periodic is a filing that restates the figures a thesis argues from.
func periodic(form string) bool {
	switch strings.ToUpper(strings.TrimSpace(form)) {
	case "10-Q", "10-Q/A", "10-K", "10-K/A", "20-F", "20-F/A", "40-F", "6-K", "8-K", "8-K/A", "":
		return true
	}
	return false
}

// material is a filing that carries results: a 10-Q, a 10-K, or an 8-K
// with item 2.02 (results of operations).
func material(f staleFiling) bool {
	switch strings.ToUpper(strings.TrimSpace(f.Form)) {
	case "10-Q", "10-Q/A", "10-K", "10-K/A":
		return true
	case "8-K", "8-K/A":
		return strings.Contains(f.Items, "2.02")
	}
	return false
}

func dayWord(t time.Time) string { return t.UTC().Format("2 Jan") }

func money(v float64) string {
	if math.Abs(v) >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func filingWord(f staleFiling) string {
	form := strings.TrimSpace(f.Form)
	if form == "" {
		form = "SEC filing"
	} else if strings.HasPrefix(strings.ToUpper(form), "8-K") && strings.Contains(f.Items, "2.02") {
		form += " (results)"
	}
	return fmt.Sprintf("the %s filed %s", form, dayWord(f.Filed))
}

// filingsWords is "the 10-Q filed 13 Aug" or "4 filings, the newest the
// 8-K filed 14 Sep".
func filingsWords(fs []staleFiling) string {
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].Filed.After(fs[j].Filed) })
	if len(fs) == 1 {
		return filingWord(fs[0])
	}
	// a periodic report reads first: it is what restates the figures
	for _, f := range fs {
		if material(f) {
			return fmt.Sprintf("%s and %d other filing%s", filingWord(f), len(fs)-1, map[bool]string{true: "", false: "s"}[len(fs) == 2])
		}
	}
	return fmt.Sprintf("%d filings, the newest %s", len(fs), filingWord(fs[0]))
}

// filingsShort is "newer 10-Q" or "3 newer filings".
func filingsShort(fs []staleFiling) string {
	if len(fs) == 1 {
		form := strings.TrimSpace(fs[0].Form)
		if form == "" {
			form = "SEC filing"
		}
		return "newer " + form
	}
	return fmt.Sprintf("%d newer filings", len(fs))
}

// evaluateStale applies the rules; nil when the version is not out of date.
func evaluateStale(in staleInput) *ThesisStale {
	r := in.R
	if r == nil || !r.At.After(in.V.At) || (in.V.ReportID != "" && in.V.ReportID == r.ID) {
		return nil
	}
	days := in.Days
	if days <= 0 {
		days = StaleDaysDefault
	}
	stance := strings.ToLower(strings.TrimSpace(in.V.Stance))
	dir := strings.ToLower(strings.TrimSpace(r.Direction))
	bench := r.Benchmark
	vs := ""
	if bench != "" {
		vs = " against " + bench
	}
	var reasons []StaleReason

	// direction
	if (bullish[stance] && dir == "overvalued") || (bearish[stance] && dir == "undervalued") {
		reasons = append(reasons, StaleReason{Rule: "direction", Short: dir + " vs " + stance,
			Text: fmt.Sprintf("The %s research calls it %s%s; this version's rating is %s.", dayWord(r.At), dir, vs, stance)})
	}

	// valuation flip
	verdict := side(r.ValueWord)
	if verdict == 0 {
		verdict = side(dir)
	}
	upside := in.V.Upside
	if upside != nil && verdict != 0 {
		word := r.ValueWord
		if word == "" {
			word = dir
		}
		switch {
		case *upside >= 10 && verdict < 0:
			reasons = append(reasons, StaleReason{Rule: "valuation", Short: fmt.Sprintf("%s vs %.0f%% upside", word, *upside),
				Text: fmt.Sprintf("This version priced %.0f%% upside to its mid target; the %s research's value verdict is %s.", *upside, dayWord(r.At), word)})
		case *upside <= -10 && verdict > 0:
			reasons = append(reasons, StaleReason{Rule: "valuation", Short: fmt.Sprintf("%s vs %.0f%% downside", word, -*upside),
				Text: fmt.Sprintf("This version priced %.0f%% downside to its mid target; the %s research's value verdict is %s.", -*upside, dayWord(r.At), word)})
		}
	}

	// targets outside the report's value range
	if mid := in.V.TargetMid; mid != nil && r.Anchor != nil && *r.Anchor > 0 && r.LowPct != nil && r.HighPct != nil {
		lo, hi := *r.Anchor*(1+*r.LowPct/100), *r.Anchor*(1+*r.HighPct/100)
		if lo > hi {
			lo, hi = hi, lo
		}
		rng := fmt.Sprintf("%s to %s", money(lo), money(hi))
		switch {
		case *mid > hi:
			reasons = append(reasons, StaleReason{Rule: "targets", Short: fmt.Sprintf("value %s vs the %s target", rng, money(*mid)),
				Text: fmt.Sprintf("The %s research values it at %s, all of it below this version's mid target of %s.", dayWord(r.At), rng, money(*mid))})
		case *mid < lo:
			reasons = append(reasons, StaleReason{Rule: "targets", Short: fmt.Sprintf("value %s vs the %s target", rng, money(*mid)),
				Text: fmt.Sprintf("The %s research values it at %s, all of it above this version's mid target of %s.", dayWord(r.At), rng, money(*mid))})
		}
	}

	// the report cites filings newer than the version
	thesisDay := in.V.At.UTC().Truncate(24 * time.Hour)
	var newer []staleFiling
	for _, f := range r.Cited {
		if !f.Filed.IsZero() && f.Filed.After(thesisDay) && periodic(f.Form) {
			newer = append(newer, f)
		}
	}
	if len(newer) > 0 {
		w := filingsWords(newer)
		reasons = append(reasons, StaleReason{Rule: "filings", Short: filingsShort(newer),
			Text: fmt.Sprintf("The %s research cites %s, after this version was written on %s, so the figures it argued from are superseded.", dayWord(r.At), w, dayWord(in.V.At))})
	}
	disagree := len(reasons) > 0

	// (b) old, with material filings since
	age := int(in.Now.Sub(in.V.At).Hours() / 24)
	if age > days {
		var since []staleFiling
		seen := map[string]bool{}
		for _, f := range append(append([]staleFiling{}, in.Filings...), r.Cited...) {
			if material(f) && f.Filed.After(thesisDay) && !seen[f.Accession+f.Form] {
				seen[f.Accession+f.Form] = true
				since = append(since, f)
			}
		}
		if len(since) > 0 {
			w := filingsWords(since)
			reasons = append(reasons, StaleReason{Rule: "age_filings", Short: fmt.Sprintf("written %d days ago, %s since", age, strings.TrimPrefix(filingsShort(since), "newer ")),
				Text: fmt.Sprintf("Written %s, %d days ago (the limit is %d), and %s came after it.", dayWord(in.V.At), age, days, w)})
		}
	}
	if len(reasons) == 0 {
		return nil
	}
	s := &ThesisStale{Reasons: reasons, ReportID: r.ID, ReportAt: r.At, AgeDays: age}
	if disagree {
		var shorts []string
		for _, x := range reasons {
			if x.Rule != "age_filings" && len(shorts) < 2 {
				shorts = append(shorts, x.Short)
			}
		}
		s.Short = fmt.Sprintf("the %s research disagrees (%s)", dayWord(r.At), strings.Join(shorts, "; "))
	} else {
		s.Short = fmt.Sprintf("%s, and the %s research is newer", reasons[len(reasons)-1].Short, dayWord(r.At))
	}
	s.Sentence = "Out of date: " + s.Short + "; rebuild to refresh."
	return s
}

// ---- reading the inputs ----

var accessionRe = regexp.MustCompile(`/Archives/edgar/data/\d+/(\d{10})(\d{2})(\d{6})/`)

// accessionOf is the dashed accession number in an EDGAR archive URL.
func accessionOf(url string) string {
	m := accessionRe.FindStringSubmatch(url)
	if m == nil {
		return ""
	}
	return m[1] + "-" + m[2] + "-" + m[3]
}

func parseDay(s string) time.Time {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// FilingsSource lists a stock's EDGAR filings (form, filed date, items,
// accession); the core reads them through the shared EDGAR client (cached an
// hour). Tests replace it. A nil list means unknown.
var FilingsSource = func(ctx context.Context, pool *pgxpool.Pool, sid string) []staleFiling {
	var cik string
	if err := pool.QueryRow(ctx, `select coalesce(meta->>'cik', '') from subjects where id = $1 and kind = 'stock'`, sid).Scan(&cik); err != nil || cik == "" {
		return nil
	}
	c := equity.Shared(pool)
	if c.UA == "" {
		return nil
	}
	fs, err := c.Filings(ctx, cik, nil, 0)
	if err != nil {
		return nil
	}
	out := make([]staleFiling, 0, len(fs))
	for _, f := range fs {
		out = append(out, staleFiling{Form: f.Form, Filed: parseDay(f.Filed), Items: f.Items, Accession: f.Accession})
	}
	return out
}

// newestReports reads each asset's newest report with the SEC filings its
// claims cite (every run of its deep dive, the bundle's roles included).
func newestReports(ctx context.Context, pool *pgxpool.Pool, sids []string) (map[string]*staleReport, error) {
	out := map[string]*staleReport{}
	if len(sids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `select distinct on (p.subject_id) p.subject_id::text, p.id::text, p.created_at, coalesce(p.direction, ''),
			coalesce(p.value_word, ''), coalesce(r.report->>'benchmark', ''), p.value_gap_pct, p.value_low_pct, p.value_high_pct, p.value_anchor_usd
		from reports p left join runs r on r.id = p.run_id
		where p.subject_id = any($1::uuid[]) order by p.subject_id, p.created_at desc`, sids)
	if err != nil {
		return nil, err
	}
	byID := map[string]*staleReport{}
	for rows.Next() {
		var sid string
		r := &staleReport{}
		if err := rows.Scan(&sid, &r.ID, &r.At, &r.Direction, &r.ValueWord, &r.Benchmark, &r.GapPct, &r.LowPct, &r.HighPct, &r.Anchor); err != nil {
			rows.Close()
			return nil, err
		}
		out[sid], byID[r.ID] = r, r
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, nil
	}
	ev, err := pool.Query(ctx, `select p.id::text, e.source_url, max(nullif(e.published_at, ''))
		from reports p join runs r on r.id = p.run_id or (p.bundle_id is not null and r.bundle_id = p.bundle_id)
		join evidence e on e.run_id = r.id
		where p.id = any($1::uuid[]) and e.source_url like '%sec.gov/Archives/edgar/data/%'
		group by 1, 2`, ids)
	if err != nil {
		return nil, err
	}
	defer ev.Close()
	for ev.Next() {
		var rid, url string
		var pub *string
		if err := ev.Scan(&rid, &url, &pub); err != nil {
			return nil, err
		}
		f := staleFiling{Accession: accessionOf(url)}
		if pub != nil {
			f.Filed = parseDay(*pub)
		}
		if r := byID[rid]; r != nil && (f.Accession != "" || !f.Filed.IsZero()) {
			r.Cited = append(r.Cited, f)
		}
	}
	return out, ev.Err()
}

// withEDGAR dates and names a report's cited filings from the company's
// EDGAR list: the accession gives the form and the filed date.
func withEDGAR(cited []staleFiling, edgar []staleFiling) []staleFiling {
	if len(edgar) == 0 {
		return cited
	}
	by := map[string]staleFiling{}
	for _, f := range edgar {
		by[f.Accession] = f
	}
	out := make([]staleFiling, 0, len(cited))
	seen := map[string]bool{}
	for _, c := range cited {
		if e, ok := by[c.Accession]; ok && c.Accession != "" {
			c.Form, c.Items = e.Form, e.Items
			if !e.Filed.IsZero() {
				c.Filed = e.Filed
			}
		}
		key := c.Accession
		if key == "" {
			key = c.Filed.String()
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

// valuationOf reads the version's targets from thesis.valuation.
func valuationOf(raw []byte, v *staleVersion) {
	if len(raw) == 0 {
		return
	}
	var val struct {
		Low    *float64 `json:"target_low"`
		Mid    *float64 `json:"target_mid"`
		High   *float64 `json:"target_high"`
		Upside *float64 `json:"upside_pct"`
		Spot   *float64 `json:"spot"`
	}
	if json.Unmarshal(raw, &val) != nil {
		return
	}
	v.TargetLow, v.TargetMid, v.TargetHi, v.Upside = val.Low, val.Mid, val.High, val.Upside
	if v.Upside == nil && val.Mid != nil && val.Spot != nil && *val.Spot > 0 {
		u := (*val.Mid / *val.Spot - 1) * 100
		v.Upside = &u
	}
}

// staleIndex decides every standing version (active or broken) of the given
// assets: thesis id to why it is out of date, absent when it is not.
func staleIndex(ctx context.Context, pool *pgxpool.Pool, sids []string, now time.Time) (map[string]*ThesisStale, error) {
	out := map[string]*ThesisStale{}
	if len(sids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `select t.subject_id::text, t.id::text, t.created_at, t.stance, coalesce(t.report_id::text, ''), t.valuation
		from thesis t where t.subject_id = any($1::uuid[]) and t.status in ('active', 'broken')`, sids)
	if err != nil {
		return nil, err
	}
	type sv struct {
		sid string
		v   staleVersion
	}
	var standing []sv
	for rows.Next() {
		var x sv
		var val []byte
		if err := rows.Scan(&x.sid, &x.v.ID, &x.v.At, &x.v.Stance, &x.v.ReportID, &val); err != nil {
			rows.Close()
			return nil, err
		}
		valuationOf(val, &x.v)
		standing = append(standing, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(standing) == 0 {
		return out, nil
	}
	reps, err := newestReports(ctx, pool, sids)
	if err != nil {
		return nil, err
	}
	// EDGAR only for an asset whose newest report is newer than one of its
	// standing versions, all at once, within a few seconds.
	need := map[string]bool{}
	for _, x := range standing {
		if r := reps[x.sid]; r != nil && r.At.After(x.v.At) && r.ID != x.v.ReportID {
			need[x.sid] = true
		}
	}
	days := knobs.Int(ctx, pool, "thesis_stale_days")
	edgar := map[string][]staleFiling{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	ectx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	for sid := range need {
		wg.Add(1)
		go func(sid string) {
			defer wg.Done()
			fs := FilingsSource(ectx, pool, sid)
			mu.Lock()
			edgar[sid] = fs
			mu.Unlock()
		}(sid)
	}
	wg.Wait()
	for _, x := range standing {
		if !need[x.sid] {
			continue
		}
		r := *reps[x.sid]
		r.Cited = withEDGAR(r.Cited, edgar[x.sid])
		if s := evaluateStale(staleInput{V: x.v, R: &r, Filings: edgar[x.sid], Now: now, Days: days}); s != nil {
			out[x.v.ID] = s
		}
	}
	return out, nil
}
