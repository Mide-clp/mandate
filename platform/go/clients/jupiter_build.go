package clients

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// BuildRequest is a Swap v2 build for a taker.
// A desk builds each paper order as a live order, but does not sign it.
type BuildRequest struct {
	InputMint   string
	OutputMint  string
	Amount      uint64
	Taker       string
	SlippageBps int
	MaxAccounts int
}

// BuildRaw is GET /swap/v2/build with a taker. It returns the raw reply. The desk decodes the instructions.
// It uses the app's share of the plan rate and the meter, as all other calls do.
// A reply with no route gives ErrNoRoute.
func (j *Jupiter) BuildRaw(ctx context.Context, req BuildRequest) ([]byte, error) {
	q := url.Values{
		"inputMint":  {req.InputMint},
		"outputMint": {req.OutputMint},
		"amount":     {strconv.FormatUint(req.Amount, 10)},
		"taker":      {req.Taker},
	}
	if req.SlippageBps > 0 {
		q.Set("slippageBps", strconv.Itoa(req.SlippageBps))
	}
	if req.MaxAccounts > 0 {
		q.Set("maxAccounts", strconv.Itoa(req.MaxAccounts))
	}
	status, body, err := j.do(ctx, http.MethodGet, "/swap/v2/build", q, nil, nil)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		if strings.Contains(strings.ToLower(string(body)), "route") {
			return nil, fmt.Errorf("%w: %s", ErrNoRoute, trim(body))
		}
		return nil, fmt.Errorf("jupiter build: status %d: %s", status, trim(body))
	}
	return body, nil
}
