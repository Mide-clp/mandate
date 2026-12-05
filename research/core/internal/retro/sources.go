package retro

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// Fetcher is the one method of clients.Client the source check uses.
type Fetcher interface {
	Do(ctx context.Context, method, url string, headers map[string]string, body []byte) (*clients.Resp, error)
}

// MaxSourceChecksPerRun bounds one day's re-fetches.
const MaxSourceChecksPerRun = 2000

// CheckSourcesWith re-fetches every cited evidence URL not yet checked today,
// hashes the body and records alive (same hash as the stored snapshot),
// changed (a different hash) or gone (a 4xx or 5xx after retries, or a
// network failure). A URL cited by several evidence rows is fetched once per
// run because the client memoises GETs; the memo is reset at the start.
// Returns how many evidence rows were recorded.
func CheckSourcesWith(ctx context.Context, store Store, fetch Fetcher, now time.Time) (int, error) {
	if c, ok := fetch.(*clients.Client); ok {
		c.ResetMemo()
	}
	since := dayOf(now)
	due, err := store.SourcesDue(ctx, since, MaxSourceChecksPerRun)
	if err != nil {
		return 0, err
	}
	type result struct {
		status string
		hash   string
		code   int
	}
	byURL := map[string]result{}
	n := 0
	for _, src := range due {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		res, seen := byURL[src.URL]
		if !seen {
			resp, err := fetch.Do(ctx, http.MethodGet, src.URL, nil, nil)
			switch {
			case err != nil && resp == nil:
				res = result{status: "gone"}
			case resp.Status >= 400:
				res = result{status: "gone", hash: resp.Hash, code: resp.Status}
			default:
				res = result{status: "alive", hash: resp.Hash, code: resp.Status}
			}
			byURL[src.URL] = res
		}
		status := res.status
		if status == "alive" && src.BaselineHash != "" && res.hash != src.BaselineHash {
			status = "changed"
		}
		if err := store.RecordSourceCheck(ctx, SourceCheck{
			EvidenceID: src.EvidenceID, CheckedAt: now, Status: status, Hash: res.hash, HTTPStatus: res.code,
		}); err != nil {
			return n, err
		}
		n++
	}
	if len(due) == MaxSourceChecksPerRun {
		log.Printf("retro: source checks hit the per-run cap of %d; the rest wait for tomorrow", MaxSourceChecksPerRun)
	}
	return n, nil
}
