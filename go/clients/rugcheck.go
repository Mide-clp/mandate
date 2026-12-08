package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// RugCheck reads api.rugcheck.xyz without a key. The client obeys 429, as the vendor terms require.
// The research gate reads the full report.
// The desk rug screen reads the summary, which is the documented free route.
// It reads the full report only at the 24-hour grade, as a second check.
type RugCheck struct {
	c     *Client
	base  string
	fresh bool // never read or fill the memo of the run
}

func (r *RugCheck) root() string {
	if r.base != "" {
		return r.base
	}
	return "https://api.rugcheck.xyz"
}

// NewDeskRugCheck is RugCheck for a trading desk.
// Calls go through httpc, the transport of the vendor queue.
// It has no wait for each host, no snapshot files and no memo.
// base "" is the public API.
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
	// Raw is the full reply. Full reads more of it.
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

// MaxLPLocked returns the highest LP locked share in the markets of the token.
// It returns -1 when the share is not known.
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

// RugFull is the part of the full report that the desk reads at the 24-hour grade.
// The desk uses rugged as a second check, never as the label.
// The types come from a recorded reply.
// RugCheck gives no schema for this route, and its swagger lists none.
// Thus all fields are optional, and DetectedAt stays text.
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

// Full reads the typed full report from Raw.
// It is separate from Report, so a field with a changed type never causes a failure of the research gate read.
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

// RugSummary is the RugCheck report summary (GET /v1/tokens/{mint}/report/summary).
// It holds the score, the normalised score, the listed risks and the LP locked share, as recorded live.
// A curve token has lpLockedPct 0. The screen ignores this value on the curve.
type RugSummary struct {
	TokenProgram    string          `json:"tokenProgram"`
	TokenType       string          `json:"tokenType"`
	Risks           []RugRisk       `json:"risks"`
	Score           *float64        `json:"score"`
	ScoreNormalised *float64        `json:"score_normalised"`
	LPLockedPct     *float64        `json:"lpLockedPct"`
	Raw             json.RawMessage `json:"-"`
}

// Summary reads the report summary.
// For a mint that RugCheck has not analysed, the reply can be 404 or 400.
// The caller treats this as "not available yet".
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
