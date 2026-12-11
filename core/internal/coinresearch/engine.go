package coinresearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
)

// Engine reads the research engine's stored work on a coin. Reads carry no
// token and start nothing; the one write (Keep) carries Token.
type Engine struct {
	BaseURL string
	HTTP    *http.Client
	Token   func() string // the engine's write token, read at each write
}

var errEngine = errors.New("the research engine could not be read")

func (e *Engine) get(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(e.BaseURL, "/")+path, nil)
	if err != nil {
		return err
	}
	c := e.HTTP
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return errEngine
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %d", errEngine, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out); err != nil {
		// a shape core does not expect blanks a part of the page: say which
		log.Printf("coin research: the engine's answer to %s did not read: %v", strings.SplitN(path, "?", 2)[0], err)
		return fmt.Errorf("%w: %v", errEngine, err)
	}
	return nil
}

// engine shapes, as its API returns them
type (
	eSubject struct {
		Reports []struct {
			ID string `json:"id"`
		} `json:"reports"`
	}
	eBundleRow struct {
		ID         string     `json:"id"`
		Status     string     `json:"status"`
		StartedAt  time.Time  `json:"started_at"`
		FinishedAt *time.Time `json:"finished_at"`
		ReportID   *string    `json:"report_id"`
	}
	eBundle struct {
		Report *struct {
			Score      *float64 `json:"score_total"`
			Direction  string   `json:"direction"`
			Confidence *float64 `json:"confidence"`
		} `json:"report"`
		Attacks []struct {
			Attack    string `json:"attack"`
			Target    string `json:"target_claim_id"`
			Verdict   string `json:"verdict"`
			Resolving string `json:"resolving_fact"`
		} `json:"attacks"`
		Runs []struct {
			Role     string  `json:"role"`
			Status   string  `json:"status"`
			Summary  string  `json:"summary"`
			Evidence int     `json:"evidence_rows"`
			Error    *string `json:"error"`
		} `json:"runs"`
	}
	eEvidence struct {
		Claim       string  `json:"claim"`
		ClaimID     string  `json:"claim_id"`
		Component   string  `json:"component"`
		Excerpt     string  `json:"excerpt"`
		Reliability string  `json:"reliability"`
		RetrievedAt *string `json:"retrieved_at"`
		Role        string  `json:"role"`
		Snapshot    *string `json:"snapshot_hash"`
		SourceURL   *string `json:"source_url"`
		Supports    bool    `json:"supports"`
	}
	eReport struct {
		Report struct {
			ID         string          `json:"id"`
			RunID      string          `json:"run_id"`
			BundleID   *string         `json:"bundle_id"`
			CreatedAt  time.Time       `json:"created_at"`
			Summary    string          `json:"summary"`
			Thesis     string          `json:"thesis"`
			Counter    string          `json:"counter_thesis"`
			Risks      json.RawMessage `json:"risks"`
			Unknowns   json.RawMessage `json:"unknowns"`
			ScoreTotal *float64        `json:"score_total"`
			Score      struct {
				Components map[string]struct {
					Points float64 `json:"points"`
					Max    float64 `json:"max"`
					Rows   int     `json:"rows"`
				} `json:"components"`
				Penalty  float64 `json:"penalty"`
				RiskRows int     `json:"risk_rows"`
			} `json:"score_components"`
			ValueScore  *float64 `json:"value_score"`
			ValueWord   string   `json:"value_word"`
			ValueAnchor *float64 `json:"value_anchor_usd"`
			ValueLow    *float64 `json:"value_low_pct"`
			ValueHigh   *float64 `json:"value_high_pct"`
			ValueGap    *float64 `json:"value_gap_pct"`
			ValueConf   *float64 `json:"value_confidence"`
			ValueComp   *eValue  `json:"value_components"`
		} `json:"report"`
		Evidence []eEvidence `json:"evidence"`
	}
	eRun struct {
		Run struct {
			Report *struct {
				Direction    string   `json:"direction"`
				Benchmark    string   `json:"benchmark"`
				HorizonDays  *int     `json:"horizon_days"`
				Band         *float64 `json:"outperformance_band_pct"`
				Invalidation string   `json:"invalidation"`
				Misses       string   `json:"what_market_misses"`
				Scenarios    []struct {
					Name        string   `json:"name"`
					Probability *float64 `json:"probability"`
					Assumption  string   `json:"assumption"`
					ImpliedPct  *float64 `json:"implied_change_pct"`
					HorizonDays *int     `json:"horizon_days"`
					TargetUSD   *float64 `json:"price_target_usd"`
					TargetBasis string   `json:"target_basis"`
				} `json:"scenarios"`
				ValueBases *eBases `json:"value_bases"`
				Valuation  *struct {
					MeasuredIn  string   `json:"value_measured_in"`
					Basis       string   `json:"fair_value_basis"`
					Implied     string   `json:"market_implied"`
					Comparables []string `json:"comparables"`
					Gap         string   `json:"gap"`
					Margin      string   `json:"margin_of_safety"`
				} `json:"valuation"`
			} `json:"report"`
		} `json:"run"`
	}
)

// eValue is the engine's value axis (scoring.ValueResult): from value-v2 a
// fair value only when the cases' price targets rest on bases computed in
// code.
type eValue struct {
	Version      string   `json:"version"`
	Grounded     bool     `json:"grounded"`
	FairUSD      *float64 `json:"fair_usd"`
	LowUSD       *float64 `json:"low_usd"`
	HighUSD      *float64 `json:"high_usd"`
	PriceUSD     *float64 `json:"price_usd"`
	BasesUsed    []string `json:"bases_used"`
	NotValuedWhy string   `json:"not_valued_why"`
}

// eBases is the value bases block the engine computed in code
// (worker facts/value_bases.py), as kept on the report.
type eBases struct {
	PriceUSD  *float64 `json:"price_usd"`
	MarketCap *float64 `json:"market_cap_usd"`
	FDV       *float64 `json:"fdv_usd"`
	Volume    *float64 `json:"volume_24h_usd"`
	Fees30d   *float64 `json:"fees_30d_usd"`
	Category  *struct {
		Name string `json:"name"`
	} `json:"category"`
	Bases []struct {
		Key        string  `json:"key"`
		Label      string  `json:"label"`
		Multiple   float64 `json:"coin_multiple"`
		PeerMedian float64 `json:"peer_median"`
		PeersUsed  int     `json:"peers_used"`
		Implied    float64 `json:"implied_price_usd"`
	} `json:"bases"`
	Peers []struct {
		Symbol        string   `json:"symbol"`
		Name          string   `json:"name"`
		MarketCap     *float64 `json:"market_cap_usd"`
		Volume        *float64 `json:"volume_24h_usd"`
		Fees30d       *float64 `json:"fees_30d_usd"`
		FeesMultiple  *float64 `json:"mcap_to_fees"`
		VolumeMulti   *float64 `json:"mcap_to_volume"`
		FDVFeesMultip *float64 `json:"fdv_to_fees"`
	} `json:"peers"`
	Missing []string `json:"missing"`
}

// Found is what the engine holds on a coin.
// eThesis is the engine's conditions on its longer view.
type eThesis struct {
	NextCheckAt *time.Time `json:"next_check_at"`
	// ChecksPaused: the daily check is not running, so NextCheckAt is not
	// a time anything will happen at.
	ChecksPaused bool `json:"checks_paused"`
	Current      *struct {
		LastCheckedAt *time.Time `json:"last_checked_at"`
		Predicates    []ePred    `json:"predicates"`
	} `json:"current"`
}

type ePred struct {
	ID          string     `json:"predicate_id"`
	Kind        string     `json:"kind"` // hard, soft
	Claim       string     `json:"claim"`
	Why         string     `json:"breach_means"`
	Metric      string     `json:"metric"`
	Op          string     `json:"op"`
	Severity    string     `json:"severity"`
	State       string     `json:"state"`
	Threshold   *float64   `json:"threshold"`
	Unit        string     `json:"unit"`
	LastValue   *loose     `json:"last_value"` // the engine sends a checked reading as a string
	LastChecked *time.Time `json:"last_checked_at"`
	FirstTrip   *time.Time `json:"first_trip_at"`
	BrokenAt    *time.Time `json:"broken_at"` // the latest breach
	BackAt      *time.Time `json:"back_at"`   // first check back inside after it
	Reading     struct {
		Needed int      `json:"needed"`
		Streak int      `json:"streak"`
		AtLock *float64 `json:"value_at_lock"`
		GapPct *float64 `json:"gap_pct"`
		Words  struct {
			AtLock string `json:"at_lock"`
			Latest string `json:"latest"`
			Gap    string `json:"gap"`
		} `json:"words"`
	} `json:"reading"`
}

// loose is a number the engine may send as a JSON number or as a string
// of one ("53.9"); anything else reads as no number.
type loose float64

func (l *loose) UnmarshalJSON(b []byte) error {
	t := strings.Trim(string(b), `"`)
	if t == "null" || t == "" {
		return nil
	}
	if v, err := strconv.ParseFloat(t, 64); err == nil {
		*l = loose(v)
	}
	return nil
}

