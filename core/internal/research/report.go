package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/notes"
)

// Report is what the coin page shows of the engine's research on a coin.
// A part the engine's report does not hold is left empty, and the page
// leaves its section out; nothing is filled in.
type Report struct {
	// SubjectID is the coin's id in the engine; BundleID is its newest deep
	// dive's, empty before the first.
	SubjectID string
	BundleID  string
	// Researching is true while a deep dive on the coin is queued or running.
	Researching bool
	// Ways are the report's three cases (bear, base, bull) as outcomes
	// against its benchmark, adding to 100, most likely first. No price.
	Ways []Way
	// Risks are the report's listed risks. They cite the engine's claims,
	// not the page's numbered facts, so Facts is empty.
	Risks []Risk
	// OpenQuestions are what the report says it could not find out.
	OpenQuestions []string
	// Dive is the deep dive the report came from.
	Dive *Dive
	// Asks are the questions asked about the coin, newest first.
	Asks []Ask
	// Again is set when the coin was researched again because a condition
	// of its note broke: when, and what came of it.
	Again *Again
}

// IDs are a coin's ids in the engine, for the links to its full research.
type IDs struct {
	SubjectID string `json:"subject_id"`
	BundleID  string `json:"bundle_id,omitempty"`
}

// Way is one way the call's period could go.
type Way struct {
	Text   string `json:"text"`
	Chance int    `json:"chance"`
	Why    string `json:"why"`
}

// Risk is one risk with the page's fact numbers it rests on.
type Risk struct {
	Text  string `json:"text"`
	Facts []int  `json:"facts"`
}

// Dive is one deep dive: when, how many sources and claims it read, and how
// many claims the report kept.
type Dive struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Sources int       `json:"sources"`
	Claims  int       `json:"claims"`
	Kept    *int      `json:"kept,omitempty"`
}

// Ask is one question asked about the coin and its answer once written.
type Ask struct {
	ID string `json:"id"`
	// State: working (waiting or being answered), done, or unfinished.
	State       string      `json:"state"`
	Question    string      `json:"question"`
	AskedAt     time.Time   `json:"asked_at"`
	Fresh       bool        `json:"fresh"`
	Answer      string      `json:"answer,omitempty"`
	WouldChange []string    `json:"would_change"`
	Sources     []AskSource `json:"sources"`
	// AnswerSources are the sources the answer's [S1]-style marks name, in
	// the engine's order.
	AnswerSources []AnswerSource `json:"answer_sources"`
	Gaps          []string       `json:"gaps"`
	// Line says, while State is working, how long the answer takes: about
	// a minute, or after a busy moment the time Mandate tries again
	// (RetryAt).
	Line    string     `json:"line,omitempty"`
	RetryAt *time.Time `json:"retry_at,omitempty"`
}

// AskWorkingLine is a question being answered with nothing in its way.
const AskWorkingLine = "Mandate is answering. It usually takes about a minute."

// AskBusyLine is a waiting question with no time to try again yet.
const AskBusyLine = "Mandate was busy, so the answer comes as soon as it can."

// askLine is a working question's line: the time it tries again after a
// busy moment, the engine's own sentence about Mandate (the daily limit,
// questions closed), or the usual minute. Any other engine reason is put
// in plain words.
func askLine(held string, retry *time.Time) string {
	switch {
	case retry != nil:
		return "Mandate was busy, so it tries again at " + retry.UTC().Format("15:04") + " UTC."
	case strings.HasPrefix(held, "Mandate "):
		return held
	case held != "":
		return AskBusyLine
	}
	return AskWorkingLine
}

// AskSource is one claim an answer rests on, with where and when it is from.
type AskSource struct {
	Claim  string `json:"claim"`
	Ref    string `json:"ref"`
	Source string `json:"source"`
	Date   string `json:"date"`
	URL    string `json:"url"`
}

// AnswerSource is one source an answer cites: its mark (S1), what it is,
// its date, its address when it has one, and whether it is from the web.
type AnswerSource struct {
	Ref    string  `json:"ref"`
	Source string  `json:"source"`
	Date   *string `json:"date"`
	URL    string  `json:"url"`
	Web    bool    `json:"web"`
}

