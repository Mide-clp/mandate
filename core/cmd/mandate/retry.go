package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
)

// Retries of refused notes (audit S2; internal/notes retry.go). Every
// notes.RetryCheckEvery the retries loop tries again today's notes the AI
// provider turned away, once it answers again, and logs once each batch
// whose notes failed (audit D7).

// checkModel is the model of the one-word check: the cheapest in the price
// table (0.75 / 3.75 USD per million tokens in / out, 2026-12-03.1).
const (
	checkModel     = "gemini-3.8-flash"
	checkUSDIn     = 0.75 / 1e6
	checkUSDOut    = 3.75 / 1e6
	checkEndpoint  = "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
	checkMaxTokens = 1
)

// geminiCheck asks Gemini for one token, through the endpoint the worker's
// notes use, and records its cost against the notes' daily AI limit. 200:
// it answers; 401 or 403: it still turns requests away; anything else: no
// answer either way. The key goes in a header, never in a URL or a log.
func geminiCheck(db notes.DB, endpoint string, client *http.Client) notes.ProviderCheck {
	return func(ctx context.Context) (bool, error) {
		key := keys.Value(keys.Gemini)
		if key == "" {
			return false, fmt.Errorf("no Gemini key")
		}
		body := fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"Say ok."}],"max_tokens":%d}`, checkModel, checkMaxTokens)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(body))
		if err != nil {
			return false, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := client.Do(req)
		if err != nil {
			return false, fmt.Errorf("%s", clients.RedactText(err.Error()))
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		switch {
		case resp.StatusCode == http.StatusOK:
			// about 4 tokens in, 1 out; recorded so the daily AI limit counts it
			if err := db.AddCost(ctx, nil, "check", checkModel, 4, checkMaxTokens, 4*checkUSDIn+checkMaxTokens*checkUSDOut); err != nil {
				log.Printf("notes: the check's cost: %s", clients.RedactText(err.Error()))
			}
			return true, nil
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			return false, nil
		}
		return false, fmt.Errorf("status %d", resp.StatusCode)
	}
}

// retryLoop runs the retries and the batch log every notes.RetryCheckEvery.
func retryLoop(ctx context.Context, pool *pgxpool.Pool, svc *notes.Service) {
	check := geminiCheck(svc.DB, checkEndpoint, &http.Client{Timeout: 20 * time.Second})
	loops.Go(ctx, "note_retries", func(ctx context.Context) {
		said := ""
		for {
			_ = loops.Run(ctx, pool, "note_retries", time.Now, func() error {
				rctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
				defer cancel()
				if err := svc.SayBatchFailures(rctx); err != nil {
					log.Printf("notes: batches: %s", clients.RedactText(err.Error()))
				}
				res, err := svc.RetryRefused(rctx, check, notesCallsLeft(pool))
				if err != nil {
					log.Printf("notes: retries: %s", clients.RedactText(err.Error()))
				}
				if msg := res.String(); res.Due > 0 && (res.Started+res.Skipped > 0 || msg != said) {
					log.Printf("notes: retries: %s", msg)
					said = msg
				}
				return nil
			})
			select {
			case <-ctx.Done():
				return
			case <-time.After(notes.RetryCheckEvery):
			}
		}
	})
}