func (l *loose) float() *float64 {
	if l == nil {
		return nil
	}
	v := float64(*l)
	return &v
}

// unitDisplay is v in a predicate's unit, as a person reads it.
func unitDisplay(v float64, unit string) string {
	switch unit {
	case "percent":
		return pct(v)
	case "usd":
		return reading.Money(v)
	}
	return trim(v)
}

// viewConditions fills the longer view's conditions from the engine's.
func viewConditions(o *Out, t *eThesis) {
	v := &o.Research.View
	if t == nil || t.Current == nil {
		return
	}
	if !t.ChecksPaused {
		v.NextCheckAt = t.NextCheckAt
	}
	state, checked := "holds", false
	for _, p := range t.Current.Predicates {
		c := Condition{ID: p.ID, Text: plainFigures(clean(p.Claim)), Why: plainFigures(clean(p.Why)), Measure: p.Metric, Kind: "number",
			Weight: map[string]string{"fatal": "must_hold", "structural": "structural", "watch": "watch"}[p.Severity],
			Limit:  p.Threshold, Now: p.LastValue.float(), NowDisplay: p.Reading.Words.Latest, WhenWritten: p.Reading.AtLock,
			WhenWrittenDisplay: strings.TrimSuffix(p.Reading.Words.AtLock, " when written"),
			GapDisplay:         p.Reading.Words.Gap, Streak: p.Reading.Streak, Needed: max(p.Reading.Needed, 1),
			CheckedAt: p.LastChecked, Readings: []TrendPoint{}, Status: "unknown"}
		if p.Kind == "soft" {
			c.Kind = "news"
		} else {
			// the engine's comparison names the break: "lt" breaks below, so it must stay above
			switch {
			case strings.Contains(p.Op, "lt"):
				c.Direction = "above"
			case strings.Contains(p.Op, "gt"):
				c.Direction = "below"
			}
			if p.Threshold != nil {
				c.LimitDisplay = unitDisplay(*p.Threshold, p.Unit)
			}
			if c.NowDisplay == "" && p.Reading.AtLock != nil {
				c.Now, c.NowDisplay = p.Reading.AtLock, unitDisplay(*p.Reading.AtLock, p.Unit)
			}
		}
		// the engine calls a broken condition "breached"
		c.BrokenAt = p.BrokenAt
		switch {
		case p.State == "breached" || p.State == "broken" || p.State == "tripped":
			c.Status = "broken"
			if c.BrokenAt == nil {
				c.BrokenAt = p.FirstTrip
			}
			state = "broken"
		case p.LastChecked == nil:
			c.Line = "Not checked yet."
		case p.State == "unevaluable":
			// the check ran but had nothing to judge by: neither holding nor broken
			c.Now, c.NowDisplay = nil, ""
			c.Line = "Mandate could not read this on " + day(*p.LastChecked) + ": the figure was not available."
			if p.Kind == "soft" {
				c.Line = "Mandate could not tell from the news on " + day(*p.LastChecked) + " whether this still holds."
			}
		case p.Reading.Streak > 0:
			c.Status = "close"
			if state == "holds" {
				state = "close"
			}
		default:
			c.Status = "holds"
		}
		if c.Status != "broken" && c.BrokenAt != nil {
			c.BackAt = p.BackAt
		}
		checked = checked || p.LastChecked != nil
		v.Conditions = append(v.Conditions, c)
	}
	if len(v.Conditions) == 0 {
		return
	}
	if !checked && state == "holds" {
		state = "unchecked"
	}
	v.ConditionsState = &state
}

// negative marks a claim that reads against the coin whatever it was filed as.
var negative = regexp.MustCompile(`(?i)\b(headwinds?|overhang|dissatisf\w+|failed to|vulnerab\w+|sell(ing)? pressure|unlock pressure|dilut\w+)\b` +
	`|\b(limited|thin|shallow|low|insufficient|weak|poor)\s+(\w+[\s-]+){0,2}(liquidity|trading|pools?|depth|volumes?|demand|adoption|usage|buyers)\b` +
	`|\bbelow\s+(the\s+)?(\S+\s+){0,2}(threshold|minimum|floor)\b`)

// negated is a word from negative said to be absent ("no unlock overhang",
// "without dilution"), which reads for the coin.
var negated = regexp.MustCompile(`(?i)\b(no|not|without|zero|little|nor)\s+(\w+[\s-]+){0,2}(headwinds?|overhang|sell(ing)? pressure|unlock pressure|dilut\w+|limited|thin|shallow|low|insufficient|weak|poor|below)\b`)

// readsAgainst says a claim reads against the coin whatever it was filed as.
func readsAgainst(text string) bool {
	return negative.MatchString(negated.ReplaceAllString(text, ""))
}

// weighty are the topics a holder's case rests on; a claim on one of them
// with a figure in it is a better "strongest" than one on upkeep.
var weighty = map[string]bool{"traction": true, "liquidity": true, "onchain": true, "tokenomics": true, "mispricing": true}
var hasFigure = regexp.MustCompile(`[$%]|\d[\d,.]*\s?(million|billion|M|B|K)\b`)