// Report reads the engine's research on a coin Mandate sent it, kept a
// minute. ok is false for a coin never sent, and while the engine cannot be
// read. sym names the coin in the ways' sentences.
func (s *Seam) Report(ctx context.Context, mint, sym string) (Report, bool) {
	if s == nil || mint == "" {
		return Report{}, false
	}
	s.cacheMu.Lock()
	c, hit := s.cache[mint]
	s.cacheMu.Unlock()
	if hit && s.now().Sub(c.at) < CacheFor {
		return c.rep, c.ok
	}
	rep, ok, err := s.read(ctx, mint, sym)
	if err != nil {
		s.sayOnce(fmt.Sprintf("could not read the research on %s: %v", Short(mint), err))
	}
	s.cacheMu.Lock()
	s.cache[mint] = cached{rep: rep, ok: ok, at: s.now()}
	s.cacheMu.Unlock()
	return rep, ok
}

// engine shapes, as its API returns them
type (
	preview struct {
		Open *struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"open"`
		LastReportID string `json:"last_report_id"`
	}
	reportView struct {
		Report struct {
			ID        string          `json:"id"`
			RunID     string          `json:"run_id"`
			CreatedAt time.Time       `json:"created_at"`
			Risks     json.RawMessage `json:"risks"`
			Unknowns  json.RawMessage `json:"unknowns"`
		} `json:"report"`
		Evidence []struct {
			SourceURL *string `json:"source_url"`
		} `json:"evidence"`
	}
	runView struct {
		Run struct {
			Report json.RawMessage `json:"report"`
		} `json:"run"`
	}
	// synthesis is the part of the final review's report JSON read here
	// (research/worker/worker/schema.py Report).
	synthesis struct {
		Benchmark string     `json:"benchmark"`
		Scenarios []scenario `json:"scenarios"`
		Claims    *[]struct {
			ClaimID string `json:"claim_id"`
		} `json:"claims"`
	}
	scenario struct {
		Name        string   `json:"name"`
		Probability *float64 `json:"probability"`
		Assumption  string   `json:"assumption"`
		ImpliedPct  *float64 `json:"implied_change_pct"`
		HorizonDays *int     `json:"horizon_days"`
	}
	askList struct {
		Asks []struct {
			ID        string          `json:"id"`
			Question  string          `json:"question"`
			Fresh     bool            `json:"fresh"`
			Status    string          `json:"status"`
			Answer    json.RawMessage `json:"answer"`
			CreatedAt time.Time       `json:"created_at"`
			Held      string          `json:"held"`
			RetryAt   *time.Time      `json:"retry_at"`
		} `json:"asks"`
	}
	askAnswer struct {
		Answer      string   `json:"answer"`
		WouldChange []string `json:"would_change"`
		Sources     []struct {
			Claim  string  `json:"claim"`
			Ref    string  `json:"ref"`
			Source string  `json:"source"`
			Date   *string `json:"date"`
			URL    *string `json:"url"`
		} `json:"sources"`
		AnswerSources []AnswerSource `json:"answer_sources"`
		Gaps          []string       `json:"gaps"`
	}
)

func (s *Seam) read(ctx context.Context, mint, sym string) (Report, bool, error) {
	var out Report
	subject, itemID, ok, err := s.Added(ctx, mint)
	if err != nil || !ok {
		return out, false, err
	}
	var p preview
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/watchlist-items/"+itemID+"/research", nil, &p, http.StatusOK); err != nil {
		if errors.Is(err, errNotFound) {
			// the engine no longer has it (its database was made again):
			// send it again when it is next brought
			_, _ = s.cfg.Pool.Exec(ctx, `delete from mandate.research_subject where mint = $1 and item_id = $2`, mint, itemID)
			return out, false, nil
		}
		return out, false, err
	}
	out.SubjectID = subject
	out.Researching = p.Open != nil
	var dives []struct {
		ID       string `json:"id"`
		ReportID string `json:"report_id"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/bundles?subject_id="+subject, nil, &dives, http.StatusOK); err == nil && len(dives) > 0 {
		out.BundleID = dives[0].ID // newest first
		for _, d := range dives {
			if p.LastReportID != "" && d.ReportID == p.LastReportID {
				out.BundleID = d.ID // the deep dive the page's report came from
				break
			}
		}
	}
	if p.LastReportID != "" {
		if err := s.readReport(ctx, p.LastReportID, sym, &out); err != nil {
			return out, false, err
		}
	}
	if p.LastReportID != "" {
		out.Again = s.again(ctx, subject, sym)
	}
	var asks askList
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/subjects/"+subject+"/asks", nil, &asks, http.StatusOK); err == nil {
		// questions are their asker's own (Mine); the shared report says
		// only that asking is open
		_ = asks
		out.Asks = []Ask{}
	}
	return out, true, nil
}

