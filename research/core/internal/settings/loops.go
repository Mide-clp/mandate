package settings

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/alerts"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/ledger"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// Housekeeping runs the settings that act on their own clock, every ten
// minutes: budget warnings, paused AI service alerts and dropping finds
// below the score floor; and once a day the retention rules. Every rule is
// off (or alert only) until the operator sets it. The dead token rule
// (dead_token_days) is the scheduler's (scheduler.DeadTokens): a
// DexScreener pair rule that deletes nothing.
func Housekeeping(ctx context.Context, pool *pgxpool.Pool) {
	sender := &alerts.ChannelSender{Pool: pool, N: alerts.NewNotifier()}
	lastRetention := ""
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		HousekeepOnce(ctx, pool, sender)
		if day := time.Now().UTC().Format("2006-01-02"); day != lastRetention {
			lastRetention = day
			if n, err := Retention(ctx, pool, os.Getenv("MANDATE_RESEARCH_WORKSPACE")); err != nil {
				logf("settings: retention: %v", err)
			} else if n > 0 {
				logf("settings: retention removed %d row(s)", n)
			}
		}
	}
}

// HousekeepOnce is one pass; exported for tests.
func HousekeepOnce(ctx context.Context, pool *pgxpool.Pool, sender alerts.Sender) {
	for _, step := range []struct {
		name string
		fn   func() error
	}{
		{"budget warnings", func() error { return BudgetWarnings(ctx, pool, sender) }},
		{"paused services", func() error { return PausedAlerts(ctx, pool, sender) }},
		{"score floor", func() error { _, err := DropBelowScore(ctx, pool); return err }},
	} {
		if err := step.fn(); err != nil {
			logf("settings: %s: %v", step.name, err)
		}
	}
}

// BudgetWarnings raises one alert per warning point crossed, per budget day
// and per month.
func BudgetWarnings(ctx context.Context, pool *pgxpool.Pool, sender alerts.Sender) error {
	b, err := GetBudgets(ctx, pool)
	if err != nil {
		return err
	}
	sp, err := SpendNow(ctx, pool)
	if err != nil {
		return err
	}
	loc := knobs.Location(ctx, pool)
	day := time.Now().UTC().Format("2006-01-02")
	if sp.BudgetDay == "local" {
		day = time.Now().In(loc).Format("2006-01-02")
	}
	check := func(scope, key string, spent decimal.Decimal, cap *decimal.Decimal) error {
		if cap == nil || !cap.IsPositive() {
			return nil
		}
		pct, _ := spent.Div(*cap).Mul(decimal.NewFromInt(100)).Float64()
		for _, p := range b.WarnPercents {
			if pct < float64(p) {
				continue
			}
			sev := "watch"
			if p >= 100 {
				sev = "act"
			}
			title := fmt.Sprintf("%s AI spend passed %d%% of the budget", scope, p)
			body := fmt.Sprintf("Spent %s of %s.", ledger.FormatUSD(spent), ledger.FormatUSD(*cap))
			if p >= 100 {
				if b.AtCap == "stop" {
					body += " Mandate stops and waits for you, as set."
				} else {
					body += " New AI work waits until the budget resets."
				}
			}
			if err := alerts.Raise(ctx, pool, sender, "budget_threshold", fmt.Sprintf("budget:%s:%d", key, p), sev, title, body); err != nil {
				return err
			}
		}
		return nil
	}
	if err := check("Today's", "day:"+day, sp.Today, b.DailyUSD); err != nil {
		return err
	}
	return check("This month's", "month:"+day[:7], sp.Month, b.MonthlyUSD)
}

// PausedAlerts raises one alert each time an AI service the operator has
// on goes into a cooldown.
func PausedAlerts(ctx context.Context, pool *pgxpool.Pool, sender alerts.Sender) error {
	rows, err := pool.Query(ctx, `select ps.provider, coalesce(ps.reason, ''), ps.cooldown_until, ps.updated_at
		from provider_status ps left join provider_settings st on st.provider = ps.provider
		where not ps.available and (ps.cooldown_until is null or ps.cooldown_until > now()) and coalesce(st.enabled, true)`)
	if err != nil {
		return err
	}
	type paused struct {
		p, reason string
		until     *time.Time
		at        time.Time
	}
	var ps []paused
	for rows.Next() {
		var x paused
		if rows.Scan(&x.p, &x.reason, &x.until, &x.at) == nil {
			ps = append(ps, x)
		}
	}
	rows.Close()
	for _, x := range ps {
		body := "Jobs use the next AI in each list meanwhile."
		if x.until != nil {
			body = "It tries again at " + x.until.UTC().Format("15:04") + " UTC. " + body
		}
		if x.reason != "" {
			body = trim(x.reason) + ". " + body
		}
		if err := alerts.Raise(ctx, pool, sender, "provider_paused", fmt.Sprintf("paused:%s:%d", x.p, x.at.Unix()), "watch",
			providerLabel(x.p)+" is paused", body); err != nil {
			return err
		}
	}
	return nil
}

