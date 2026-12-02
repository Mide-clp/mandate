package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// RugCheck reads api.rugcheck.xyz keyless (vendor terms R2: 429 honoured).
// The research gate reads the full report; Meme Desk's rug screen reads the
// summary (the documented free route, the M3 brief 13) and the full report
// only at the 24 hour grade, as a cross check.
type RugCheck struct {
	c     *Client
	base  string
	fresh bool // never read or fill the client's per run memo (Meme Desk)
}

func (r *RugCheck) root() string {
	if r.base != "" {
		return r.base
	}
	return "https://api.rugcheck.xyz"
}

// NewDeskRugCheck is RugCheck for Meme Desk: calls go through httpc (the
// vendor queue's transport), with no per host wait, no snapshot files and
// no per run memo. base "" is the public API.
func NewDeskRugCheck(httpc *http.Client, base string) *RugCheck {
	return &RugCheck{c: newDeskClient(httpc), base: strings.TrimRight(base, "/"), fresh: true}
}

func (r *RugCheck) ctx(ctx context.Context) context.Context {
	if r.fresh {
		return Fresh(ctx)
	}
	return ctx
}

// RugRisk is one risk RugCheck lists.
type RugRisk struct {
	Name        string  `json:"name"`
	Value       string  `json:"value"`
	Level       string  `json:"level"` // danger, warn, info
	Description string  `json:"description"`
	Score       float64 `json:"score"`
}

type RugReport struct {
	Score float64 `json:"score"`
	Risks []struct {
		Name        string  `json:"name"`
		Level       string  `json:"level"`
		Description string  `json:"description"`
		Score       float64 `json:"score"`
	} `json:"risks"`
	Markets []struct {
		MarketType string `json:"marketType"`
		LP         struct {
			LPLockedPct float64 `json:"lpLockedPct"`
		} `json:"lp"`
	} `json:"markets"`
	// Raw is the whole reply; Full reads more of it.
	Raw json.RawMessage `json:"-"`
}

// Report reads the full report (GET /v1/tokens/{mint}/report).
func (r *RugCheck) Report(ctx context.Context, mint string) (*RugReport, *Resp, error) {
	var out RugReport
	resp, err := r.c.GetJSON(r.ctx(ctx), r.root()+"/v1/tokens/"+mint+"/report", nil, &out)
	if resp != nil {
		out.Raw = resp.Body
	}
	return &out, resp, err
}

// MaxLPLocked is the highest LP locked share across the token's markets, or -1 when unknown.
func (rep *RugReport) MaxLPLocked() float64 {
	best := -1.0
	for _, m := range rep.Markets {
		if m.LP.LPLockedPct > best {
			best = m.LP.LPLockedPct
		}
	}
	return best
}

// RugHolder is one top holder in the full report.
type RugHolder struct {
	Address        string  `json:"address"`
	Owner          string  `json:"owner"`
	Amount         uint64  `json:"amount"`
	Decimals       int     `json:"decimals"`
	Pct            float64 `json:"pct"`
	UIAmount       float64 `json:"uiAmount"`
	UIAmountString string  `json:"uiAmountString"`
	Insider        bool    `json:"insider"`
}

// RugFull is the part of the full report the desk reads at the 24 hour
// grade (the M3 brief 8.1: rugged as a cross check, never the label), typed
// from the reply recorded on 8 Nov 2026. RugCheck publishes no schema for
// this route (its swagger lists none), so every field is optional and
// DetectedAt stays text.
type RugFull struct {
	Mint                  string      `json:"mint"`
	TokenProgram          string      `json:"tokenProgram"`
	Creator               string      `json:"creator"`
	CreatorBalance        float64     `json:"creatorBalance"`
	Rugged                bool        `json:"rugged"`
	Score                 float64     `json:"score"`
	ScoreNormalised       float64     `json:"score_normalised"`
	Risks                 []RugRisk   `json:"risks"`
	TopHolders            []RugHolder `json:"topHolders"`
	TotalHolders          int         `json:"totalHolders"`
	GraphInsidersDetected int         `json:"graphInsidersDetected"`
	DetectedAt            string      `json:"detectedAt"`
	Launchpad             *struct {
		Name     string `json:"name"`
		Platform string `json:"platform"`
		URL      string `json:"url"`
	} `json:"launchpad"`
	TokenExtensions json.RawMessage `json:"token_extensions"`
}

// Full reads the typed full report from Raw. It is separate from Report so
// a field whose type drifts never fails the research gate's read.
func (rep *RugReport) Full() (*RugFull, error) {
	if len(rep.Raw) == 0 {
		return nil, fmt.Errorf("rugcheck report: no body")
	}
	var f RugFull
	if err := json.Unmarshal(rep.Raw, &f); err != nil {
		return nil, fmt.Errorf("decode rugcheck report: %w", err)
	}
	return &f, nil
}

// RugSummary is RugCheck's report summary (GET
// /v1/tokens/{mint}/report/summary): the score, the normalised score, the
// listed risks and the LP locked share, as recorded on 8 Nov 2026. A curve
// token reads lpLockedPct 0, which the screen ignores on the curve.
type RugSummary struct {
	TokenProgram    string          `json:"tokenProgram"`
	TokenType       string          `json:"tokenType"`
	Risks           []RugRisk       `json:"risks"`
	Score           *float64        `json:"score"`
	ScoreNormalised *float64        `json:"score_normalised"`
	LPLockedPct     *float64        `json:"lpLockedPct"`
	Raw             json.RawMessage `json:"-"`
}

// Summary reads the report summary. A mint RugCheck has not analysed yet
// may answer 404 or 400; the caller treats that as not there yet.
func (r *RugCheck) Summary(ctx context.Context, mint string) (*RugSummary, *Resp, error) {
	var out RugSummary
	resp, err := r.c.GetJSON(r.ctx(ctx), r.root()+"/v1/tokens/"+mint+"/report/summary", nil, &out)
	if resp != nil {
		out.Raw = resp.Body
	}
	if err != nil {
		return nil, resp, err
	}
	if out.Risks == nil {
		out.Risks = []RugRisk{}
	}
	return &out, resp, nil
}
