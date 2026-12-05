package alerts

import (
	"context"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
)

const alertKey = "ALERTKEY0placeholder"

type captureSender struct{ sent []string }

func (c *captureSender) Send(_ context.Context, text string) Delivery {
	c.sent = append(c.sent, text)
	return Delivery{Channel: "test", OK: true}
}

func contradiction() Observation {
	src := "https://mainnet.helius-rpc.com/?api-key=" + alertKey
	return Observation{SubjectID: "", Label: "TST", Event: true, EventKey: "evidence:1", Severity: "structural",
		Title: "TST: new contradicting evidence", Body: "mint authority is still set " + src,
		Payload: map[string]any{"evidence_id": 1, "url": src, "nested": []any{map[string]any{"u": src}}}}
}

func TestRedactObs(t *testing.T) {
	o := redactObs(contradiction())
	if strings.Contains(o.Body, alertKey) || strings.Contains(Message(o), alertKey) {
		t.Fatalf("body keeps the key: %s", o.Body)
	}
	if strings.Contains(o.Payload["url"].(string), alertKey) {
		t.Fatalf("payload keeps the key: %v", o.Payload)
	}
	n := o.Payload["nested"].([]any)[0].(map[string]any)["u"].(string)
	if strings.Contains(n, alertKey) {
		t.Fatalf("nested payload keeps the key: %s", n)
	}
}

// TestWriteRedactsBeforeStoreAndSend drives the engine's write (the
// new_contradiction path's sink) against a throwaway database.
func TestWriteRedactsBeforeStoreAndSend(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if pool.Config().ConnConfig.Database == "research" {
		t.Fatal("refusing to run against the live research database")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var ruleID string
	if err := pool.QueryRow(ctx, `insert into alert_rules (scope, type, channel, enabled) values ('global', 'new_contradiction', 'notify', false) returning id::text`).Scan(&ruleID); err != nil {
		t.Fatal(err)
	}
	// alerts go to the console only by default (0042); this test sends
	if _, err := pool.Exec(ctx, `insert into settings (key, value) values ('alerts_channel', '"telegram"')
		on conflict (key) do update set value = excluded.value`); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `delete from settings where key = 'alerts_channel'`) //nolint:errcheck
	snd := &captureSender{}
	e := &Engine{Pool: pool, Sender: snd}
	f := Fire{Rule: Rule{ID: ruleID, Type: "new_contradiction", Channel: "notify"}, Obs: contradiction(), DedupeKey: "keyfree-" + ruleID, ShouldFire: true}
	if err := e.write(ctx, f, t0); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from alerts a where a.rule_id = $1 and a::text like '%' || $2 || '%'`, ruleID, alertKey).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d alert rows carry the key", n)
	}
	// the in-app copy is redacted too
	if err := pool.QueryRow(ctx, `select count(*) from notifications n where n.dedupe_key = 'alert:' || $1 and n::text like '%' || $2 || '%'`, f.DedupeKey, alertKey).Scan(&n); err != nil {
		t.Fatal(err)
	}
	var copied int
	_ = pool.QueryRow(ctx, `select count(*) from notifications where dedupe_key = 'alert:' || $1`, f.DedupeKey).Scan(&copied)
	if n != 0 || copied != 1 {
		t.Fatalf("notification rows: %d copied, %d carry the key", copied, n)
	}
	if len(snd.sent) != 1 || strings.Contains(snd.sent[0], alertKey) {
		t.Fatalf("sent: %q", snd.sent)
	}
}
