package clients

import (
	"context"
	"fmt"
)

// PriorityFeeLevels are getPriorityFeeEstimate's levels in microlamports per
// compute unit (helius.dev priority fee docs, 8 Nov 2026): min, low p25,
// medium p50, high p75, veryHigh above p95 with headroom, unsafeMax the max.
type PriorityFeeLevels struct {
	Min       float64 `json:"min"`
	Low       float64 `json:"low"`
	Medium    float64 `json:"medium"`
	High      float64 `json:"high"`
	VeryHigh  float64 `json:"veryHigh"`
	UnsafeMax float64 `json:"unsafeMax"`
}

// PriorityFeeMax is the most account keys one estimate is scoped to.
const PriorityFeeMax = 128

// PriorityFeeEstimate asks Helius for every priority fee level over the
// recent slots for transactions that write accounts (the swap's curve or
// pool and its vaults). 1 credit (standard RPC, U by inference as for
// getMultipleAccounts).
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