func (s *Seam) readReport(ctx context.Context, id, sym string, out *Report) error {
	var rv reportView
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/reports/"+id, nil, &rv, http.StatusOK); err != nil {
		return err
	}
	var syn *synthesis
	if rv.Report.RunID != "" {
		var run runView
		if err := s.call(ctx, readTimeout, http.MethodGet, "/api/runs/"+rv.Report.RunID, nil, &run, http.StatusOK); err == nil && len(run.Run.Report) > 0 {
			var x synthesis
			if json.Unmarshal(run.Run.Report, &x) == nil {
				syn = &x
			}
		}
	}
	mapReport(rv, syn, sym, out)
	return nil
}

// mapReport fills the page's parts from a report and its final review's JSON.
func mapReport(rv reportView, syn *synthesis, sym string, out *Report) {
	for _, t := range texts(rv.Report.Risks) {
		out.Risks = append(out.Risks, Risk{Text: t, Facts: []int{}})
	}
	out.OpenQuestions = texts(rv.Report.Unknowns)
	d := &Dive{ID: rv.Report.ID, At: rv.Report.CreatedAt.UTC(), Claims: len(rv.Evidence)}
	seen := map[string]bool{}
	for _, e := range rv.Evidence {
		if e.SourceURL != nil && strings.TrimSpace(*e.SourceURL) != "" && !seen[*e.SourceURL] {
			seen[*e.SourceURL] = true
			d.Sources++
		}
	}
	if syn != nil {
		if syn.Claims != nil {
			k := min(len(*syn.Claims), d.Claims)
			d.Kept = &k
		}
		out.Ways = ways(syn.Scenarios, syn.Benchmark, sym)
	}
	if d.ID != "" {
		out.Dive = d
	}
}

// texts reads a JSON list of strings, skipping anything else.
// claimIDs is a closing bracket of the engine's own claim names, as in
// "… (contrarian-1)." or "… (scout-2, onchain-4)": never shown to a reader.
var claimIDs = regexp.MustCompile(`\s*\((?:[a-z_]+-\d+(?:\s*,\s*)?)+\)(\.?)$`)

