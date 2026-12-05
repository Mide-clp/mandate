package trading

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/trading/policy"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// DecisionPrompt is an automatic decision the policy would have promoted,
// written as a prompt for the operator instead of a buy (migration 0057).
// The policy itself never returns it.
const DecisionPrompt = "prompt"

// PromptTTL is how long a prompt stays open; an older one expires unbought,
// as a report past the policy's own age limit would be refused anyway.
const PromptTTL = 48 * time.Hour

// ErrPromptClosed is returned when a prompt was already accepted, dismissed
// or expired, or is not a prompt at all.
var ErrPromptClosed = errors.New("this prompt is no longer open")

// PromptKey is the dedupe key of a prompt's notification.
func PromptKey(authorizationID string) string {
	return notify.Key(notify.PaperBuyPrompt, authorizationID)
}

// raisePrompt writes the prompt's needs_you notification. A failure is
// logged, never returned: the authorization row is the record, and the
// console lists open prompts from it too.
func raisePrompt(ctx context.Context, pool *pgxpool.Pool, authID string, r *reportRow, subj *policy.Subject, d policy.Decision, mode string) {
	name := subj.Name
	if name == "" {
		name = "a token"
	}
	title := fmt.Sprintf("The %s policy would buy %s: accept or dismiss", mode, name)
	body := fmt.Sprintf("Score %.0f, confidence %.2f: the policy would size it at %.4f SOL in %s mode. Nothing is bought until you accept; "+
		"accepting runs the same policy and caps again as your own decision.", r.ScoreTotal, r.Confidence, d.SizeSOL, mode)
	_, err := notify.Notify(ctx, pool, notify.N{Kind: notify.PaperBuyPrompt, Severity: notify.NeedsYou, Title: title, Body: body,
		Href: "/assets/" + subj.ID, SubjectID: subj.ID, Entity: "authorization", EntityID: authID, DedupeKey: PromptKey(authID),
		Payload: map[string]any{"authorization_id": authID, "report_id": r.ID, "size_sol": d.SizeSOL, "mode": mode, "mint": subj.Mint,
			"score": r.ScoreTotal, "confidence": r.Confidence, "actions": []string{"accept", "dismiss"}}})
	if err != nil {
		log.Printf("trading: prompt %s: notification: %v", authID, err)
	}
}

// openPrompt reads an open prompt's report, or ErrPromptClosed.
func openPrompt(ctx context.Context, pool *pgxpool.Pool, authID string) (string, error) {
	var reportID string
	var status *string
	var decision string
	err := pool.QueryRow(ctx, `select coalesce(report_id::text, ''), decision, prompt_status from authorizations where id = $1`, authID).
		Scan(&reportID, &decision, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", pgx.ErrNoRows
	}
	if err != nil {
		return "", err
	}
	if decision != DecisionPrompt || status == nil || *status != "open" || reportID == "" {
		return "", ErrPromptClosed
	}
	return reportID, nil
}

// AcceptPrompt is the operator accepting an open prompt: one manual
// authorization of the same report, through the same policy, caps and halt
// (Authorize with Manual), then the prompt closes as accepted with a link to
// that authorization and its notification resolves. When the policy now
// says no (the report aged, the caps filled), the prompt still closes and
// the manual row says why.
func AcceptPrompt(ctx context.Context, pool *pgxpool.Pool, jup *clients.Jupiter, authID, actor string) (*Outcome, error) {
	reportID, err := openPrompt(ctx, pool, authID)
	if err != nil {
		return nil, err
	}
	out, err := Authorize(ctx, pool, jup, reportID, &Manual{Actor: actor, Reason: "accepted the paper policy's prompt"})
	if err != nil {
		return nil, err
	}
	if err := closePrompt(ctx, pool, authID, "accepted", actor, out.AuthorizationID); err != nil {
		return out, err
	}
	return out, nil
}

// DismissPrompt closes an open prompt unbought.
func DismissPrompt(ctx context.Context, pool *pgxpool.Pool, authID, actor, reason string) error {
	if _, err := openPrompt(ctx, pool, authID); err != nil {
		return err
	}
	if err := closePrompt(ctx, pool, authID, "dismissed", actor, ""); err != nil {
		return err
	}
	emit(ctx, pool, "You", events.Rejected, "trading.prompt", "authorization", authID, map[string]any{"decision": "dismissed", "reason": reason, "actor": actor})
	return nil
}

func closePrompt(ctx context.Context, pool *pgxpool.Pool, authID, status, actor, manualID string) error {
	var link any
	if manualID != "" {
		link = manualID
	}
	tag, err := pool.Exec(ctx, `update authorizations set prompt_status = $2, prompt_decided_at = now(), prompt_decided_by = $3,
		prompt_authorization_id = $4 where id = $1 and prompt_status = 'open'`, authID, status, actor, link)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrPromptClosed
	}
	_, err = notify.Resolve(ctx, pool, PromptKey(authID))
	return err
}

// ExpirePrompts closes prompts older than PromptTTL unbought and resolves
// their notifications. The promoter calls it every pass.
func ExpirePrompts(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	rows, err := pool.Query(ctx, `update authorizations set prompt_status = 'expired', prompt_decided_at = now(), prompt_decided_by = 'mandate'
		where prompt_status = 'open' and created_at < $1 returning id::text`, now.Add(-PromptTTL))
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := notify.Resolve(ctx, pool, PromptKey(id)); err != nil {
			return len(ids), err
		}
	}
	return len(ids), nil
}
