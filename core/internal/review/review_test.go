package review

import (
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/budgetsteps"
)

const (
	mintA = "AAAA1111PlaceholderMint11111111111111111111"
	mintB = "BBBB2222PlaceholderMint22222222222222222222"
)

func f(v float64) *float64 { return &v }
func s(v string) *string   { return &v }

var at = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

func fact(id int64, v float64, unit, display string) *Fact {
	return &Fact{ID: id, Name: "x", Label: "x", Subject: "vault", Value: f(v), Unit: unit, Display: display, AsOf: at}
}

func inputs(step budgetsteps.Step) Inputs {
	return Inputs{
		At:         at,
		VaultTotal: fact(1, 148900, "usd", "$148,900"),
		Step:       step,
		Holdings: []Holding{
			{Mint: mintB, Symbol: "USDX", Stable: true, Amount: *fact(5, 71000, "tokens", "71,000"), Value: fact(6, 71000, "usd", "$71,000"), Share: fact(7, 0.477, "share", "47.7%"), Flag: "ok"},
			{Mint: mintA, Symbol: "ORBT", Amount: *fact(2, 162000, "tokens", "162,000"), PriceA: fact(3, 0.4803, "usd", "$0.4803"), Share: fact(4, 0.523, "share", "52.3%"), Change7d: fact(8, -0.12, "share", "-12%"), Flag: "ok"},
		},
		Lines: []Line{{Number: 1, Sentence: "The largest position stays at or below 40% of the vault.", State: "tripping", Reading: fact(9, 0.523, "share", "52.3%"), TripCount: 2, Threshold: 0.4, Unit: "share"}},
	}
}

func TestDigestHashIsStable(t *testing.T) {
	a := BuildDigest(inputs(budgetsteps.Normal))
	in := inputs(budgetsteps.Normal)
	in.Holdings[0], in.Holdings[1] = in.Holdings[1], in.Holdings[0] // order must not matter
	in.At = at.In(time.FixedZone("NZDT", 13*3600))                  // zone must not matter
	b := BuildDigest(in)
	if a.Hash == "" || a.Hash != b.Hash || len(a.Hash) != 64 {
		t.Fatalf("hash %q vs %q", a.Hash, b.Hash)
	}
	if a.Holdings[0].Mint != mintA {
		t.Fatal("holdings not in mint order")
	}
	if Hash(a) != a.Hash {
		t.Fatal("Hash does not reproduce the digest's hash")
	}
	in.Holdings[0].Share = fact(4, 0.53, "share", "53%")
	if BuildDigest(in).Hash == a.Hash {
		t.Fatal("a changed fact must change the hash")
	}
}

func TestAllowedFor(t *testing.T) {
	cases := map[budgetsteps.Step]int{budgetsteps.Normal: 5, budgetsteps.Slow: 4, budgetsteps.WakeOnly: 4, budgetsteps.Off: 0}
	for st, n := range cases {
		got := AllowedFor(st)
		if len(got) != n {
			t.Errorf("%s: %v", st, got)
		}
		if st != budgetsteps.Normal {
			for _, i := range got {
				if i == LookCloser {
					t.Errorf("%s allows look_closer", st)
				}
			}
		}
	}
}

func TestValidate(t *testing.T) {
	d := BuildDigest(inputs(budgetsteps.Normal))
	slow := BuildDigest(inputs(budgetsteps.Slow))
	good := []Item{
		{Mint: mintA, Instruction: LookCloser, Note: "ORBT is {fact:4} of the vault, over the 40% ceiling.", FactIDs: []int64{4}},
		{Mint: mintB, Instruction: Nothing, Note: "The stablecoin holds its value."},
	}
	cases := []struct {
		name    string
		d       Digest
		items   []Item
		status  string
		refused string
		summary string
	}{
		{"good reply is done", d, good, StatusDone, "", "Looked closer at 2 tokens: 1 to look closer, 1 nothing to do."},
		{"outside the set", d, []Item{{Mint: mintA, Instruction: "buy"}, good[1]}, StatusHeld, "is not one of nothing", "The closer look is held back: 1 suggestion was refused."},
		{"look closer at slow", slow, good, StatusHeld, "not allowed at the slow spending step", ""},
		{"mint not in vault", d, append(good, Item{Mint: "ZZZZ9999PlaceholderMint99999999999999999999", Instruction: Watch}), StatusHeld, "not a holding in the vault", ""},
		{"duplicate mint", d, append(good, Item{Mint: mintA, Instruction: Watch}), StatusHeld, "already has an instruction", ""},
		{"missing holding", d, good[:1], StatusHeld, "gave no instruction for USDX", ""},
		{"fact not in digest", d, []Item{{Mint: mintA, Instruction: Watch, FactIDs: []int64{99}}, good[1]}, StatusHeld, "fact 99", ""},
		{"unsourced number", d, []Item{{Mint: mintA, Instruction: Watch, Note: "ORBT fell 23% this week."}, good[1]}, StatusHeld, "", "The closer look is held back: 1 number has no source."},
		{"token not in digest", d, []Item{{Mint: mintA, Instruction: Watch, Note: "Read {fact:77}."}, good[1]}, StatusHeld, "", ""},
	}
	for _, c := range cases {
		r := Validate(Reply{Items: c.items}, c.d)
		if r.Status != c.status {
			t.Errorf("%s: status %s (%+v)", c.name, r.Status, r.Refused)
			continue
		}
		if c.refused != "" {
			found := false
			for _, x := range r.Refused {
				found = found || strings.Contains(x.Reason, c.refused)
			}
			if !found {
				t.Errorf("%s: refusals %+v", c.name, r.Refused)
			}
		}
		if c.summary != "" && r.Summary != c.summary {
			t.Errorf("%s: summary %q", c.name, r.Summary)
		}
	}
	r := Validate(Reply{Items: []Item{{Mint: mintA, Instruction: Watch, Note: "ORBT fell 23%."}, good[1]}}, d)
	if len(r.NumberCheck.Unsourced) != 1 || r.NumberCheck.Unsourced[0].Mint != mintA || r.NumberCheck.Unsourced[0].Text != "23%" {
		t.Errorf("unsourced %+v", r.NumberCheck.Unsourced)
	}
}

