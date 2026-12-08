package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Jito reads the public tip floor (GET bundles.jito.wtf/api/v1/bundles/tip_floor).
// The tip floor gives the landed tip percentiles in SOL over the recent window.
// It needs no key. The limit is 1 request a second for each IP.
// Thus the client has its own limiter at that rate.
// Callers keep the floor for some time. The desk fee market keeps it for 10 s.
// Jito has no plan and no credits, so the client does not meter it.
type Jito struct {
	http    *http.Client
	base    string
	limiter *limiter
}

// JitoBase is the public API root of the block engine.
const JitoBase = "https://bundles.jito.wtf"

// NewJito makes a client at the public limit.
func NewJito() *Jito {
	return &Jito{http: &http.Client{Timeout: 10 * time.Second}, base: JitoBase, limiter: newLimiter(time.Second, 1)}
}

// NewTestJito connects the client to a test server, with no limiter wait.
func NewTestJito(base string) *Jito {
	return &Jito{http: &http.Client{}, base: strings.TrimRight(base, "/"), limiter: newLimiter(0, 1)}
}

// TipFloor is one row of the tip floor reply, in SOL.
type TipFloor struct {
	Time   string  `json:"time"`
	P25    float64 `json:"landed_tips_25th_percentile"`
	P50    float64 `json:"landed_tips_50th_percentile"`
	P75    float64 `json:"landed_tips_75th_percentile"`
	P95    float64 `json:"landed_tips_95th_percentile"`
	P99    float64 `json:"landed_tips_99th_percentile"`
	EMAP50 float64 `json:"ema_landed_tips_50th_percentile"`
}

// Percentiles returns the floor by name ("p25" to "p99"), as the desk stores it.
func (f TipFloor) Percentiles() map[string]float64 {
	return map[string]float64{"p25": f.P25, "p50": f.P50, "p75": f.P75, "p95": f.P95, "p99": f.P99}
}

// TipFloor reads the newest tip floor.
func (j *Jito) TipFloor(ctx context.Context) (*TipFloor, error) {
	if err := j.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	u := j.base + "/api/v1/bundles/tip_floor"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	resp, err := j.http.Do(req)
	if err != nil {
		return nil, safeErr(u, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, safeErr(u, err)
	}
	if resp.StatusCode >= 300 {
		return nil, &StatusError{Vendor: "jito", Endpoint: "tip_floor", Status: resp.StatusCode}
	}
	var rows []TipFloor
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, fmt.Errorf("decode jito tip_floor: %w", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("jito tip_floor: empty reply")
	}
	return &rows[0], nil
}
