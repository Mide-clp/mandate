package alerts

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// Settings that shape delivery, read at the moment an alert is sent:
// alerts_channel (console, telegram, pushover, telegram_then_pushover),
// alert_events (which kinds may leave the console), quiet_hours_start and
// quiet_hours_end in the operator's time zone (alerts in quiet hours wait
// for the daily summary at digest_time).

// EventOf maps a rule type to the alert_events setting that governs it; ""
// is a kind the setting does not cover (always allowed).
func EventOf(ruleType string) string {
	switch ruleType {
	case "price_vs_entry", "liquidity_change":
		return "price_move"
	case "predicate_breach":
		return "thesis_broken"
	case "budget_threshold", "provider_paused", "theme_status", "theme_new":
		return ruleType
	}
	return ""
}

// Hold is why an alert must not be sent now: "off" (its kind is switched
// off or the channel is the console only) or "quiet"; "" sends it.
func Hold(ctx context.Context, q knobs.Querier, event string, now time.Time) string {
	if knobs.String(ctx, q, "alerts_channel") == "console" {
		return "console"
	}
	if event != "" {
		on := false
		for _, e := range knobs.Strings(ctx, q, "alert_events") {
			if e == event {
				on = true
			}
		}
		if !on {
			return "off"
		}
	}
	if InQuiet(ctx, q, now) {
		return "quiet"
	}
	return ""
}

// InQuiet reports whether now falls in the quiet hours (which may cross
// midnight). Both ends empty means no quiet hours.
func InQuiet(ctx context.Context, q knobs.Querier, now time.Time) bool {
	sh, sm, ok1 := knobs.ClockOf(ctx, q, "quiet_hours_start")
	eh, em, ok2 := knobs.ClockOf(ctx, q, "quiet_hours_end")
	if !ok1 || !ok2 {
		return false
	}
	t := now.In(knobs.Location(ctx, q))
	m, s, e := t.Hour()*60+t.Minute(), sh*60+sm, eh*60+em
	if s == e {
		return false
	}
	if s < e {
		return m >= s && m < e
	}
	return m >= s || m < e
}

// held records why an alert was not sent; a quiet one stays undelivered
// so the daily summary carries it.
func held(ctx context.Context, pool *pgxpool.Pool, id, why string) error {
	d := map[string]any{"channel": "none", "ok": why != "quiet", "held": why}
	switch why {
	case "console":
		d["note"] = "kept in the console (Settings: alerts go to the console only)"
	case "off":
		d["note"] = "kept in the console (Settings: this kind of alert is switched off)"
	case "quiet":
		d["note"] = "held for the daily summary (quiet hours)"
	}
	b, _ := json.Marshal(d)
	_, err := pool.Exec(ctx, `update alerts set delivery = $2 where id = $1`, id, b)
	return err
}

// ChannelSender sends through the channel the operator chose.
type ChannelSender struct {
	Pool *pgxpool.Pool
	N    *Notifier
}

// Send honours alerts_channel; the keys still come from secret files.
func (c *ChannelSender) Send(ctx context.Context, text string) Delivery {
	n := *c.N
	switch knobs.String(ctx, c.Pool, "alerts_channel") {
	case "console":
		return Delivery{Channel: "none", OK: false, Errors: []string{"alerts go to the console only"}}
	case "telegram":
		n.PushoverUser, n.PushoverToken = "", ""
	case "pushover":
		n.TelegramToken, n.TelegramChat = "", ""
	}
	return n.Send(ctx, text)
}

// Raise records a system alert (no rule) and sends it under the settings:
// budget warnings and paused AI services. dedupe stops a repeat.
func Raise(ctx context.Context, pool *pgxpool.Pool, s Sender, event, dedupe, severity, title, body string) error {
	var id string
	err := pool.QueryRow(ctx, `insert into alerts (dedupe_key, severity, title, body, payload)
		select $1, $2, $3, $4, jsonb_build_object('event', $5::text)
		where not exists (select 1 from alerts where dedupe_key = $1) returning id::text`, dedupe, severity, title, body, event).Scan(&id)
	if err != nil {
		return nil // already raised (no row), or nothing to do
	}
	inApp(ctx, pool, notify.N{Kind: notify.KindOfAlert("", event), Severity: notify.SeverityOfAlert(severity), Title: title, Body: body,
		Href: hrefOfEvent(event), DedupeKey: "alert:" + dedupe, SourceAlertID: id, Payload: map[string]any{"event": event, "alert_severity": severity}})
	if why := Hold(ctx, pool, event, time.Now()); why != "" {
		return held(ctx, pool, id, why)
	}
	if s == nil {
		return nil
	}
	d := s.Send(ctx, "["+severityTag(severity)+"] "+title+"\n"+body)
	b, _ := json.Marshal(d)
	_, err = pool.Exec(ctx, `update alerts set delivery = $2, delivered_at = case when $3 then now() else null end where id = $1`, id, b, d.OK)
	return err
}

// inApp copies an alert to the in-app notifications. A failure is logged,
// never fatal: the alert row is written either way.
func inApp(ctx context.Context, pool *pgxpool.Pool, n notify.N) {
	if _, err := notify.Notify(ctx, pool, n); err != nil {
		log.Printf("alerts: notification: %v", err)
	}
}

// hrefOfEvent is where a system alert's notification opens.
func hrefOfEvent(event string) string {
	switch event {
	case "budget_threshold":
		return "/money"
	case "provider_paused":
		return "/live"
	case "portfolio_review":
		return "/portfolio/review"
	}
	return "/notifications"
}

func severityTag(s string) string {
	if s == "" {
		return "WATCH"
	}
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 32
		}
	}
	return string(b)
}