func TestWakes(t *testing.T) {
	last := Marks{
		Holdings: []HoldingMark{
			{Mint: mintA, Symbol: "ORBT", PriceUSD: f(0.50), PoolDepthUSD: f(120000), MintAuthority: s(""), FreezeAuthority: s("")},
			{Mint: mintB, Symbol: "USDX", PriceUSD: f(1.0), PoolDepthUSD: f(900000)},
		},
		Lines:    []LineMark{{Number: 1, State: "holding"}, {Number: 2, State: "tripping"}},
		Executed: []int64{11},
	}
	cases := []struct {
		name  string
		now   Marks
		move  float64
		kinds []WakeKind
		text  string
	}{
		{"nothing changed", last, 0, nil, ""},
		{"price up 9%", Marks{Holdings: []HoldingMark{{Mint: mintA, Symbol: "ORBT", PriceUSD: f(0.545)}}}, 0, []WakeKind{PriceMove}, "ORBT rose 9% since the last closer look, from $0.5 to $0.545, more than the 8% move that starts one."},
		{"price up 7% is quiet", Marks{Holdings: []HoldingMark{{Mint: mintA, PriceUSD: f(0.535)}}}, 0, nil, ""},
		{"setting of 5% wakes on 7%", Marks{Holdings: []HoldingMark{{Mint: mintA, PriceUSD: f(0.535)}}}, 5, []WakeKind{PriceMove}, ""},
		{"price down 10%", Marks{Holdings: []HoldingMark{{Mint: mintA, Symbol: "ORBT", PriceUSD: f(0.45)}}}, 0, []WakeKind{PriceMove}, "ORBT fell 10%"},
		{"missing price is quiet", Marks{Holdings: []HoldingMark{{Mint: mintA}}}, 0, nil, ""},
		{"pool fell by 40%", Marks{Holdings: []HoldingMark{{Mint: mintA, Symbol: "ORBT", PoolDepthUSD: f(72000)}}}, 0, []WakeKind{PoolThinned}, "fell from $120,000 to $72,000"},
		{"pool fell by 30% is quiet", Marks{Holdings: []HoldingMark{{Mint: mintA, PoolDepthUSD: f(84000)}}}, 0, nil, ""},
		{"mint authority appeared", Marks{Holdings: []HoldingMark{{Mint: mintA, Symbol: "ORBT", MintAuthority: s("Auth1111PlaceholderKey1111111111111111111"), FreezeAuthority: s("")}}}, 0, []WakeKind{AuthorityChanged}, "from nobody to someone"},
		{"authority not read is quiet", Marks{Holdings: []HoldingMark{{Mint: mintA}}}, 0, nil, ""},
		{"clause turned tripping", Marks{Lines: []LineMark{{Number: 1, State: "tripping", Sentence: "Read 52%."}, {Number: 2, State: "breached"}}}, 0, []WakeKind{ClauseTripping}, "A rule went outside its limit since the last closer look: Read 52%."},
		{"proposal executed", Marks{Executed: []int64{11, 12}}, 0, []WakeKind{ProposalExecuted}, "A change Mandate suggested was carried out since the last closer look."},
		{"order by kind", Marks{Holdings: []HoldingMark{{Mint: mintA, PriceUSD: f(0.6)}}, Executed: []int64{12}}, 0, []WakeKind{ProposalExecuted, PriceMove}, ""},
	}
	for _, c := range cases {
		got := Wakes(last, c.now, c.move)
		var kinds []WakeKind
		for _, w := range got {
			kinds = append(kinds, w.Kind)
		}
		if strings.Join(toS(kinds), ",") != strings.Join(toS(c.kinds), ",") {
			t.Errorf("%s: %v", c.name, kinds)
			continue
		}
		if c.text != "" && !strings.Contains(got[0].Sentence, c.text) {
			t.Errorf("%s: %q", c.name, got[0].Sentence)
		}
	}
	if MovePct("") != 8 || MovePct("12.5") != 12.5 || MovePct("-1") != 8 || MovePct("x") != 8 {
		t.Error("MovePct")
	}
	if ReviewInterval("") != 24*time.Hour || ReviewInterval("6") != 6*time.Hour {
		t.Error("ReviewInterval")
	}
}