func texts(raw json.RawMessage) []string {
	var items []any
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		if t, ok := it.(string); ok {
			t = strings.TrimSpace(claimIDs.ReplaceAllString(strings.TrimSpace(t), "$1"))
			if strings.HasSuffix(t, "..") && !strings.HasSuffix(t, "...") {
				t = strings.TrimSuffix(t, ".")
			}
			if t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// ways turns the report's bear, base and bull cases into three outcomes
// against its benchmark that add to 100. Anything short of three whole
// cases (each named once, each with a chance and a move) gives none.
func ways(scs []scenario, bench, sym string) []Way {
	if len(scs) != 3 {
		return nil
	}
	if bench = strings.TrimSpace(bench); bench == "" {
		bench = "BTC" // the report's own default (schema.py)
	}
	if sym == "" {
		sym = "The coin"
	}
	names := map[string]bool{}
	sum := 0.0
	for _, sc := range scs {
		n := strings.ToLower(sc.Name)
		if (n != "bear" && n != "base" && n != "bull") || names[n] || sc.Probability == nil || *sc.Probability < 0 || *sc.Probability > 1 || sc.ImpliedPct == nil {
			return nil
		}
		names[n] = true
		sum += *sc.Probability
	}
	if sum < 0.97 || sum > 1.03 {
		return nil
	}
	shares := make([]float64, 3)
	for i, sc := range scs {
		shares[i] = *sc.Probability / sum * 100
	}
	chances := hundred(shares)
	out := make([]Way, 3)
	for i, sc := range scs {
		out[i] = Way{Text: moveWords(sym, *sc.ImpliedPct, bench, sc.HorizonDays), Chance: chances[i], Why: strings.TrimSpace(sc.Assumption)}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Chance > out[j].Chance })
	return out
}

// hundred rounds shares that add to 100 to whole numbers that still do
// (largest remainder first).
func hundred(shares []float64) []int {
	out := make([]int, len(shares))
	type rem struct {
		i int
		r float64
	}
	var rs []rem
	total := 0
	for i, v := range shares {
		out[i] = int(math.Floor(v))
		total += out[i]
		rs = append(rs, rem{i, v - math.Floor(v)})
	}
	sort.SliceStable(rs, func(a, b int) bool { return rs[a].r > rs[b].r })
	for k := 0; total < 100 && k < len(rs); k++ {
		out[rs[k].i]++
		total++
	}
	return out
}

// moveWords says a case's move against the benchmark, the gap between the
// two changes written as %: "JUP ends about 40% behind Bitcoin in 90 days".
func moveWords(sym string, pct float64, bench string, days *int) string {
	r := int(math.Round(math.Abs(pct)))
	bench = notes.BenchName(bench)
	var s string
	switch {
	case r == 0:
		s = fmt.Sprintf("%s ends level with %s", sym, bench)
	case pct > 0:
		s = fmt.Sprintf("%s ends about %d%% ahead of %s", sym, r, bench)
	default:
		s = fmt.Sprintf("%s ends about %d%% behind %s", sym, r, bench)
	}
	if days != nil && *days > 0 {
		if *days == 1 {
			s += " in 1 day"
		} else {
			s += fmt.Sprintf(" in %d days", *days)
		}
	}
	return s
}

func mapAsks(l askList) []Ask {
	out := []Ask{} // read: an empty list says asking is open and none was asked
	for _, a := range l.Asks {
		state := "working"
		switch a.Status {
		case "done":
			state = "done"
		case "failed", "cancelled":
			state = "unfinished"
		}
		x := Ask{ID: a.ID, State: state, Question: a.Question, AskedAt: a.CreatedAt.UTC(), Fresh: a.Fresh, WouldChange: []string{}, Sources: []AskSource{}, AnswerSources: []AnswerSource{}, Gaps: []string{}}
		if state == "working" {
			x.Line = askLine(a.Held, a.RetryAt)
			if a.RetryAt != nil {
				t := a.RetryAt.UTC()
				x.RetryAt = &t
			}
		}
		var ans askAnswer
		if a.Status == "done" && len(a.Answer) > 0 && json.Unmarshal(a.Answer, &ans) == nil {
			x.Answer = ans.Answer
			if ans.WouldChange != nil {
				x.WouldChange = ans.WouldChange
			}
			for _, src := range ans.Sources {
				d := ""
				if src.Date != nil {
					d = *src.Date
				}
				u := ""
				if src.URL != nil && webURL(*src.URL) {
					u = *src.URL
				}
				x.Sources = append(x.Sources, AskSource{Claim: src.Claim, Ref: src.Ref, Source: src.Source, Date: d, URL: u})
			}
			for _, as := range ans.AnswerSources {
				if !webURL(as.URL) {
					as.URL = ""
				}
				x.AnswerSources = append(x.AnswerSources, as)
			}
			if ans.Gaps != nil {
				x.Gaps = ans.Gaps
			}
		}
		out = append(out, x)
	}
	return out
}

// webURL keeps only an http or https address for a link a page draws.
func webURL(u string) bool {
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}
