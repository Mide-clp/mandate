package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// seedReport writes a subject, a job, a run whose report JSON is runReport,
// and a report row; extra is a set clause for the report ("" for none).
// Returns the subject and report ids; everything is removed at cleanup.
func seedReport(t *testing.T, pool *pgxpool.Pool, name string, runReport map[string]any, extra string) (string, string) {
	t.Helper()
	ctx := context.Background()
	var subjectID, jobID, runID, reportID string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', $1, $1, 'researched') returning id::text`,
		name).Scan(&subjectID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, status, subject_id) values ('research', '{}', 'done', $1) returning id::text`, subjectID).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	rep, _ := json.Marshal(runReport)
	if err := pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, report, subject_id) values (gen_random_uuid(), $1, 'done', 'recorded', 'test', $2, $3) returning id::text`,
		jobID, rep, subjectID).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	dir, _ := runReport["direction"].(string)
	conf, _ := runReport["confidence"].(float64)
	if err := pool.QueryRow(ctx, `insert into reports (subject_id, run_id, summary, confidence, direction, valuation) values ($1, $2, 'seeded', $3, nullif($4, ''), $5) returning id::text`,
		subjectID, runID, conf, dir, mustJSON(runReport["valuation"])).Scan(&reportID); err != nil {
		t.Fatal(err)
	}
	if extra != "" {
		if _, err := pool.Exec(ctx, `update reports set `+extra+` where id = $1`, reportID); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from events where entity_id = $1`, reportID)
		_, _ = pool.Exec(ctx, `delete from reports where id = $1`, reportID)
		_, _ = pool.Exec(ctx, `delete from evidence where run_id = $1`, runID)
		_, _ = pool.Exec(ctx, `delete from price_history where subject_id = $1`, subjectID)
		_, _ = pool.Exec(ctx, `delete from runs where id = $1`, runID)
		_, _ = pool.Exec(ctx, `delete from jobs where id = $1`, jobID)
		_, _ = pool.Exec(ctx, `delete from subject_events where subject_id = $1`, subjectID)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, subjectID)
	})
	return subjectID, reportID
}

func mustJSON(v any) []byte {
	if v == nil {
		return []byte("{}")
	}
	b, _ := json.Marshal(v)
	return b
}

func TestScorerWritesBothAxes(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	subjectID, reportID := seedReport(t, pool, "axes-"+t.Name(), map[string]any{
		"direction": "undervalued", "confidence": 0.7, "outperformance_band_pct": 15,
		"valuation": map[string]any{"gap": "undervalued by about 60%"},
		"scenarios": []map[string]any{
			{"name": "bear", "probability": 0.2, "price_target_usd": 2.0, "target_basis": "volume: 8x a day of trading"},
			{"name": "base", "probability": 0.5, "price_target_usd": 4.0, "target_basis": "fees: the peers' median"},
			{"name": "bull", "probability": 0.3, "price_target_usd": 6.0, "target_basis": "fees: the peers' upper quartile"}},
		"value_bases": map[string]any{"price_usd": 2.5, "bases": []map[string]any{
			{"key": "fees", "implied_price_usd": 4.0}, {"key": "volume", "implied_price_usd": 3.0}}},
	}, "")
	var runID string
	_ = pool.QueryRow(ctx, `select run_id::text from reports where id = $1`, reportID).Scan(&runID)
	for _, c := range []string{"mispricing", "mispricing", "mispricing", "traction"} {
		if _, err := pool.Exec(ctx, `insert into evidence (run_id, subject, subject_id, component, source_type, claim, supports, reliability)
			values ($1, '{}', $2, $3, 'web', 'seeded', true, 'primary')`, runID, subjectID, c); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `insert into price_history (subject_id, price_usd, source, ts) values ($1, 2.5, 'dexscreener', now())`, subjectID); err != nil {
		t.Fatal(err)
	}
	if _, err := ScoreOnce(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var version, word, band string
	var evidence, value, gap, anchor float64
	if err := pool.QueryRow(ctx, `select score_version, score_total::float8, value_score::float8, value_word, value_band, value_gap_pct, value_anchor_usd
		from reports where id = $1`, reportID).Scan(&version, &evidence, &value, &word, &band, &gap, &anchor); err != nil {
		t.Fatal(err)
	}
	if version != "evidence-v1" || evidence <= 0 {
		t.Fatalf("evidence axis %s %.1f", version, evidence)
	}
	// fair value 0.2 x 2 + 0.5 x 4 + 0.3 x 6 = 4.2 against 2.5 when the bases were read
	if gap != 68 || word != "strongly undervalued" && word != "undervalued" || value <= 50 || anchor != 2.5 {
		t.Fatalf("value axis gap %.1f word %q value %.1f anchor %.2f band %s", gap, word, value, anchor, band)
	}
	var payload []byte
	if err := pool.QueryRow(ctx, `select payload from events where topic = 'report.scored' and entity_id = $1`, reportID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"value_word"`) {
		t.Fatalf("scored event lacks the value axis: %s", payload)
	}
}

