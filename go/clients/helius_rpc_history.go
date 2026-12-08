package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// The reads of the trade poller.
// The Free plan of Helius refuses transactionSubscribe.
// On that plan, a desk polls getSignaturesForAddress from its cursor for each watched curve or pool.
// Then it gets the new successful transactions.
// Credits (helius.dev/docs/billing/credits): getSignaturesForAddress 1, getTransaction 1.
// The free key accepts a JSON-RPC batch of getTransaction calls.
// Its billing has no documentation, so the client counts each item as one call.

// SignatureInfo is one row of getSignaturesForAddress.
// Err is the error of the transaction. It is null for a successful transaction.
type SignatureInfo struct {
	Signature string          `json:"signature"`
	Slot      uint64          `json:"slot"`
	BlockTime *int64          `json:"blockTime"`
	Err       json.RawMessage `json:"err"`
}

// Failed reports if the transaction failed on chain.
func (s SignatureInfo) Failed() bool {
	return len(s.Err) > 0 && string(s.Err) != "null"
}

// SignaturesOptions select a page. The newest signature is first.
// Until stops before that signature (exclusive). Before starts after that signature.
// Limit is 1,000 or less.
type SignaturesOptions struct {
	Before string
	Until  string
	Limit  int
}

// SignaturesMax is the maximum number of rows from one getSignaturesForAddress call.
const SignaturesMax = 1000

// TxBatchMax is the maximum number of getTransaction calls in one batch of this client.
const TxBatchMax = 25

// SignaturesForAddress reads one page of the signatures of an address (1 credit).
// The newest is first. The commitment is confirmed.
func (h *HeliusRPC) SignaturesForAddress(ctx context.Context, address string, o SignaturesOptions) ([]SignatureInfo, *Resp, error) {
	if o.Limit <= 0 || o.Limit > SignaturesMax {
		o.Limit = SignaturesMax
	}
	opts := map[string]any{"limit": o.Limit, "commitment": "confirmed"}
	if o.Before != "" {
		opts["before"] = o.Before
	}
	if o.Until != "" {
		opts["until"] = o.Until
	}
	var out []SignatureInfo
	r, err := heliusCall(ctx, h.vx, h.url, "getSignaturesForAddress", 1, []any{address, opts}, &out)
	if err != nil {
		return nil, r, err
	}
	return out, r, nil
}

// Transactions gets up to TxBatchMax transactions in one JSON-RPC batch of getTransaction.
// The options are base64, maxSupportedTransactionVersion 1 and confirmed. Each costs one credit.
// The result has one entry for each signature, in order.
// The entry is the raw getTransaction result, or nil when the node does not have it yet.
// An error item causes a failure of the full call, so the caller tries the batch again.
func (h *HeliusRPC) Transactions(ctx context.Context, sigs []string) ([]json.RawMessage, *Resp, error) {
	if len(sigs) == 0 {
		return nil, nil, nil
	}
	if len(sigs) > TxBatchMax {
		return nil, nil, fmt.Errorf("getTransaction batch: at most %d, got %d", TxBatchMax, len(sigs))
	}
	if h.vx == nil {
		return nil, nil, fmt.Errorf("helius: client not configured")
	}
	reqs := make([]map[string]any, len(sigs))
	for i, s := range sigs {
		reqs[i] = map[string]any{"jsonrpc": "2.0", "id": i, "method": "getTransaction",
			"params": []any{s, map[string]any{"encoding": "base64", "maxSupportedTransactionVersion": 1, "commitment": "confirmed"}}}
	}
	body, err := json.Marshal(reqs)
	if err != nil {
		return nil, nil, err
	}
	out := make([]json.RawMessage, len(sigs))
	r, err := h.vx.doChecked(ctx, "getTransaction", float64(len(sigs)), http.MethodPost, h.url, nil, body, func(b []byte) error {
		var items []struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(b, &items); err != nil {
			return fmt.Errorf("decode getTransaction batch: %w", err)
		}
		for _, it := range items {
			if it.Error != nil {
				return &RPCError{Method: "getTransaction", Code: it.Error.Code, Message: RedactText(it.Error.Message)}
			}
			if it.ID < 0 || it.ID >= len(out) {
				return fmt.Errorf("getTransaction batch: unknown id %d", it.ID)
			}
			if len(it.Result) > 0 && string(it.Result) != "null" {
				out[it.ID] = append(json.RawMessage(nil), it.Result...)
			}
		}
		return nil
	})
	if err != nil {
		return nil, r, err
	}
	return out, r, nil
}