// factFigure is a figure a claim states: a percentage, or an amount with a
// scale or of 1,000 and more ("$2.67M", "64.68%", "4,993 wallets").
var factFigure = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)\s?(%|million\b|billion\b|m\b|b\b|k\b)?`)

// factDate is a date or a year in a claim.
var factDate = regexp.MustCompile(`\b(19|20)\d\d(-\d\d){0,2}\b`)

// factAuthority names the on-chain rights a claim can state.
var factAuthority = regexp.MustCompile(`(?i)\b(mint|freeze)\s+authorit`)

// factKeys are the facts a claim states, each figure to two significant
// digits so "$2.67M" and "$2.7 million" are one fact.
func factKeys(text string) map[string]bool {
	keys := map[string]bool{}
	text = factDate.ReplaceAllString(text, " ") // "2026-12-07", "in 2025": a date, not a figure
	for _, m := range factFigure.FindAllStringSubmatch(text, -1) {
		v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
		if err != nil || v == 0 {
			continue
		}
		unit := strings.ToLower(m[2])
		switch unit {
		case "million", "m":
			v, unit = v*1e6, ""
		case "billion", "b":
			v, unit = v*1e9, ""
		case "k":
			v, unit = v*1e3, ""
		}
		if unit != "%" && v < 1000 {
			continue // "top 10", "30 days": too common to be the fact
		}
		mag := math.Pow(10, math.Floor(math.Log10(v))-1)
		keys[unit+strconv.FormatFloat(math.Round(v/mag)*mag, 'g', -1, 64)] = true
	}
	for _, m := range factAuthority.FindAllStringSubmatch(text, -1) {
		keys["authority:"+strings.ToLower(m[1])] = true
	}
	return keys
}

type claimDrop struct {
	Claim
	drop bool
	// for is the claim kept in its place when it repeats a counted one
	for_ string
}

// restated marks the claims that only repeat a fact shown once already:
// one that counts for nothing and whose every fact a counted claim also
// states, and a counted one whose every fact a claim on the same side
// states before it (opened sources first), as the engine scores it
// (research/core scheduler oneFactOnce).
func restated(claims []Claim) []claimDrop {
	counted := map[string]bool{}
	for _, c := range claims {
		if c.Effect != "none" {
			for k := range factKeys(c.Text) {
				counted[k] = true
			}
		}
	}
	out := make([]claimDrop, len(claims))
	order := make([]int, 0, len(claims))
	for i, c := range claims {
		out[i].Claim = c
		if c.Effect != "none" {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		return claims[order[a]].Basis == "opened" && claims[order[b]].Basis != "opened"
	})
	seen := map[string]map[string]string{} // effect -> fact -> the claim that states it
	for _, i := range order {
		c := claims[i]
		keys := factKeys(c.Text)
		side := seen[c.Effect]
		if side == nil {
			side = map[string]string{}
			seen[c.Effect] = side
		}
		by := ""
		for k := range keys {
			if side[k] == "" {
				by = ""
				break
			}
			by = side[k]
		}
		if len(keys) > 0 && by != "" {
			out[i].drop, out[i].for_ = true, by
			continue
		}
		for k := range keys {
			side[k] = c.ID
		}
	}
	for i, c := range claims {
		if c.Effect != "none" || c.Counted {
			continue
		}
		keys := factKeys(c.Text)
		shared := 0
		for k := range keys {
			if counted[k] {
				shared++
			}
		}
		out[i].drop = shared > 0 && shared == len(keys)
	}
	return out
}

type Found struct {
	Thesis *eThesis
	// Of is each finished dive's own page, by id (the newest five).
	Of     map[string]*eBundle
	Dives  []eBundleRow
	Report *eReport
	Run    *eRun
	Bundle *eBundle
}

// Read reads the engine's work on a subject. A part that cannot be read is
// left nil; err is set only when the engine did not answer at all.
// OnHold says whether the engine is starting no deep dives now, so no time
// can be promised for one that is waiting.
func (e *Engine) OnHold(ctx context.Context) bool {
	var c struct {
		Kill   bool     `json:"kill_switch"`
		Paused []string `json:"paused"`
	}
	if e.get(ctx, "/api/controls", &c) != nil {
		return false
	}
	for _, p := range c.Paused {
		if p == "research" || p == "all" {
			return true
		}
	}
	return c.Kill
}

func (e *Engine) Read(ctx context.Context, subject string) (*Found, error) {
	f := &Found{}
	var sub eSubject
	if err := e.get(ctx, "/api/subjects/"+url.PathEscape(subject), &sub); err != nil {
		return nil, err
	}
	_ = e.get(ctx, "/api/bundles?subject_id="+url.QueryEscape(subject), &f.Dives)
	f.Of = map[string]*eBundle{}
	for i, d := range f.Dives {
		if i >= 5 {
			break
		}
		var b eBundle
		if d.Status == "done" && e.get(ctx, "/api/bundles/"+d.ID, &b) == nil {
			f.Of[d.ID] = &b
		}
	}
	var th eThesis
	if e.get(ctx, "/api/subjects/"+url.PathEscape(subject)+"/thesis", &th) == nil && th.Current != nil {
		f.Thesis = &th
	}
	if len(sub.Reports) == 0 {
		return f, nil
	}
	var rep eReport
	if err := e.get(ctx, "/api/reports/"+sub.Reports[0].ID, &rep); err != nil {
		return f, nil
	}
	f.Report = &rep
	if rep.Report.RunID != "" {
		var run eRun
		if e.get(ctx, "/api/runs/"+rep.Report.RunID, &run) == nil && run.Run.Report != nil {
			f.Run = &run
		}
	}
	bid := ""
	if rep.Report.BundleID != nil {
		bid = *rep.Report.BundleID
	}
	if bid == "" {
		for _, d := range f.Dives {
			if d.ReportID != nil && *d.ReportID == rep.Report.ID {
				bid = d.ID
			}
		}
	}
	if bid != "" {
		if b, ok := f.Of[bid]; ok {
			f.Bundle = b
		} else {
			var b eBundle
			if e.get(ctx, "/api/bundles/"+bid, &b) == nil {
				f.Bundle = &b
			}
		}
	}
	return f, nil
}

var (
	// "(project-1, social-2)" and a bare "contrarian-1" inside a sentence
	idGroup  = regexp.MustCompile(`\s*[\(\[]\s*(?:(?:and\s+)?[a-z_]+-\d+\s*[,;]?\s*)+[\)\]]`)
	idBare   = regexp.MustCompile(`\b(?:claims?\s+)?(?:project|social|narrative|onchain|contrarian|attention|traction|synthesis|news|code)-\d+\b`)
	idAny    = regexp.MustCompile(`\b[a-z_]+-\d+\b`)
	spaces   = regexp.MustCompile(`\s{2,}`)
	spaceDot = regexp.MustCompile(`\s+([.,;:])`)
	// a sentence about how the research was made is not for a reader
	tail      = regexp.MustCompile(`(?i)[,;]?\s+(?:due to|because of|owing to)\s+[^.;]*\.?\s*$`)
	readFault = regexp.MustCompile(`(?i)\b(failed|failure|errors?|limits?|restrict\w*|time ?out|unavailable|blocked|rpc|apis?)\b`)
	aside     = regexp.MustCompile(`\s*\([^()]*\)`)
	getCall   = regexp.MustCompile(`\bget[A-Z]\w+`)
	// Mandate never tells a reader to buy, sell or avoid
	advice   = regexp.MustCompile(`(?i)\b(avoid|buy|sell|accumulate|short|long) (stance|rating|recommendation|call|signal)\b|\b(we|investors should|holders should) (recommend|buy|sell|avoid)\b|\bnot financial advice\b`)
	internal = regexp.MustCompile(`(?i)\b(sessions?|tool (?:execution|call|budget)|turn limit|budget limit|token budget|partial sessions?|bundle|scout|synthesis|contrarian|devil'?s advocate|researcher role|token_market|protocol_overview|asset_profile|dex_pairs|token_holders|token_authorities|compare_protocols|market_peers|source_urls?|source url|unopened source|snapshot|placeholder|json|api key|api records?|api restrictions?|missing api|failed due to|pubkey|timed out|timeout|credentials?|unconfigured|not configured|not set up|api (?:data|metrics|access|tiers?|limits?|quota|endpoints?|responses?|calls?)|(?:read|search|data) api|rate limit|http \d{3}|the prompt|llm|model|research modules?|modules? returned|returned (?:no|incomplete|partial) data|incomplete data|this research rests|research rests on|capping confidence|caps? confidence|confidence (?:at|to|of) 0?\.\d+)\b`)
)

// claimIDs lists the claim ids a text names.
func claimIDs(s string, known map[string]bool) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, id := range idAny.FindAllString(s, -1) {
		if known[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// clean takes ids and words about how the research was made out of a text
// a reader will see. A sentence that is only about the making is dropped.
func clean(s string) string {
	s = idGroup.ReplaceAllString(s, "")
	s = idBare.ReplaceAllString(s, "")
	// an aside in brackets about how something was read goes; the
	// sentence about the coin around it stays
	s = aside.ReplaceAllStringFunc(s, func(m string) string {
		if internal.MatchString(m) || getCall.MatchString(m) {
			return ""
		}
		return m
	})
	var keep []string
	for _, sent := range sentences(s) {
		// a tail that says why a read failed goes; the sentence stays
		if m := tail.FindStringIndex(sent); m != nil && (internal.MatchString(sent[m[0]:]) || getCall.MatchString(sent[m[0]:]) || readFault.MatchString(sent[m[0]:])) {
			end := ""
			if strings.HasSuffix(strings.TrimSpace(sent), ".") {
				end = "."
			}
			sent = strings.TrimRight(sent[:m[0]], " ,;") + end
		}
		if internal.MatchString(sent) || advice.MatchString(sent) || getCall.MatchString(sent) {
			continue
		}
		keep = append(keep, sent)
	}
	s = strings.Join(keep, " ")
	s = strings.NewReplacer("—", ", ", " – ", ", ", "()", "", "( )", "").Replace(s)
	s = plainTerms(s)
	s = spaceDot.ReplaceAllString(s, "$1")
	s = spaces.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// plainTermList turns trading-desk shorthand the research still writes
// into the words PRODUCT-VOICE gives (the final review's prompt asks for
// them too, but reports from before it, and the researchers' claims, keep
// some). Longer phrases come first; each keeps a capital it starts with.
var plainTermList = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`(?i)\bannuali[sz]ed\s+runs?[- ]rate\s+(revenue|fees|income|earnings|volume)\b`), "yearly $1 at the recent pace"},
	{regexp.MustCompile(`(?i)\bruns?[- ]rate\s+(revenue|fees|income|earnings|volume)\b`), "recent $1"},
	{regexp.MustCompile(`(?i)\b(annuali[sz]ed\s+)?runs?[- ]rate\b`), "recent pace"},
	{regexp.MustCompile(`(?i)\ban\s+(fdv|fully diluted valuation)\b`), "a value with every coin out"},
	{regexp.MustCompile(`(?i)\b(fdv|fully diluted valuation|fully diluted value)\b`), "value with every coin out"},
	{regexp.MustCompile(`(?i)\bhas\s+an?\s+(?:total value locked|tvl)(?:\s*\((?:tvl|total value locked)\))?\s+of\s+(\$[\d.,]+(?:\s*(?:billion|million|thousand|[bmk]))?)`), "holds $1 in deposits"},
	{regexp.MustCompile(`(?i)\b(?:an?\s+)?(?:total value locked\s*\(tvl\)|tvl\s*\(total value locked\))`), "deposits"},
	{regexp.MustCompile(`(?i)\b(tvl|total value locked)\b`), "deposits"},
	{regexp.MustCompile(`(?i)\ban?\s+(?:market[- ]cap|mcap)\s*(?:/|-to-|\s+to\s+)\s*(?:annuali[sz]ed\s+|annual\s+)?fees\s+multiple\s+of\s+(\d+(?:\.\d+)?)x`), "a market value of $1 times a year of fees"},
	{regexp.MustCompile(`(?i)\b(?:market[- ]cap|mcap)\s*(?:/|-to-|\s+to\s+)\s*(?:annuali[sz]ed\s+|annual\s+)?fees\b`), "market value against a year of fees"},
	{regexp.MustCompile(`(?i)\ban\s+(market[- ]cap(itali[sz]ation)?|mcap)\b`), "a market value"},
	{regexp.MustCompile(`(?i)\b(market[- ]cap(itali[sz]ation)?|mcap)\b`), "market value"},
	{regexp.MustCompile(`(?i)\ban\s+((supply|token|unlock|vesting|uncirculated|locked|unvested)\s+)*overhang\b`), "a pile of coins still to come out"},
	{regexp.MustCompile(`(?i)\b((supply|token|unlock|vesting|uncirculated|locked|unvested)\s+)*overhang\b`), "pile of coins still to come out"},
	{regexp.MustCompile(`(?i)\b(uncirculated|unvested|locked)\s+pile of coins\b`), "pile of coins"},
	{regexp.MustCompile(`(?i)\btokenomics\s+are\b`), "coin supply plan is"},
	{regexp.MustCompile(`(?i)\btokenomics\s+were\b`), "coin supply plan was"},
	{regexp.MustCompile(`(?i)\btokenomics\b`), "coin supply plan"},
	{regexp.MustCompile(`(?i)\btoken\s+unlocks\b`), "coin releases"},
	{regexp.MustCompile(`(?i)\btoken\s+unlock\b`), "coin release"},
	{regexp.MustCompile(`(?i)\bunlocks\b`), "coin releases"},
	{regexp.MustCompile(`(?i)\bunlocked\b`), "released"},
	{regexp.MustCompile(`(?i)\bunlocking\b`), "releasing"},
	{regexp.MustCompile(`(?i)\bunlock\b`), "coin release"},
	{regexp.MustCompile(`(?i)\bthin\s+order\s+books?\b`), "few people buying and selling"},
	{regexp.MustCompile(`(?i)\border\s+books?\b`), "buyers and sellers"},
	{regexp.MustCompile(`(?i)\bexecution\s+risks\b`), "risks that the team falls short"},
	{regexp.MustCompile(`(?i)\bexecution\s+risk\b`), "risk that the team falls short"},
	{regexp.MustCompile(`(?i)\bheadwinds\b`), "pressures"},
	{regexp.MustCompile(`(?i)\bheadwind\b`), "pressure"},
	{regexp.MustCompile(`(?i)\btailwinds\b`), "boosts"},
	{regexp.MustCompile(`(?i)\btailwind\b`), "boost"},
	{regexp.MustCompile(`(?i)\bbullish\b`), "hopeful"},
	{regexp.MustCompile(`(?i)\bbearish\b`), "gloomy"},
	{regexp.MustCompile(`(?i)\bdex\s+aggregators?\b`), "swap service"},
	{regexp.MustCompile(`(?i)\bdexs\b|\bdexes\b`), "on-chain exchanges"},
	{regexp.MustCompile(`\bDEX\b`), "on-chain exchange"},
	{regexp.MustCompile(`(?i)\bcompetitive\s+moats?\b`), "edge over rivals"},
	{regexp.MustCompile(`(?i)\bmoats?\b`), "edge over rivals"},
	{regexp.MustCompile(`(?i)\bre-?rat(e|es|ed|ing)\s+(toward|towards|to)\b`), "move $2"},
	{regexp.MustCompile(`(?i)\bre-?rating\b`), "repricing"},
	{regexp.MustCompile(`(?i)\blower[- ]quartile\b`), "cheapest-quarter"},
	{regexp.MustCompile(`(?i)\bupper[- ]quartile\b`), "dearest-quarter"},
	{regexp.MustCompile(`(?i)\b(price\s+)?slippage\b`), "price moves on large trades"},
	{regexp.MustCompile(`(?i)\bfee\s+velocity\s+contraction\b`), "slowdown in fees"},
	{regexp.MustCompile(`(?i)\bfee\s+velocity\b`), "pace of fees"},
	{regexp.MustCompile(`(?i)\b(\d+)-day\s+(ema|sma|moving average)\b`), "average price over $1 days"},
	{regexp.MustCompile(`\b(EMA|SMA)\b`), "average price"},
	{regexp.MustCompile(`\bSIMD-(\d+)\b`), "a Solana rule change (proposal $1)"},
	{regexp.MustCompile(`(?i)\btrailing\s+(\d+)[- ]day\b`), "$1-day"},
}

