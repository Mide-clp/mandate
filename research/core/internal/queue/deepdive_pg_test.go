package queue

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// The running deep dive's step track (Activity, the stage pages) against a
// throwaway Postgres (MANDATE_RESEARCH_TEST_DSN, never Mandate database): a
// stock's lists its own roles with the equity devil's advocate done, a
// coin's keeps the operator's researchers. Fictional subjects only.
func TestDeepDiveStepsFollowTheBundlesMarket(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if pool.Config().ConnConfig.Database == "research" {
		t.Fatal("refusing to run against the live research database")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	seed := func(kind string, done ...string) Job {
		tag := fmt.Sprintf("steps-%d", time.Now().UnixNano())
		var subject, job, bundle string
		if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ($1, '', $2, 'Harbor Lantern Systems', 'scouted') returning id::text`, kind, tag).Scan(&subject); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, status, started_at) values ('research', '{}'::jsonb, 2, $1, 'running', now()) returning id::text`, subject).Scan(&job); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `insert into run_bundles (subject_id, job_id, status, budget_usd) values ($1, $2, 'running', 0.4) returning id::text`, subject, job).Scan(&bundle); err != nil {
			t.Fatal(err)
		}
		for _, role := range done {
			if _, err := pool.Exec(ctx, `insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role) values (gen_random_uuid(), $1, 'done', 'm', $3, $2, $4, $3)`,
				job, subject, role, bundle); err != nil {
				t.Fatal(err)
			}
		}
		return Job{Kind: "research", BundleID: bundle}
	}
	line := func(steps []Step) string {
		var out []string
		for _, s := range steps {
			out = append(out, s.Key+"="+s.State)
		}
		return strings.Join(out, ",")
	}
	stock := deepDiveSteps(ctx, pool, seed("stock", "business", "fundamentals", "ownership", "news", "technicals", "contrarian_equity"), Researchers)
	if got := line(stock); got != "business=done,fundamentals=done,ownership=done,news=done,technicals=done,contrarian_equity=done,synthesis=waiting" {
		t.Fatalf("stock steps = %s", got)
	}
	if stock[5].Label != "Devil's advocate" || stock[4].Label != "Technicals" {
		t.Fatalf("stock labels = %+v", stock)
	}
	coin := deepDiveSteps(ctx, pool, seed("token", "project", "contrarian"), []string{"project", "social"})
	if got := line(coin); got != "project=done,social=waiting,contrarian=done,synthesis=waiting" {
		t.Fatalf("coin steps = %s", got)
	}
}
