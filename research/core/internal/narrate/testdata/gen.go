//go:build ignore

// gen writes the narration acceptance fixture, acceptance.json, from the
// worked example in the console-narration-summaries skill. The hand rows
// are literals here; the bulk rows (sightings, gate decisions) are
// generated from -seed with the counts, feeds, reasons and time ranges the
// skill's fixture plan states, so the same seed always writes the same
// bytes:
//
//	go run ./internal/narrate/testdata/gen.go -seed 20261009 -out /tmp/acceptance.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"sort"
	"time"
)

type event struct {
	TS       time.Time      `json:"ts"`
	Actor    string         `json:"actor"`
	Verb     string         `json:"verb"`
	Entity   string         `json:"entity"`
	EntityID string         `json:"entity_id"`
	Payload  map[string]any `json:"payload"`
	CostUSD  string         `json:"cost_usd,omitempty"`
}

type counts struct {
	Candidates int     `json:"candidates"`
	Scouted    int     `json:"scouted"`
	Researched int     `json:"researched"`
	SpentUSD   float64 `json:"spent_usd"`
	NeedsYou   int     `json:"needs_you"`
}

type fixture struct {
	Marker   time.Time `json:"marker"`
	NextFeed time.Time `json:"next_feed"`
	Counts   counts    `json:"counts"`
	Events   []event   `json:"events"`
	RunError event     `json:"run_error"`
}

func at(hms string) time.Time {
	t, err := time.Parse(time.RFC3339, "2026-10-09T"+hms+"Z")
	if err != nil {
		log.Fatal(err)
	}
	return t
}

// spread returns n times from first to last inclusive, the inner ones drawn
// at random and sorted, to the second.
func spread(rng *rand.Rand, n int, first, last string) []time.Time {
	a, b := at(first), at(last)
	out := []time.Time{a}
	span := int(b.Sub(a) / time.Second)
	var inner []int
	for i := 0; i < n-2; i++ {
		inner = append(inner, 1+rng.Intn(span-1))
	}
	sort.Ints(inner)
	for _, s := range inner {
		out = append(out, a.Add(time.Duration(s)*time.Second))
	}
	return append(out, b)
}

const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func ticker(rng *rand.Rand) string {
	n := 3 + rng.Intn(3)
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[rng.Intn(len(letters))]
	}
	return "$" + string(b)
}