// cappedHolders is the quote of a holder count the engine's scan cut short.
var cappedHolders = regexp.MustCompile(`^holders_count:\s*[\d,]+\+$`)

// asOfDate is a claim's closing "as of 2026-12-07."
var asOfDate = regexp.MustCompile(`,?\s+as of (20\d\d-\d\d-\d\d)\.?$`)

// asOfSource ends a claim with its source and day, "(DefiLlama, 7 Dec).",
// in place of "as of 2026-12-07.", and prints "$1.40 billion" as "$1.4
// billion".
func asOfSource(text, source string) string {
	text = bigMoney.ReplaceAllStringFunc(text, func(m string) string {
		g := bigMoney.FindStringSubmatch(m)
		v, err := strconv.ParseFloat(g[1], 64)
		if err != nil {
			return m
		}
		return "$" + strconv.FormatFloat(v, 'f', -1, 64) + " " + g[2]
	})
	m := asOfDate.FindStringSubmatchIndex(text)
	if m == nil || source == "" || source == "No source given" {
		return text
	}
	d, err := time.Parse("2006-01-02", text[m[2]:m[3]])
	if err != nil {
		return text
	}
	return text[:m[0]] + " (" + source + ", " + d.Format("2 Jan") + ")."
}

var bigMoney = regexp.MustCompile(`\$(\d+\.\d+) (billion|million|thousand)\b`)

// ratioTerm is "FDV/market-cap ratio", "liquidity-to-market-cap ratio".
var ratioTerm = regexp.MustCompile(`(?i)\b(fdv|liquidity|volume|tvl)\s*(?:/|-to-|\s+to\s+)\s*(?:market[- ]cap|mcap)\s+ratio\b`)

// ratioLead is a sentence the ratio words start; minusSign a negative
// figure written with a hyphen ("-55%").
var (
	ratioLead = regexp.MustCompile(`(^|[.!?]\s+)ratio of`)
	minusSign = regexp.MustCompile(`(^|[\s(:])-(\d)`)
)

var anRatio = regexp.MustCompile(`\b([Aa])n ratio of`)

var ratioWords = map[string]string{"fdv": "value with every coin out", "liquidity": "money in its trading pools",
	"volume": "a day of trading", "tvl": "deposits"}

func plainTerms(s string) string {
	s = ratioTerm.ReplaceAllStringFunc(s, func(m string) string {
		return "ratio of " + ratioWords[strings.ToLower(ratioTerm.FindStringSubmatch(m)[1])] + " to market value"
	})
	s = anRatio.ReplaceAllString(s, "${1} ratio of")
	s = ratioLead.ReplaceAllString(s, "${1}Ratio of")
	s = minusSign.ReplaceAllString(s, "${1}−$2")
	for _, t := range plainTermList {
		var b strings.Builder
		last := 0
		for _, ix := range t.re.FindAllStringSubmatchIndex(s, -1) {
			w := string(t.re.ExpandString(nil, t.with, s, ix))
			if before := strings.TrimRight(s[:ix[0]], " \"'("); before == "" || strings.ContainsAny(before[len(before)-1:], ".!?") {
				w = strings.ToUpper(w[:1]) + w[1:]
			}
			b.WriteString(s[last:ix[0]])
			b.WriteString(w)
			last = ix[1]
		}
		b.WriteString(s[last:])
		s = b.String()
	}
	return s
}

// flagged says whether one of Mandate's own on-chain rules at level risk is
// about the same thing as a risk's text: holders, supply or pools.
func flagged(o *Out, text string) bool {
	l := strings.ToLower(text)
	for _, c := range o.Onchain.Checks {
		if c.Level != "risk" {
			continue
		}
		switch c.Key {
		case "top10_share", "largest_wallet", "creator_share":
			if strings.Contains(l, "concentrat") || strings.Contains(l, "top 10") || strings.Contains(l, "largest") || strings.Contains(l, "holder") {
				return true
			}
		case "pool_money", "traders_24h":
			if strings.Contains(l, "liquidity") || strings.Contains(l, "pool") {
				return true
			}
		case "mint_authority", "freeze_authority", "extensions":
			if strings.Contains(l, "mint") || strings.Contains(l, "freeze") || strings.Contains(l, "authority") {
				return true
			}
		}
	}
	return false
}

// sentences splits on a full stop followed by a space and a capital, so
// "$24.03M" and "v2.1" stay whole.
func sentences(s string) []string {
	var out []string
	start := 0
	r := []rune(s)
	for i := 0; i < len(r)-2; i++ {
		if (r[i] == '.' || r[i] == '!' || r[i] == '?') && r[i+1] == ' ' && (r[i+2] >= 'A' && r[i+2] <= 'Z' || r[i+2] == '$' || r[i+2] >= '0' && r[i+2] <= '9') {
			if i > 0 && r[i-1] >= '0' && r[i-1] <= '9' && r[i+2] >= '0' && r[i+2] <= '9' {
				continue
			}
			out = append(out, strings.TrimSpace(string(r[start:i+1])))
			start = i + 2
		}
	}
	if t := strings.TrimSpace(string(r[start:])); t != "" {
		out = append(out, t)
	}
	return out
}

func texts(raw json.RawMessage) []string {
	var ss []string
	if json.Unmarshal(raw, &ss) == nil {
		return ss
	}
	var objs []map[string]any
	out := []string{}
	if json.Unmarshal(raw, &objs) == nil {
		for _, o := range objs {
			for _, k := range []string{"text", "risk", "question", "unknown"} {
				if s, ok := o[k].(string); ok && s != "" {
					out = append(out, s)
					break
				}
			}
		}
	}
	return out
}

var researcherOf = map[string]string{"project": "project", "social": "social", "narrative": "story", "onchain": "onchain", "contrarian": "against", "news": "story", "chainfacts": "onchain"}
var researcherLabel = map[string]string{"project": "The project", "social": "Attention and community", "story": "The story", "onchain": "On-chain", "against": "The case against"}

