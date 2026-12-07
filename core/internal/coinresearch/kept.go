package coinresearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// keptSQL is the engine subjects of the coins a user still has: held in a
// wallet or a treasury (read in the last 7 days), or on someone's list. A
// coin only entered for research is not kept: its research stays readable,
// but it gets no daily check and no research again.
const keptSQL = `select distinct r.subject_id from mandate.research_subject r
	where r.subject_id <> '' and (
		exists (select 1 from mandate.analyst_holding h where h.mint = r.mint and h.judged and h.read_at > now() - interval '7 days')
		or exists (select 1 from mandate.user_list l where l.mint = r.mint))
	order by 1`

// Kept lists the engine subjects of the coins a user still has.
func (s *Store) Kept(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, keptSQL)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Keep tells the engine which subjects users still have (PUT
// /api/kept-subjects): only those get the daily data snapshot, the daily
// condition check and research again. It needs the engine's write token.
func (e *Engine) Keep(ctx context.Context, ids []string) error {
	tok := ""
	if e.Token != nil {
		tok = strings.TrimSpace(e.Token())
	}
	if tok == "" {
		return fmt.Errorf("%w: no write token", errEngine)
	}
	if ids == nil {
		ids = []string{}
	}
	b, _ := json.Marshal(map[string][]string{"subject_ids": ids})
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, strings.TrimRight(e.BaseURL, "/")+"/api/kept-subjects", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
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
	return nil
}

// KeepLoop sends the kept subjects to the engine now and every tick, until
// ctx ends.
func (s *Service) KeepLoop(ctx context.Context, every time.Duration, logf func(string, ...any)) {
	last := ""
	for {
		if ids, err := s.Store.Kept(ctx); err == nil {
			key := strings.Join(ids, ",")
			if err := s.Engine.Keep(ctx, ids); err != nil {
				if logf != nil {
					logf("coin research: could not tell the engine which coins users still have: %v", err)
				}
			} else if key != last {
				last = key
				if logf != nil {
					logf("coin research: %d coin(s) users still have get the daily check", len(ids))
				}
			}
		} else if logf != nil {
			logf("coin research: kept coins: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