// DropBelowScore drops researched finds whose newest report scores under
// the drop_below_score setting (0 is off).
func DropBelowScore(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	floor := knobs.Int(ctx, pool, "drop_below_score")
	if floor <= 0 {
		return 0, nil
	}
	rows, err := pool.Query(ctx, `select s.id::text, coalesce(s.name, s.identifier, ''), p.score_total::float8 from subjects s
		join lateral (select score_total from reports where subject_id = s.id order by created_at desc limit 1) p on true
		where s.status = 'researched' and p.score_total is not null and p.score_total < $1`, floor)
	if err != nil {
		return 0, err
	}
	type sub struct {
		id, name string
		score    float64
	}
	var subs []sub
	for rows.Next() {
		var x sub
		if rows.Scan(&x.id, &x.name, &x.score) == nil {
			subs = append(subs, x)
		}
	}
	rows.Close()
	for _, x := range subs {
		reason := fmt.Sprintf("scored %.0f, under the drop floor of %d set in Settings", x.score, floor)
		if err := dropSubject(ctx, pool, x.id, x.name, "researched", reason); err != nil {
			return 0, err
		}
	}
	return len(subs), nil
}

func dropSubject(ctx context.Context, pool *pgxpool.Pool, id, name, from, reason string) error {
	if _, err := pool.Exec(ctx, `update subjects set status = 'dropped', updated_at = now() where id = $1`, id); err != nil {
		return err
	}
	_, _ = pool.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor) values ($1, $2, 'dropped', $3, 'settings')`, id, from, reason)
	payload := map[string]any{"from": from, "to": "dropped", "reason": reason, "actor": "mandate", "subject": name, "stage": "dropped", "note": reason}
	events.EmitAs(ctx, pool, "Scheduler", events.VerbFor("subject.status", payload), "subject.status", "subject", id, payload)
	return nil
}

// Retention removes what the keep_* settings allow (0 keeps forever):
// AI session step logs, page copies no evidence cites, evidence no report
// or attack cites, and old in-app notifications. It returns the rows removed.
func Retention(ctx context.Context, pool *pgxpool.Pool, workspace string) (int64, error) {
	var total int64
	if d := knobs.Int(ctx, pool, "keep_session_logs_days"); d > 0 {
		tag, err := pool.Exec(ctx, `delete from tool_calls where ts < now() - make_interval(days => $1)`, d)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
	}
	if d := knobs.Int(ctx, pool, "keep_evidence_days"); d > 0 {
		tag, err := pool.Exec(ctx, `delete from evidence e where e.created_at < now() - make_interval(days => $1)
			and e.claim_id is not null
			and not exists (select 1 from reports r where e.claim_id = any(r.claim_ids))
			and not exists (select 1 from contrarian_attacks a where a.target_claim_id = e.claim_id or a.evidence_claim_id = e.claim_id)`, d)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
	}
	// in-app notifications (migration 0042): read FYI after 30 days, the
	// rest after keep_notifications_days, never an unread one that needs you
	if d := knobs.Int(ctx, pool, "keep_notifications_days"); d > 0 {
		n, err := notify.Prune(ctx, pool, d)
		if err != nil {
			return total, err
		}
		total += n
	}
	if d := knobs.Int(ctx, pool, "keep_snapshots_days"); d > 0 {
		rows, err := pool.Query(ctx, `delete from snapshots s where s.fetched_at < now() - make_interval(days => $1)
			and not exists (select 1 from evidence e where e.snapshot_hash = s.hash) returning coalesce(path, '')`, d)
		if err != nil {
			return total, err
		}
		root := filepath.Clean(workspace)
		for rows.Next() {
			var p string
			if rows.Scan(&p) != nil {
				continue
			}
			total++
			// only a file inside the workspace is ever removed
			if p != "" && workspace != "" && strings.HasPrefix(filepath.Clean(p), root+string(os.PathSeparator)) {
				_ = os.Remove(p)
			}
		}
		rows.Close()
	}
	return total, nil
}