var topicOf = map[string]string{"traction": "Use and fees", "development": "Building", "project_quality": "The project", "team": "Team",
	"tokenomics": "Supply", "onchain": "On-chain", "liquidity": "Trading", "attention": "Attention", "social": "Community",
	"narrative": "The story", "mispricing": "Price against value", "risk": "Risk"}

func topic(c string) string {
	if t, ok := topicOf[c]; ok {
		return t
	}
	if c == "" {
		return "Other"
	}
	return strings.ToUpper(c[:1]) + strings.ReplaceAll(c[1:], "_", " ")
}

// humanSource turns the address a claim was read at into a source a person
// can open: a data service's own address becomes its page for the coin.
func humanSource(raw string, p *Pack) (name string, link *string, kind string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", nil, "data"
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	page := func(s string) *string { return &s }
	// a file written for chat tools ("/docs/llms.txt", "llms-full.txt")
	// links to the docs page it summarises
	if base := path.Base(u.Path); strings.HasPrefix(base, "llms") && strings.HasSuffix(base, ".txt") {
		u.Path, u.RawQuery = strings.TrimSuffix(u.Path, base), ""
		raw = u.String()
	}
	switch {
	case strings.HasSuffix(host, "coingecko.com"):
		if p != nil && strings.Contains(p.ProfileURL, "coingecko.com") {
			return "CoinGecko", page(p.ProfileURL), "data"
		}
		if strings.HasPrefix(host, "pro-api.") || strings.HasPrefix(host, "api.") {
			return "CoinGecko", page("https://www.coingecko.com"), "data"
		}
		return "CoinGecko", page(raw), "data"
	case strings.HasSuffix(host, "geckoterminal.com"):
		if strings.HasPrefix(host, "api.") && p != nil {
			return "GeckoTerminal", page("https://www.geckoterminal.com/solana/tokens/" + p.Mint), "data"
		}
		return "GeckoTerminal", page(raw), "data"
	case host == "api.llama.fi" || strings.HasSuffix(host, "llama.fi"):
		if p != nil && p.Llama != nil {
			return "DefiLlama", page(p.Llama.URL), "data"
		}
		return "DefiLlama", page("https://defillama.com"), "data"
	case strings.HasSuffix(host, "defillama.com"):
		return "DefiLlama", page(raw), "data"
	case host == "discord.com" || host == "discord.gg":
		if strings.HasPrefix(u.Path, "/api/") {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			return "Discord", page("https://discord.gg/" + parts[len(parts)-1]), "social"
		}
		return "Discord", page(raw), "social"
	case host == "t.me" || host == "telegram.me":
		return "Telegram", page(raw), "social"
	case host == "x.com" || host == "twitter.com":
		return "X", page(raw), "social"
	case host == "reddit.com" || strings.HasSuffix(host, ".reddit.com"):
		return "Reddit", page(raw), "social"
	case host == "api.github.com":
		return "GitHub", page("https://github.com/" + strings.TrimPrefix(strings.TrimPrefix(u.Path, "/repos/"), "/")), "project"
	case host == "github.com":
		return "GitHub", page(raw), "project"
	case strings.Contains(host, "helius") || strings.Contains(host, "mainnet-beta.solana.com") || strings.Contains(host, "rpc."):
		if p != nil {
			return "Solana", page("https://solscan.io/token/" + p.Mint), "chain"
		}
		return "Solana", nil, "chain"
	case strings.HasSuffix(host, "dexscreener.com"):
		if p != nil && strings.HasPrefix(host, "api.") {
			return "DexScreener", page("https://dexscreener.com/solana/" + p.Mint), "data"
		}
		return "DexScreener", page(raw), "data"
	case host == "solscan.io" || host == "explorer.solana.com" || host == "solana.fm":
		return sourceName(raw), page(raw), "chain"
	}
	kind = "news"
	if p != nil {
		for _, l := range p.Links {
			if lu, err := url.Parse(l.URL); err == nil && lu.Host != "" {
				lh := strings.TrimPrefix(strings.ToLower(lu.Host), "www.")
				if host == lh || strings.HasSuffix(host, "."+lh) || strings.HasSuffix(lh, "."+host) {
					kind = "project"
				}
			}
		}
	}
	return host, page(raw), kind
}

// bare is true for an address with no page in it ("https://solana.com"):
// it names a site, not something that was read.
func bare(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return true
	}
	return strings.Trim(u.Path, "/") == "" && u.RawQuery == ""
}

var directionWord = map[string]string{"undervalued": "ahead", "overvalued": "behind", "neutral": "level"}

var relRank = map[string]int{"primary": 3, "official": 2, "secondary": 1}

func hundred(ps []float64) []int {
	var sum float64
	for _, p := range ps {
		sum += p
	}
	out := make([]int, len(ps))
	if sum <= 0 {
		return out
	}
	type rem struct {
		i int
		f float64
	}
	var rems []rem
	total := 0
	for i, p := range ps {
		v := p / sum * 100
		out[i] = int(v)
		total += out[i]
		rems = append(rems, rem{i, v - float64(out[i])})
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].f > rems[b].f })
	for k := 0; total < 100 && k < len(rems); k++ {
		out[rems[k].i]++
		total++
	}
	return out
}

// benchName writes the benchmark as every card does: "Bitcoin", never "BTC".
func benchName(b string) string {
	if b == "BTC" || b == "bitcoin" {
		return "Bitcoin"
	}
	return b
}

// whole prints a rough move as a whole percent: "30%".
func whole(v float64) string { return fmt.Sprintf("%d%%", int(math.Round(v))) }

// moveLine says a way's outcome against the benchmark.
func moveLine(sym, bench string, days int, pctMove *float64) string {
	over := fmt.Sprintf("over %d days", days)
	if pctMove == nil {
		return ""
	}
	v := *pctMove
	bench = benchName(bench)
	switch {
	case math.Abs(v) < 2:
		return fmt.Sprintf("%s ends level with %s %s.", sym, bench, over)
	case v > 0:
		return fmt.Sprintf("%s ends about %s ahead of %s %s.", sym, whole(v), bench, over)
	}
	return fmt.Sprintf("%s ends about %s behind %s %s.", sym, whole(-v), bench, over)
}