func main() {
	seed := flag.Int64("seed", 20261009, "random seed for the bulk rows")
	out := flag.String("out", "acceptance.json", "where to write the fixture")
	flag.Parse()
	rng := rand.New(rand.NewSource(*seed))

	var evs []event
	cand := 0
	nextCandidate := func() string {
		cand++
		return fmt.Sprintf("c%03d", cand)
	}

	sightings := func(feed string, n int, first, last string) {
		for _, ts := range spread(rng, n, first, last) {
			evs = append(evs, event{TS: ts, Actor: feed, Verb: "sighted", Entity: "candidate", EntityID: nextCandidate(),
				Payload: map[string]any{"subject": ticker(rng), "liquidity_usd": float64(1000 * (5 + rng.Intn(400))), "age_days": float64(rng.Intn(30))}})
		}
	}
	rejections := func(feed string, first, last string, reasons map[string]int) {
		var bag []string
		for _, r := range []string{"liquidity", "age", "holders"} {
			for i := 0; i < reasons[r]; i++ {
				bag = append(bag, r)
			}
		}
		// the most frequent reason opens the burst, the rest in random order
		head, rest := bag[0], bag[1:]
		rng.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
		bag = append([]string{head}, rest...)
		mins := map[string]float64{"liquidity": 100000, "age": 2, "holders": 200}
		units := map[string]string{"liquidity": "usd", "age": "days", "holders": ""}
		for i, ts := range spread(rng, len(bag), first, last) {
			r := bag[i]
			value := mins[r] * float64(rng.Intn(90)) / 100
			evs = append(evs, event{TS: ts, Actor: "Gate", Verb: "failed_gate", Entity: "candidate", EntityID: nextCandidate(),
				Payload: map[string]any{"source": feed, "subject": ticker(rng), "check": r, "value": value, "min": mins[r], "unit": units[r]}})
		}
	}

	// 08:58 to 09:05: 14 DexScreener sightings, all rejected (Copy row 2)
	sightings("DexScreener", 14, "08:58:00", "09:02:30")
	rejections("DexScreener", "09:00:04", "09:05:00", map[string]int{"liquidity": 12, "age": 2})
	// 10:55 to 11:04: 33 and 14 sightings, 30 and 11 rejections (lines 20 to 22)
	sightings("DexScreener", 33, "10:55:00", "10:59:40")
	sightings("CoinGecko", 14, "10:55:00", "10:59:40")
	rejections("DexScreener", "11:00:00", "11:04:10", map[string]int{"liquidity": 24, "age": 4, "holders": 2})
	rejections("CoinGecko", "11:00:00", "11:04:10", map[string]int{"liquidity": 5, "age": 3, "holders": 3})

	// six passed, never a burst (lines 23 and 24)
	passed := []struct {
		ts, id, subject  string
		passed, warnings float64
	}{
		{"11:00:20", "wif", "$WIF", 16, 0}, {"11:01:10", "bonk", "$BONK", 16, 0}, {"11:02:05", nextCandidate(), ticker(rng), 16, 0},
		{"11:02:50", nextCandidate(), ticker(rng), 15, 1}, {"11:03:40", nextCandidate(), ticker(rng), 16, 0}, {"11:04:20", "pepe", "$PEPE", 15, 1},
	}
	for _, p := range passed {
		evs = append(evs, event{TS: at(p.ts), Actor: "Gate", Verb: "passed_gate", Entity: "candidate", EntityID: p.id,
			Payload: map[string]any{"subject": p.subject, "passed": p.passed, "total": 16.0, "warnings": p.warnings}})
	}

	// six scout verdicts, eight minutes apart, so no burst (row 1 is the last)
	scouts := []struct {
		ts, id, subject string
		score           float64
		cost            string
	}{
		{"11:06:00", "wif", "$WIF", 74, "0.012"}, {"11:14:00", "c900", "$MOG", 52, "0.011"}, {"11:22:00", "bonk", "$BONK", 44, "0.012"},
		{"11:30:00", "c901", "$TURBO", 22, "0.012"}, {"11:38:00", "c902", "$NEIRO", 18, "0.011"}, {"14:02:11", "pepe", "$PEPE", 31, "0.012"},
	}
	for _, s := range scouts {
		evs = append(evs, event{TS: at(s.ts), Actor: "Scout", Verb: "scouted", Entity: "subject", EntityID: s.id,
			Payload: map[string]any{"subject": s.subject, "subject_id": s.id, "score": s.score}, CostUSD: s.cost})
	}

	// #b143 on $BONK: started, failed at synthesis (row 4 and its disclosure)
	evs = append(evs,
		event{TS: at("11:40:00"), Actor: "Scheduler", Verb: "started", Entity: "bundle", EntityID: "b143",
			Payload: map[string]any{"subject": "$BONK", "subject_id": "bonk", "roles": 4.0, "budget_usd": 2.0}},
		event{TS: at("11:49:00"), Actor: "Bundle #b143 on $BONK", Verb: "errored", Entity: "bundle", EntityID: "b143",
			Payload: map[string]any{"subject": "$BONK", "subject_id": "bonk", "failed_at": "synthesis", "cause": "DeepSeek timed out twice",
				"duration_s": 540.0, "roles_cost_usd": 0.61, "failed_cost_usd": 0.0}, CostUSD: "0.610"},
	)
	// Anthropic cools down with nothing parked on it (row 5; no Needs you row)
	evs = append(evs, event{TS: at("14:02:50"), Actor: "anthropic", Verb: "cooled_down", Entity: "provider", EntityID: "anthropic",
		Payload: map[string]any{"provider": "anthropic", "minutes": 60.0, "count": 3.0, "code": 529.0, "held": 0.0}})
	// #b144 on $WIF: started, four roles retried on DeepSeek, finished
	evs = append(evs, event{TS: at("14:03:00"), Actor: "Scheduler", Verb: "started", Entity: "bundle", EntityID: "b144",
		Payload: map[string]any{"subject": "$WIF", "subject_id": "wif", "roles": 4.0, "budget_usd": 2.0}})
	retries := []struct{ ts, role, cost string }{
		{"14:05:00", "project_researcher", "0.040"}, {"14:06:10", "social_researcher", "0.050"},
		{"14:07:40", "narrative_researcher", "0.040"}, {"14:09:00", "onchain_researcher", "0.050"},
	}
	for i, r := range retries {
		evs = append(evs, event{TS: at(r.ts), Actor: map[string]string{"project_researcher": "Project researcher", "social_researcher": "Social researcher",
			"narrative_researcher": "Narrative researcher", "onchain_researcher": "Onchain researcher"}[r.role], Verb: "retried",
			Entity: "run", EntityID: fmt.Sprintf("r144%d", i+1),
			Payload: map[string]any{"role": r.role, "subject": "$WIF", "bundle": "b144", "provider": "deepseek", "failed_provider": "anthropic",
				"code": 529.0, "result": "succeeded"}, CostUSD: r.cost})
	}
	// #b142 on $PEPE: started, finished (row 3), promoted (row 6)
	evs = append(evs,
		event{TS: at("14:08:40"), Actor: "Scheduler", Verb: "started", Entity: "bundle", EntityID: "b142",
			Payload: map[string]any{"subject": "$PEPE", "subject_id": "pepe", "roles": 4.0, "budget_usd": 2.0}},
		event{TS: at("14:19:40"), Actor: "Bundle #b142 on $PEPE", Verb: "finished", Entity: "bundle", EntityID: "b142",
			Payload: map[string]any{"subject": "$PEPE", "subject_id": "pepe", "roles": 4.0, "upheld": 1.0, "score": 72.0,
				"direction": "undervalued", "duration_s": 660.0}, CostUSD: "1.84"},
		event{TS: at("14:20:30"), Actor: "You", Verb: "promoted", Entity: "subject", EntityID: "pepe",
			Payload: map[string]any{"subject": "$PEPE", "subject_id": "pepe", "stage": "watchlist"}},
		event{TS: at("14:26:00"), Actor: "Bundle #b144 on $WIF", Verb: "finished", Entity: "bundle", EntityID: "b144",
			Payload: map[string]any{"subject": "$WIF", "subject_id": "wif", "roles": 4.0, "upheld": 0.0, "score": 48.0,
				"direction": "neutral", "duration_s": 1380.0}, CostUSD: "2.40"},
	)
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].TS.Before(evs[j].TS) })

	fx := fixture{
		Marker:   at("08:10:00"),
		NextFeed: at("14:45:00"),
		Counts:   counts{Candidates: 61, Scouted: 6, Researched: 2, SpentUSD: 4.92, NeedsYou: 1},
		Events:   evs,
		RunError: event{TS: at("14:05:00"), Actor: "Project researcher", Verb: "errored", Entity: "run", EntityID: "r1441",
			Payload: map[string]any{"role": "project_researcher", "subject": "$WIF", "bundle": "b144", "turns": 3.0, "provider": "anthropic",
				"code": 529.0, "provider_message": "Overloaded",
				"retry": map[string]any{"provider": "deepseek", "count": 1.0, "result": "succeeded", "cost_usd": 0.04}}},
	}
	b, err := json.MarshalIndent(fx, "", " ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
}