func toS(k []WakeKind) []string {
	out := []string{}
	for _, x := range k {
		out = append(out, string(x))
	}
	return out
}

func TestNext(t *testing.T) {
	day := 24 * time.Hour
	last := at.Add(-25 * time.Hour)
	recent := at.Add(-2 * time.Hour)
	wake := []Wake{{Kind: PriceMove, Mint: s(mintA), Sentence: "ORBT rose 9%."}}
	cases := []struct {
		name    string
		last    *time.Time
		step    budgetsteps.Step
		wakes   []Wake
		g       Gate
		start   bool
		trigger budgetsteps.Trigger
		drop    bool
	}{
		{"first run boots", nil, budgetsteps.Normal, nil, Gate{}, true, budgetsteps.Boot, false},
		{"due after 24 hours", &last, budgetsteps.Normal, nil, Gate{}, true, budgetsteps.Scheduled, false},
		{"not due after 2 hours", &recent, budgetsteps.Normal, nil, Gate{}, false, "", false},
		{"slow doubles the interval", &last, budgetsteps.Slow, nil, Gate{}, false, "", false},
		{"wake starts early", &recent, budgetsteps.Normal, wake, Gate{}, true, budgetsteps.Wake, false},
		{"wake only skips the schedule", &last, budgetsteps.WakeOnly, nil, Gate{}, false, "", false},
		{"wake only still wakes", &recent, budgetsteps.WakeOnly, wake, Gate{}, true, budgetsteps.Wake, false},
		{"off runs nothing", &last, budgetsteps.Off, wake, Gate{}, false, "", false},
		{"one in flight", &last, budgetsteps.Normal, wake, Gate{InFlight: true}, false, "", false},
		{"watch paused drops wakes", &last, budgetsteps.Normal, wake, Gate{WatchPaused: true}, false, "", true},
		{"stopped drops wakes", &last, budgetsteps.Normal, wake, Gate{Stopped: true}, false, "", true},
	}
	for _, c := range cases {
		got := Next(c.last, at, c.step, day, c.wakes, c.g)
		if got.Start != c.start || got.Trigger != c.trigger || got.DropWakes != c.drop || got.Reason == "" {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

// When one signer alone can move the treasury the reply must answer on the
// signers; its reasons are number-checked like any note, and the summary
// says the decision.
func TestSignersAnswer(t *testing.T) {
	v := 2.0
	d := BuildDigest(Inputs{At: time.Now(), Step: "normal"})
	d.Team = &Team{From: "1 of 2", BelowStandard: true, Signers: &Fact{ID: 77, Name: "signers", Value: &v, Unit: "count", Display: "2"}}
	if res := Validate(Reply{}, d); res.Status != StatusHeld || res.Signers != nil {
		t.Fatalf("no answer: %+v", res)
	}
	if res := Validate(Reply{Signers: &SignersAnswer{Decision: "sell", Why: "x"}}, d); res.Status != StatusHeld {
		t.Fatalf("bad decision: %+v", res)
	}
	if res := Validate(Reply{Signers: &SignersAnswer{Decision: "decline", Why: "One signer could move $45,000 alone."}}, d); res.Status != StatusHeld || res.NumberCheck.OK {
		t.Fatalf("unsourced: %+v", res)
	}
	res := Validate(Reply{Signers: &SignersAnswer{Decision: "propose", Why: "Either of the {fact:77} members can move it all.", FactIDs: []int64{77}}}, d)
	if res.Status != StatusDone || res.Signers == nil || res.Signers.Decision != "propose" || !strings.HasSuffix(res.Summary, "On the signers, it suggests that more of them approve.") {
		t.Fatalf("accepted: %+v", res)
	}
	// no question asked: an answer is ignored
	d.Team.BelowStandard = false
	if res := Validate(Reply{Signers: &SignersAnswer{Decision: "propose", Why: "x"}}, d); res.Signers != nil || res.Status != StatusDone {
		t.Fatalf("not asked: %+v", res)
	}
}

// A threshold where one signer alone can move money wakes a closer look
// once, until a look has read that same threshold.
func TestSignersWake(t *testing.T) {
	if ws := Wakes(Marks{}, Marks{Signers: "1 of 2"}, 0); len(ws) != 1 || ws[0].Kind != SignersBelow {
		t.Fatalf("first: %v", ws)
	}
	if ws := Wakes(Marks{Signers: "1 of 2"}, Marks{Signers: "1 of 2"}, 0); len(ws) != 0 {
		t.Fatalf("judged: %v", ws)
	}
	if ws := Wakes(Marks{Signers: "1 of 2"}, Marks{}, 0); len(ws) != 0 {
		t.Fatalf("fixed: %v", ws)
	}
}