// written fills the research and valuation sections from the engine's
// report. sym names the coin in sentences.
func written(o *Out, f *Found, p *Pack, sym string, now time.Time) {
	rs := &o.Research
	for _, d := range f.Dives {
		st := "writing"
		switch d.Status {
		case "done":
			st = "ready"
		case "failed", "cancelled", "stopped":
			st = "stopped"
		}
		dv := Dive{ID: d.ID, StartedAt: d.StartedAt, FinishedAt: d.FinishedAt, State: st}
		if b := f.Of[d.ID]; b != nil && b.Report != nil {
			dv.Strength = b.Report.Score
			if dir := directionWord[b.Report.Direction]; dir != "" {
				dv.Direction = &dir
			}
		}
		rs.Dives = append(rs.Dives, dv)
	}
	if f.Report == nil {
		return
	}
	rep := f.Report.Report
	at := rep.CreatedAt.UTC()
	rs.WrittenAt = &at
	rs.Summary = clean(rep.Summary)
	rs.Against = clean(rep.Counter)

	// claims
	known := map[string]bool{}
	for _, e := range f.Report.Evidence {
		known[e.ClaimID] = true
	}
	challenge := map[string]*Challenge{}
	if f.Bundle != nil {
		for _, a := range f.Bundle.Attacks {
			out := "unchecked"
			switch strings.ToLower(a.Verdict) {
			case "survived", "stands", "held", "upheld":
				out = "held"
			case "weakened", "partially_refuted", "partial":
				out = "less_weight"
			case "refuted", "dropped", "removed", "killed":
				out = "taken_out"
			}
			if a.Target != "" {
				challenge[a.Target] = &Challenge{Text: clean(a.Attack), Outcome: out, Settle: clean(a.Resolving)}
			}
		}
	}
	perRole := map[string][2]int{} // claims, counted
	countedID := map[string]bool{}
	var bestFor, bestAgainst *Claim
	weightyTopic := map[string]bool{}
	rank := func(c *Claim, rel string) int {
		r := relRank[rel] * 10
		if weightyTopic[c.ID] {
			r += 8
		}
		if hasFigure.MatchString(c.Text) {
			r += 4
		}
		if c.Challenge != nil && c.Challenge.Outcome != "held" {
			r -= 5
		}
		return r
	}
	bestForRank, bestAgainstRank := -100, -100
	for _, e := range f.Report.Evidence {
		raw := ""
		if e.SourceURL != nil {
			raw = *e.SourceURL
		}
		name, link, kind := humanSource(raw, p)
		c := Claim{ID: e.ClaimID, Researcher: researcherOf[e.Role], Text: clean(e.Claim), Topic: topic(e.Component),
			Supports: e.Supports && e.Component != "risk" && e.Role != "contrarian",
			Source:   Source{Name: name, URL: link, Kind: kind}, Challenge: challenge[e.ClaimID]}
		if c.Supports && (readsAgainst(e.Claim) || readsAgainst(c.Text)) { // the research's own words: clean() rewords some
			c.Supports = false
		}
		weightyTopic[c.ID] = weighty[e.Component]
		if c.Researcher == "" {
			c.Researcher = "project"
		}
		opened := e.Snapshot != nil && *e.Snapshot != ""
		switch {
		case opened:
			c.Basis, c.Counted, c.Quote = "opened", true, strings.TrimSpace(e.Excerpt)
			c.Source.Opened = true
			if e.RetrievedAt != nil {
				if t, err := time.Parse(time.RFC3339, *e.RetrievedAt); err == nil {
					c.Source.OpenedAt = &t
				}
			}
		case name == "" || bare(raw):
			c.Basis = "unopened"
			if name == "" {
				c.Source.Name = "No source given"
			}
		default:
			c.Basis = "reported"
		}
		if c.Challenge != nil && c.Challenge.Outcome == "taken_out" {
			c.Counted = false
		}
		if len(c.Quote) > 400 {
			c.Quote = c.Quote[:400] + "…"
		}
		if cappedHolders.MatchString(c.Quote) {
			// "at least 4,993 wallets" is where the engine's scan stopped,
			// not how many hold it; the full count is in Holders and safety
			continue
		}
		c.Text = asOfSource(c.Text, c.Source.Name)
		switch {
		case e.Component == "risk":
			c.Effect = "takes_off"
		case c.Counted && c.Supports:
			c.Effect = "adds"
		case c.Counted:
			c.Effect = "against"
		default:
			c.Effect = "none"
		}
		rs.Claims = append(rs.Claims, c)
		countedID[c.ID] = c.Counted
		n := perRole[c.Researcher]
		n[0]++
		if c.Counted {
			n[1]++
			cc := c
			if c.Supports {
				rs.Balance.Supporting++
				if r := rank(&cc, e.Reliability); r > bestForRank {
					bestForRank, bestFor = r, &cc
				}
			} else {
				if c.Effect == "takes_off" {
					rs.Balance.Risks++ // a risk, not also an against
				} else {
					rs.Balance.Contradicting++
				}
				if r := rank(&cc, e.Reliability); r > bestAgainstRank {
					bestAgainstRank, bestAgainst = r, &cc
				}
			}
		}
		perRole[c.Researcher] = n
	}
	// a claim that counts for nothing and only repeats a fact another claim
	// states (same figure, same authority) is left out, so a fact shows once
	kept := rs.Claims[:0]
	instead := map[string]string{}
	for _, c := range restated(rs.Claims) {
		if c.drop {
			n := perRole[c.Researcher]
			n[0]--
			if c.Counted {
				n[1]--
				switch {
				case c.Supports:
					rs.Balance.Supporting--
				case c.Effect == "takes_off":
					rs.Balance.Risks--
				default:
					rs.Balance.Contradicting--
				}
			}
			perRole[c.Researcher] = n
			if c.for_ != "" {
				instead[c.ID] = c.for_
			}
			continue
		}
		kept = append(kept, c.Claim)
	}
	rs.Claims = kept
	for _, best := range []**Claim{&bestFor, &bestAgainst} {
		if *best == nil {
			continue
		}
		if id, ok := instead[(*best).ID]; ok {
			for i := range rs.Claims {
				if rs.Claims[i].ID == id {
					*best = &rs.Claims[i]
				}
			}
		}
	}
	if bestFor != nil {
		rs.Balance.StrongestFor = &ClaimRef{bestFor.ID, bestFor.Text}
	}
	if bestAgainst != nil {
		rs.Balance.StrongestAgainst = &ClaimRef{bestAgainst.ID, bestAgainst.Text}
	}

	// each researcher's part, once: a step tried again (another model, a
	// retry) shows its finished run, else its latest
	if f.Bundle != nil {
		at := map[string]int{}
		for _, r := range f.Bundle.Runs {
			who, ok := researcherOf[r.Role]
			if !ok || who == "against" || r.Role == "chainfacts" {
				continue // the on-chain facts read in code show under the on-chain researcher
			}
			st := Ready
			switch {
			case r.Status == "running" || r.Status == "queued":
				st = Gathering
			case r.Status != "done" || (r.Evidence == 0 && perRole[who][0] == 0):
				st = Stopped
			}
			pt := RPart{Researcher: who, Label: researcherLabel[who], State: st, Summary: clean(r.Summary), Claims: perRole[who][0], Kept: perRole[who][1]}
			i, seen := at[who]
			switch {
			case !seen:
				at[who] = len(rs.Parts)
				rs.Parts = append(rs.Parts, pt)
			case rs.Parts[i].State != Ready:
				rs.Parts[i] = pt
			}
		}
		for _, pt := range rs.Parts {
			if pt.State == Ready {
				rs.Analysts++
			}
		}
	}

	for i, pt := range rs.Parts {
		if pt.Researcher == "onchain" && pt.State == Stopped && perRole["onchain"][0] > 0 {
			rs.Parts[i].State = Ready
			rs.Parts[i].Summary = "Mandate read " + sym + "'s own account on Solana, its largest holders and its trading pools."
			rs.Analysts++
		}
	}

	// risks and open questions, without the ones about the making
	for _, t := range texts(rep.Risks) {
		ids := claimIDs(t, known)
		if c := clean(t); c != "" {
			backed := 0
			for _, id := range ids {
				if countedID[id] {
					backed++
				}
			}
			sev := "low"
			switch {
			case backed >= 2 || (backed == 1 && flagged(o, c)):
				sev = "high"
			case backed == 1 || flagged(o, c):
				sev = "medium"
			}
			rs.Risks = append(rs.Risks, Risk{Text: c, ClaimIDs: ids, Severity: sev})
		}
	}
	for _, t := range texts(rep.Unknowns) {
		if strings.HasPrefix(strings.TrimSpace(t), "Final review check:") {
			continue // the engine's own note on a case it left short: not a question about the coin
		}
		if c := clean(t); c != "" {
			rs.OpenQuestions = append(rs.OpenQuestions, c)
		}
	}

	// the longer view and the three ways
	bench, days := "SOL", 0
	if f.Run != nil {
		r := f.Run.Run.Report
		if r.Benchmark != "" {
			bench = r.Benchmark
		}
		if r.HorizonDays != nil {
			days = *r.HorizonDays
		}
		dir := directionWord[r.Direction]
		if dir != "" {
			rs.View.Direction = &dir
		}
		rs.View.Benchmark = bench
		band := 15.0 // the engine's own default when a report names none
		if r.Band != nil && *r.Band > 0 {
			band = *r.Band
		}
		rs.View.BandPoints = &band
		if days > 0 {
			rs.View.HorizonDays = &days
			switch dir {
			case "ahead":
				rs.View.Line = fmt.Sprintf("Over the next %d days Mandate expects %s to do better than %s.", days, sym, benchName(bench))
			case "behind":
				rs.View.Line = fmt.Sprintf("Over the next %d days Mandate expects %s to do worse than %s.", days, sym, benchName(bench))
			case "level":
				rs.View.Line = fmt.Sprintf("Over the next %d days Mandate expects %s to do about as well as %s.", days, sym, benchName(bench))
			}
		}
		if inv := clean(r.Invalidation); inv != "" {
			rs.Invalidation = append(rs.Invalidation, inv)
		}
		var ps []float64
		for _, s := range r.Scenarios {
			if s.Probability != nil {
				ps = append(ps, *s.Probability)
			} else {
				ps = append(ps, 0)
			}
		}
		chances := hundred(ps)
		order := map[string]int{"bull": 0, "base": 1, "bear": 2}
		for i, s := range r.Scenarios {
			if _, ok := order[s.Name]; !ok {
				continue
			}
			d := days
			if s.HorizonDays != nil {
				d = *s.HorizonDays
			}
			w := Way{Name: s.Name, Chance: chances[i], MovePct: s.ImpliedPct, Why: clean(s.Assumption),
				Outcome: map[string]string{"bull": "ahead", "base": "level", "bear": "behind"}[s.Name]}
			if s.ImpliedPct != nil && rs.View.BandPoints != nil {
				switch band := *rs.View.BandPoints; {
				case *s.ImpliedPct > band:
					w.Outcome = "ahead"
				case *s.ImpliedPct < -band:
					w.Outcome = "behind"
				default:
					w.Outcome = "level"
				}
			}
			if d > 0 {
				dd := d
				w.HorizonDays = &dd
				w.Line = moveLine(sym, bench, d, s.ImpliedPct)
			}
			rs.Ways = append(rs.Ways, w)
		}
		sort.SliceStable(rs.Ways, func(i, j int) bool { return order[rs.Ways[i].Name] < order[rs.Ways[j].Name] })
	}
	if f.Bundle != nil && f.Bundle.Report != nil && f.Bundle.Report.Confidence != nil {
		c := int(math.Round(*f.Bundle.Report.Confidence * 100))
		rs.View.Confidence = &c
	}
	if len(rs.Ways) > 0 {
		ch := &Chances{}
		for _, w := range rs.Ways {
			switch w.Outcome {
			case "ahead":
				ch.Ahead += w.Chance
			case "behind":
				ch.Behind += w.Chance
			default:
				ch.Level += w.Chance
			}
		}
		rs.View.Chances = ch
		// how sure the view is: the chance its own ways give its direction
		if d := rs.View.Direction; d != nil {
			c := map[string]int{"ahead": ch.Ahead, "level": ch.Level, "behind": ch.Behind}[*d]
			rs.View.Confidence = &c
		}
	}
	viewConditions(o, f.Thesis)
	if rs.View.Benchmark == "" {
		rs.View.Benchmark = bench
	}

	// how strong the evidence is
	st := &rs.Strength
	st.Score = rep.ScoreTotal
	var missing []string
	keys := make([]string, 0, len(rep.Score.Components))
	for k := range rep.Score.Components {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := rep.Score.Components[keys[i]], rep.Score.Components[keys[j]]
		if a.Max != b.Max {
			return a.Max > b.Max
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		c := rep.Score.Components[k]
		label := topic(k)
		line := fmt.Sprintf("%s of %s points from %d claims.", trim(c.Points), trim(c.Max), c.Rows)
		if c.Rows == 1 {
			line = fmt.Sprintf("%s of %s points from 1 claim.", trim(c.Points), trim(c.Max))
		}
		if c.Rows == 0 {
			line = "Nothing found."
			missing = append(missing, strings.ToLower(label))
		}
		st.Parts = append(st.Parts, StrengthPart{Key: k, Label: label, Points: c.Points, Max: c.Max, Claims: c.Rows, Line: line})
	}
	counted := rs.Balance.Supporting + rs.Balance.Contradicting + rs.Balance.Risks
	for _, pt := range st.Parts {
		st.Evidence += pt.Points
	}
	st.Evidence = math.Round(st.Evidence*10) / 10
	st.Penalty, st.RiskRows = rep.Score.Penalty, rep.Score.RiskRows
	if st.Score != nil {
		w := "strong"
		switch {
		case *st.Score < 35:
			w = "thin"
		case *st.Score < 65:
			w = "fair"
		}
		st.Word = &w
		st.Line = fmt.Sprintf("Evidence strength %s of 100. It measures how much of what matters about %s is backed by a source: %d of %d claims rest on a page Mandate opened itself.",
			trim(math.Round(*st.Score)), sym, counted, len(rs.Claims))
		if len(missing) > 0 {
			if len(missing) > 4 {
				missing = missing[:4]
			}
			st.Line += " It found nothing on: " + strings.Join(missing, ", ") + "."
		}
		if st.Penalty > 0 {
			st.Line += fmt.Sprintf(" The claims earned %s points and the %d claims about risks took %s off.", trim(st.Evidence), st.RiskRows, trim(st.Penalty))
			if st.RiskRows == 1 {
				st.Line = strings.Replace(st.Line, "the 1 claims about risks", "the 1 claim about a risk", 1)
			}
		}
	}

	valuation(o, f, p, sym)
	if f.Report != nil {
		dateResearch(o, f.Report.Report.CreatedAt)
	}
}

// nowWords are the words a research sentence uses to say a figure is
// today's; the page prints fresher readings beside it, so the sentence
// gives its day instead.
var (
	nowLead  = regexp.MustCompile(`^(Current|Today's)\s+([a-z])`)
	nowWords = regexp.MustCompile(`(?i)\s*\b(currently|at present|presently|right now|as of today)\b|\b(the\s+)?(current|today's)\s+`)
	endStop  = regexp.MustCompile(`[.!?]?$`)
)

// asWritten is a sentence written at research time with its day: "Jupiter
// market value currently stands at $699.03M." reads "Jupiter market value
// stands at $699.03M (7 Dec)." A sentence with no such word is unchanged.
func asWritten(text string, at time.Time) string {
	if at.IsZero() || !nowWords.MatchString(text) {
		return text
	}
	day := " (" + at.UTC().Format("2 Jan") + ")"
	var out []string
	for _, sent := range sentences(text) {
		if !nowWords.MatchString(sent) {
			out = append(out, sent)
			continue
		}
		t := nowLead.ReplaceAllString(sent, "The $2")
		t = nowWords.ReplaceAllStringFunc(t, func(m string) string {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(m)), "the") {
				return "the "
			}
			return ""
		})
		t = spaces.ReplaceAllString(strings.TrimSpace(t), " ")
		if t != "" {
			t = strings.ToUpper(t[:1]) + t[1:]
		}
		end := endStop.FindString(t)
		out = append(out, strings.TrimSuffix(t, end)+day+".")
	}
	return strings.Join(out, " ")
}