func TestAGapSentenceIsNoFairValue(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	_, reportID := seedReport(t, pool, "echo-"+t.Name(), map[string]any{
		"direction": "neutral", "confidence": 0.5,
		"scenarios": []map[string]any{{"name": "bear", "probability": 0.33, "implied_change_pct": 0},
			{"name": "base", "probability": 0.33, "implied_change_pct": 0}, {"name": "bull", "probability": 0.34, "implied_change_pct": 0}},
	}, "")
	if _, err := ScoreOnce(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var word string
	var anchor *float64
	var why string
	if err := pool.QueryRow(ctx, `select value_word, value_anchor_usd, value_components->>'not_valued_why' from reports where id = $1`, reportID).
		Scan(&word, &anchor, &why); err != nil {
		t.Fatal(err)
	}
	if word != "not valued" || anchor != nil || why == "" {
		t.Fatalf("an echo of the price was stored: %q %v %q", word, anchor, why)
	}
}

func TestBackfillKeepsTheOldScore(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	_, reportID := seedReport(t, pool, "backfill-"+t.Name(), map[string]any{
		"direction": "overvalued", "confidence": 0.6,
		"valuation": map[string]any{"gap": "price is twice the fair value"},
	}, `score_total = 12.5, score_version = 'score-v2', scored_at = now(),
		score_components = '{"version":"score-v2","total":12.5,"penalty":5,"components":{"mispricing":{"points":3,"max":6}}}'`)
	exec := func(ctx context.Context, sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	rs, err := BackfillValues(ctx, pool, exec, false)
	if err != nil {
		t.Fatal(err)
	}
	var mine *BackfillReport
	for i := range rs {
		if rs[i].ID == reportID {
			mine = &rs[i]
		}
	}
	if mine == nil || mine.Value.Word == "" {
		t.Fatalf("the dry run did not list the report: %+v", rs)
	}
	var written *string
	_ = pool.QueryRow(ctx, `select value_version from reports where id = $1`, reportID).Scan(&written)
	if written != nil {
		t.Fatal("the dry run wrote")
	}
	var buf bytes.Buffer
	PrintBackfill(&buf, rs, false)
	if !strings.Contains(buf.String(), "dry run") || !strings.Contains(buf.String(), reportID) {
		t.Fatalf("report:\n%s", buf.String())
	}
	if _, err := BackfillValues(ctx, pool, exec, true); err != nil {
		t.Fatal(err)
	}
	var version, word string
	var total float64
	if err := pool.QueryRow(ctx, `select score_version, score_total::float8, value_word from reports where id = $1`, reportID).Scan(&version, &total, &word); err != nil {
		t.Fatal(err)
	}
	if version != "score-v2" || total != 12.5 {
		t.Fatalf("the old evidence score changed: %s %.1f", version, total)
	}
	if word != "not valued" { // a gap sentence alone is no fair value (value-v2)
		t.Fatalf("word %q", word)
	}
}
