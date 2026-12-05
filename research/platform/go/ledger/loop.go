package ledger

import (
	"context"
	"log"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// Loop runs the reconciliation cadences and the nightly audit: the DeepSeek
// balance at start, every hour and so at 00:00 UTC; the Anthropic report
// every 5 minutes for today when an Admin key exists, with the closed day
// re-fetched at 00:10 and 06:00 UTC; the audit at 00:20 UTC, and at start
// when that slot went by while the core was down.
func (s *Service) Loop(ctx context.Context) {
	if s.DeepSeekKey != "" {
		if err := s.SampleDeepSeekBalance(ctx); err != nil {
			log.Printf("ledger: deepseek balance: %v", err)
		}
	}
	if s.AdminKey != "" {
		if err := s.FetchAnthropicCostReport(ctx, Today(s.now())); err != nil {
			log.Printf("ledger: anthropic cost_report: %v", err)
		}
	}
	// The nightly audit catches up at start when its 00:20 slot went by
	// while the core was down (loop_runs, migration 0017).
	auditLast, auditKnown := loops.LastFinished(ctx, s.Pool, AuditLoopName)
	if now := s.now().UTC(); s.auditOverdue(ctx, auditLast, auditKnown, now) {
		log.Printf("ledger: nightly audit overdue; running now")
		s.nightly(ctx, now)
		auditLast, auditKnown = s.now().UTC(), true
	}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	lastHour, lastFive := -1, -1
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		now := s.now().UTC()
		if now.Hour() != lastHour {
			lastHour = now.Hour()
			if s.DeepSeekKey != "" {
				if err := s.SampleDeepSeekBalance(ctx); err != nil {
					log.Printf("ledger: deepseek balance: %v", err)
				}
			}
		}
		if s.AdminKey != "" && now.Minute()/5 != lastFive {
			lastFive = now.Minute() / 5
			if err := s.FetchAnthropicCostReport(ctx, Today(now)); err != nil {
				log.Printf("ledger: anthropic cost_report: %v", err)
			}
			if (now.Hour() == 0 && now.Minute() >= 10 && now.Minute() < 15) || (now.Hour() == 6 && now.Minute() < 5) {
				if err := s.FetchAnthropicCostReport(ctx, Today(now.Add(-24*time.Hour))); err != nil {
					log.Printf("ledger: anthropic cost_report (closed day): %v", err)
				}
			}
		}
		if s.auditOverdue(ctx, auditLast, auditKnown, now) {
			s.nightly(ctx, now)
			auditLast, auditKnown = s.now().UTC(), true
		}
	}
}

// AuditLoopName is the loop_runs row of the nightly audit, due at
// AuditHour:AuditMinute UTC.
const (
	AuditLoopName = "ledger.audit"
	AuditHour     = 0
	AuditMinute   = 20
)

// nightly is the audit and the reconciliation inbox, recorded in loop_runs.
func (s *Service) nightly(ctx context.Context, now time.Time) {
	_ = loops.Run(ctx, s.Pool, AuditLoopName, s.now, func() error {
		_, auditErr := Audit(ctx, s.Pool)
		if auditErr != nil {
			log.Printf("ledger: audit: %v", auditErr)
		}
		from := Today(now.Add(-72 * time.Hour))
		rows, err := Reconciliation(ctx, s.Pool, from, Today(now), now, s.MethodFor)
		if err != nil {
			return err
		}
		s.Inbox(ctx, rows)
		return auditErr
	})
}

// auditOverdue reads the audit time from Settings (schedule_audit, in the
// operator's zone), AuditHour:AuditMinute UTC when unset.
func (s *Service) auditOverdue(ctx context.Context, last time.Time, known bool, now time.Time) bool {
	hh, mm, loc := knobs.SlotOf(s.Pool, "schedule_audit", AuditHour, AuditMinute)(ctx)
	return loops.OverdueIn(last, known, now, hh, mm, loc)
}