// dateResearch gives every research-time sentence that calls its figure
// current the research's day, and the valuation's assumption its day.
func dateResearch(o *Out, at time.Time) {
	rs := &o.Research
	rs.Summary, rs.Against = asWritten(rs.Summary, at), asWritten(rs.Against, at)
	for i := range rs.Parts {
		rs.Parts[i].Summary = asWritten(rs.Parts[i].Summary, at)
	}
	for i := range rs.Risks {
		rs.Risks[i].Text = asWritten(rs.Risks[i].Text, at)
	}
	for i := range rs.Claims {
		rs.Claims[i].Text = asWritten(rs.Claims[i].Text, at)
	}
	for i := range rs.View.Conditions {
		rs.View.Conditions[i].Why = asWritten(rs.View.Conditions[i].Why, at)
	}
	for i, m := range o.Valuation.Method {
		if strings.HasPrefix(m, "What today's price assumes: ") {
			o.Valuation.Method[i] = "What the price on " + at.UTC().Format("2 Jan") + " assumed: " + strings.TrimPrefix(m, "What today's price assumes: ")
		}
	}
}

func trim(v float64) string {
	return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", v), "0"), ".")
}

// valuation fills section 5. Mandate shows a fair value only when the
// engine grounded it: each case's price rests on a basis computed from the
// facts (fees, trading, peers), and the fair value is the cases' prices
// weighted by their chances. Otherwise it says it cannot put one on the
// coin yet and why, never a fair value that is the price itself.
func valuation(o *Out, f *Found, p *Pack, sym string) {
	rep := f.Report.Report
	v := &o.Valuation
	at := rep.CreatedAt.UTC()
	v.WrittenAt = &at
	v.Cases, v.Bases = []ValueCase{}, []ValueBasis{}
	var vb *eBases
	if f.Run != nil && f.Run.Run.Report != nil {
		vb = f.Run.Run.Report.ValueBases
	}
	comp := rep.ValueComp
	used := map[string]bool{}
	if comp != nil {
		for _, k := range comp.BasesUsed {
			used[k] = true
		}
	}
	valueBases(v, vb, used, sym)
	valuationMethod(v, f, p)
	if f.Run != nil && f.Run.Run.Report != nil {
		valueCases(v, f.Run.Run.Report.Scenarios, vb, sym)
	}
	if comp == nil || !comp.Grounded || comp.FairUSD == nil || *comp.FairUSD <= 0 || comp.PriceUSD == nil || *comp.PriceUSD <= 0 {
		why := "it was researched before Mandate valued coins on their fees, trading and peers"
		if comp != nil && comp.NotValuedWhy != "" {
			why = strings.TrimSpace(strings.SplitN(comp.NotValuedWhy, ";", 2)[0])
		}
		v.Line = "Mandate can't put a fair value on " + sym + " yet: " + strings.TrimSuffix(why, ".") + "."
		return
	}
	v.Valued = true
	v.Score = rep.ValueScore
	word := ""
	switch vw := strings.ToLower(rep.ValueWord); {
	case strings.Contains(vw, "undervalued"):
		word = "cheap"
	case strings.Contains(vw, "overvalued"):
		word = "dear"
	case strings.Contains(vw, "neutral"):
		word = "fair"
	}
	if word != "" {
		v.Word = &word
	}
	if rep.ValueConf != nil {
		c := "high"
		switch {
		case *rep.ValueConf < 0.34:
			c = "low"
		case *rep.ValueConf < 0.67:
			c = "medium"
		}
		v.Confidence = &c
	}
	fair, then := *comp.FairUSD, *comp.PriceUSD
	g := math.Round((fair/then-1)*1000) / 10
	v.FairValueUSD, v.GapPct = &fair, &g
	v.LowUSD, v.HighUSD = comp.LowUSD, comp.HighUSD
	head := map[string]string{"cheap": "Priced below what Mandate thinks it is worth", "dear": "Priced above what Mandate thinks it is worth", "fair": "Priced close to what Mandate thinks it is worth"}[word]
	if head == "" {
		head = "Mandate's value for " + sym
	}
	v.Line = fmt.Sprintf("%s: about %s against %s when this was written.", head, reading.Price(fair), reading.Price(then))
	if v.LowUSD != nil && v.HighUSD != nil {
		v.Line += fmt.Sprintf(" The range is %s to %s, from its worst case to its best.", reading.Price(*v.LowUSD), reading.Price(*v.HighUSD))
		if *v.HighUSD > 0 && *v.LowUSD > 0 && *v.HighUSD / *v.LowUSD > 3 {
			v.Line += " That range is wide, so read the value as a rough guide."
		}
	}
	v.BasisLine = basisLine(v, sym)
}

