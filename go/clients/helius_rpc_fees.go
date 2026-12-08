package clients

import (
	"context"
	"fmt"
)

// PriorityFeeLevels are the levels of getPriorityFeeEstimate (helius.dev priority fee docs).
// The unit is microlamports per compute unit.
// The levels are min, low p25, medium p50, high p75, veryHigh above p95 with a margin, and unsafeMax.
type PriorityFeeLevels struct {
	Min       float64 `json:"min"`
	Low       float64 `json:"low"`
	Medium    float64 `json:"medium"`
	High      float64 `json:"high"`
	VeryHigh  float64 `json:"veryHigh"`
	UnsafeMax float64 `json:"unsafeMax"`
}

// PriorityFeeMax is the maximum number of account keys for one estimate.
const PriorityFeeMax = 128

// PriorityFeeEstimate asks Helius for all priority fee levels in the recent slots.
// The levels are for transactions that write accounts: the curve or pool of the swap and its vaults.
// The cost is 1 credit, as for a standard RPC call.
func (h *HeliusRPC) PriorityFeeEstimate(ctx context.Context, accounts []string) (*PriorityFeeLevels, *Resp, error) {
	if len(accounts) == 0 {
		return nil, nil, fmt.Errorf("getPriorityFeeEstimate: no account keys")
	}
	if len(accounts) > PriorityFeeMax {
		return nil, nil, fmt.Errorf("getPriorityFeeEstimate: at most %d account keys, got %d", PriorityFeeMax, len(accounts))
	}
	var out struct {
		Levels *PriorityFeeLevels `json:"priorityFeeLevels"`
	}
	params := []any{map[string]any{"accountKeys": accounts, "options": map[string]any{"includeAllPriorityFeeLevels": true}}}
	r, err := heliusCall(ctx, h.vx, h.url, "getPriorityFeeEstimate", 1, params, &out)
	if err != nil {
		return nil, r, err
	}
	if out.Levels == nil {
		return nil, r, fmt.Errorf("getPriorityFeeEstimate: no priorityFeeLevels in the reply")
	}
	return out.Levels, r, nil
}
