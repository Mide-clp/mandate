package settings

import (
	"context"
	"testing"
)

// The deep dive quote answers on a migrated database whatever the services'
// state: a cap from the budgets row, and Waiting with the no AI sentence
// whenever every service is off.
func TestDeepDiveCost(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	q, err := DeepDiveCost(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if q.CapUSD == nil || !q.CapUSD.IsPositive() {
		t.Fatalf("cap = %v", q.CapUSD)
	}
	if q.AllOff != AllOff(ctx, pool) {
		t.Fatal("all_off disagrees with AllOff")
	}
	if q.AllOff && (!q.Waiting || q.Sentence != NoAI) {
		t.Fatalf("all off but %+v", q)
	}
	if q.Model == "" {
		t.Fatalf("no research model named: %+v", q)
	}
}