// caseLabel is each case's name on the page.
var caseLabel = map[string]string{"bear": "If things go badly", "base": "Most likely", "bull": "If things go well"}

// valueCases lists the cases' prices, bear first, with what each price was
// worked from in the reader's words (the basis key it starts with goes).
func valueCases(v *Valuation, scs []struct {
	Name        string   `json:"name"`
	Probability *float64 `json:"probability"`
	Assumption  string   `json:"assumption"`
	ImpliedPct  *float64 `json:"implied_change_pct"`
	HorizonDays *int     `json:"horizon_days"`
	TargetUSD   *float64 `json:"price_target_usd"`
	TargetBasis string   `json:"target_basis"`
}, vb *eBases, sym string) {
	order := map[string]int{"bear": 0, "base": 1, "bull": 2}
	for _, s := range scs {
		if _, ok := order[s.Name]; !ok || s.TargetUSD == nil || *s.TargetUSD <= 0 {
			continue
		}
		basis := caseSentence(sym, s.TargetBasis, *s.TargetUSD, vb)
		if basis == "" {
			basis = basisWords(s.TargetBasis)
		}
		c := ValueCase{Name: s.Name, Label: caseLabel[s.Name], Probability: s.Probability, TargetUSD: s.TargetUSD,
			Display: reading.Price(*s.TargetUSD), Basis: basis}
		v.Cases = append(v.Cases, c)
	}
	sort.SliceStable(v.Cases, func(i, j int) bool { return order[v.Cases[i].Name] < order[v.Cases[j].Name] })
}

// caseMultiple is the first multiple a target basis states ("0.51x",
// "11.88 times").
var caseMultiple = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:x\b|×|times\b)`)

// caseSentence is a case's price in one plain sentence, written in code
// from the basis key and multiple the case names and the peers' median
// computed from the facts: "If JUP traded at its peers' median of 11.9
// times a day of trading, it would be at $0.16." "" when the basis names no
// key or no multiple.
func caseSentence(sym, basis string, target float64, vb *eBases) string {
	m := basisKeyLead.FindStringSubmatch(basis)
	if m == nil {
		return ""
	}
	key := m[1]
	median := 0.0
	if vb != nil {
		for _, b := range vb.Bases {
			if b.Key == key {
				median = b.PeerMedian
			}
		}
	}
	x := 0.0
	if mm := caseMultiple.FindStringSubmatch(basis); mm != nil {
		x, _ = strconv.ParseFloat(mm[1], 64)
	} else if median > 0 && strings.Contains(strings.ToLower(basis), "median") {
		x = median // "peer median multiple of 20.34 applied to …"
	}
	if x <= 0 {
		return ""
	}
	of := map[string]string{"fees": "a year of fees", "fdv_fees": "a year of fees, counting every coin still to come out",
		"volume": "a day of trading"}[key]
	at := ", it would be at " + reading.Price(target) + "."
	switch {
	case median > 0 && math.Abs(x/median-1) < 0.03:
		return "If " + sym + " traded at its peers' median of " + multiple(median) + " times " + of + at
	case median > 0 && x < median:
		return "If " + sym + " traded at " + multiple(x) + " times " + of + ", below its peers' median of " + multiple(median) + " times" + at
	case median > 0:
		return "If " + sym + " traded at " + multiple(x) + " times " + of + ", above its peers' median of " + multiple(median) + " times" + at
	}
	return "If " + sym + " traded at " + multiple(x) + " times " + of + at
}

// multiple prints a multiple to two places under 10 and one above
// (0.51, 2.04, 11.9), without trailing zeros.
func multiple(v float64) string {
	f := "%.2f"
	if v >= 10 {
		f = "%.1f"
	}
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf(f, v), "0"), ".")
}

// basisKeyLead is a target basis's leading key ("fees: ", "fdv_fees - ").
var basisKeyLead = regexp.MustCompile(`^\s*(fdv_fees|fees|volume)\s*[:,;\-–—]?\s*`)

// basisWords is a case's basis for the reader: its key goes and the
// multiples' field names read as words.
func basisWords(t string) string {
	t = basisKeyLead.ReplaceAllString(t, "")
	t = strings.NewReplacer("fdv_fees", "the value with every coin out against a year of fees", "mcap_to_fees", "market value against a year of fees",
		"mcap_to_volume", "market value against a day of trading", "value_bases", "the figures").Replace(t)
	t = clean(t)
	if t == "" {
		return ""
	}
	return strings.ToUpper(t[:1]) + t[1:]
}

// valueBases lists the multiples computed from the facts and the peer set.
func valueBases(v *Valuation, vb *eBases, used map[string]bool, sym string) {
	if vb == nil {
		return
	}
	words := map[string]string{"fees": "a year of fees", "fdv_fees": "a year of fees", "volume": "a day of trading"}
	for _, b := range vb.Bases {
		if b.Key == "" || b.Implied <= 0 {
			continue
		}
		v.Bases = append(v.Bases, ValueBasis{Key: b.Key, Label: b.Label, Multiple: b.Multiple, PeerMedian: b.PeerMedian, PeersUsed: b.PeersUsed,
			ImpliedUSD: b.Implied, UsedForValue: used[b.Key],
			Display: fmt.Sprintf("%s is at %s times %s; its peers' median is %s times, which would put it at %s.",
				sym, trim(b.Multiple), words[b.Key], trim(b.PeerMedian), reading.Price(b.Implied))})
	}
	if vb.Category != nil && len(vb.Peers) > 0 {
		ps := &PeerSet{Category: vb.Category.Name, Coins: []Peer{}}
		for _, x := range vb.Peers {
			ps.Coins = append(ps.Coins, Peer{Symbol: x.Symbol, Name: x.Name, MarketCapUSD: x.MarketCap, Fees30dUSD: x.Fees30d,
				Volume24hUSD: x.Volume, FeesMultiple: x.FeesMultiple, VolumeMultiple: x.VolumeMulti})
		}
		ps.Line = fmt.Sprintf("%s is compared with the %d largest coins in CoinGecko's %s category.", sym, len(ps.Coins), vb.Category.Name)
		v.Peers = ps
	}
}

// basisLine says what the fair value was worked from, in one sentence.
func basisLine(v *Valuation, sym string) string {
	var on []string
	for _, b := range v.Bases {
		if b.UsedForValue {
			on = append(on, strings.ToLower(b.Label[:1])+b.Label[1:])
		}
	}
	if len(on) == 0 {
		return ""
	}
	l := "Worked from " + strings.Join(on, " and ")
	if v.Peers != nil {
		l += ", set against " + sym + "'s peers in CoinGecko's " + v.Peers.Category + " category"
	}
	return l + ", with each case's price weighted by its chance."
}

// valuationMethod lists how the research measured value and the coins it
// compared with, from its own valuation block.
func valuationMethod(v *Valuation, f *Found, p *Pack) {
	if f.Run != nil && f.Run.Run.Report != nil && f.Run.Run.Report.Valuation != nil {
		val := f.Run.Run.Report.Valuation
		step := func(lead, text string) {
			if t := clean(text); t != "" && !strings.EqualFold(t, "none") && !strings.EqualFold(t, "n/a") && !strings.EqualFold(trimDot(t), "no edge") {
				v.Method = append(v.Method, lead+t)
			}
		}
		step("Value was measured in: ", val.MeasuredIn)
		step("", val.Basis)
		step("What today's price assumes: ", val.Implied)
		step("What could still go wrong: ", val.Margin)
		for _, c := range val.Comparables {
			t := clean(c)
			if t == "" {
				continue
			}
			cmp := Compared{Name: t, Source: Source{Kind: "data"}}
			if m := urlIn.FindString(c); m != "" {
				m = strings.TrimRight(m, ".,;)")
				name, link, kind := humanSource(m, p)
				cmp.Source = Source{Name: name, URL: link, Kind: kind}
				cmp.Name = strings.TrimSpace(strings.Trim(strings.TrimSpace(strings.Replace(t, m, "", 1)), "(),;:-"))
			}
			v.ComparedWith = append(v.ComparedWith, cmp)
		}
	}
}

var urlIn = regexp.MustCompile(`https?://[^\s)\]]+`)

var (
	percentWord = regexp.MustCompile(`(-?\d[\d,]*(?:\.\d+)?) percent\b`)
	usdWord     = regexp.MustCompile(`(\d[\d,]*(?:\.\d+)?) (?:USD|US dollars)\b`)
)

// plainFigures writes "15.0 percent" as 15% and "450000000 USD" as
// $450.0 million, the way the rest of the page writes figures.
func plainFigures(s string) string {
	s = percentWord.ReplaceAllStringFunc(s, func(m string) string {
		v, err := strconv.ParseFloat(strings.ReplaceAll(percentWord.FindStringSubmatch(m)[1], ",", ""), 64)
		if err != nil {
			return m
		}
		return trim(v) + "%"
	})
	return usdWord.ReplaceAllStringFunc(s, func(m string) string {
		v, err := strconv.ParseFloat(strings.ReplaceAll(usdWord.FindStringSubmatch(m)[1], ",", ""), 64)
		if err != nil {
			return m
		}
		if v < 1000 {
			return "$" + trim(v)
		}
		return reading.Money(v)
	})
}
