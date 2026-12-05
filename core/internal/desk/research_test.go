package desk

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/research"
)

// fakeResearch records what the page sent and answers a fixed report.
type fakeResearch struct {
	brought []string
	rep     research.Report
	ok      bool
}

func (f *fakeResearch) Bring(ctx context.Context, mint, symbol, via string) {
	f.brought = append(f.brought, mint+" "+via)
}
func (f *fakeResearch) Report(ctx context.Context, mint, sym string) (research.Report, bool) {
	return f.rep, f.ok
}

// A looked-up coin is sent for research only when it passes the market and
// listing rules; a dead coin, or one whose market could not be read, never is.
// The report's parts show only when the engine has them.
func TestCoinResearch(t *testing.T) {
	pool := testPool(t)
	s := service(pool, time.Now())
	f := &fakeResearch{}
	s.Research = f
	trades, money := 3, 2100.0
	read := true
	s.Market = func(ctx context.Context, mint string) (holdingrules.Coin, bool) {
		return holdingrules.Coin{Mint: mint, Listed: true, Trades24h: &trades, PoolUSD: &money}, read
	}
	ctx := context.Background()

	c, err := s.Coin(ctx, mintA)
	if err != nil || c.State != StateDead || len(f.brought) != 0 {
		t.Fatalf("dead coin sent: %v %+v %v", c.State, f.brought, err)
	}
	read = false
	if c, _ = s.Coin(ctx, mintA); c.State == StateDead || len(f.brought) != 0 {
		t.Fatalf("unread market sent: %v %+v", c.State, f.brought)
	}
	// no research yet: no part of it on the page
	b, _ := json.Marshal(c)
	for _, k := range []string{`"ways"`, `"risks"`, `"open_questions"`, `"sure_parts"`, `"dive"`, `"asks"`, `"researching"`} {
		if strings.Contains(string(b), k) {
			t.Fatalf("%s present with no research: %s", k, b)
		}
	}

	read, trades, money = true, 400, 5e5
	kept := 3
	f.ok = true
	f.rep = research.Report{Researching: true,
		Ways:          []research.Way{{Text: "a", Chance: 50, Why: "x"}, {Text: "b", Chance: 30}, {Text: "c", Chance: 20}},
		Risks:         []research.Risk{{Text: "r", Facts: []int{}}},
		OpenQuestions: []string{"q"},
		Dive:          &research.Dive{ID: "d", Sources: 2, Claims: 4, Kept: &kept}}
	c, err = s.Coin(ctx, mintA)
	if err != nil || len(f.brought) != 1 || f.brought[0] != mintA+" coin" {
		t.Fatalf("live coin: %+v %v", f.brought, err)
	}
	if !c.Researching || len(c.Ways) != 3 || len(c.Risks) != 1 || len(c.OpenQuestions) != 1 || c.Dive == nil || c.Asks != nil {
		t.Fatalf("parts %+v", c)
	}
	b, _ = json.Marshal(c)
	for _, k := range []string{`"ways":[`, `"risks":[{"text":"r","facts":[]}]`, `"open_questions":["q"]`, `"dive":{`, `"researching":true`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("%s missing: %s", k, b)
		}
	}
	if strings.Contains(string(b), `"asks"`) || strings.Contains(string(b), `"sure_parts"`) {
		t.Fatalf("absent parts sent: %s", b)
	}
}
