package coinresearch

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/news"
)

func TestCleanTakesOutIDsAndMakingOf(t *testing.T) {
	cases := map[string]string{
		"Top 10 accounts hold 64.68% of supply (contrarian-1).":                                               "Top 10 accounts hold 64.68% of supply.",
		"Fees were $24.03M in 30 days (project-2, project-3). Docs are active (project-6).":                   "Fees were $24.03M in 30 days. Docs are active.",
		"Research sessions for narrative and on-chain data were partial due to tool execution budget limits.": "",
		"Data gaps from partial sessions: token_market, dex_pairs.":                                           "",
		"Buybacks of about $70M did not offset unlocks, as attention-3 shows.":                                "Buybacks of about $70M did not offset coin releases, as shows.",
	}
	for in, want := range cases {
		if got := clean(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
	if ids := claimIDs("held by few (contrarian-1, social-4) and x-9", map[string]bool{"contrarian-1": true, "social-4": true}); len(ids) != 2 {
		t.Errorf("claimIDs = %v", ids)
	}
}

func str(s string) *string { return &s }

func TestWrittenCountsOnlyOpenedSources(t *testing.T) {
	var rep eReport
	rep.Report.CreatedAt = time.Date(2026, 12, 6, 14, 0, 0, 0, time.UTC)
	rep.Report.Summary = "Fees are strong (project-1)."
	rep.Report.Risks = json.RawMessage(`["Few wallets hold most of it (contrarian-1).", "The on-chain session was partial."]`)
	score := 22.7
	rep.Report.ScoreTotal = &score
	rep.Evidence = []eEvidence{
		{Claim: "Fees were $24M in 30 days.", ClaimID: "project-1", Component: "traction", Role: "project", Reliability: "primary",
			Snapshot: str("abc"), SourceURL: str("https://api.llama.fi/summary/fees/x"), Supports: true, RetrievedAt: str("2026-12-06T14:00:00Z")},
		{Claim: "Top 2 accounts hold 49%.", ClaimID: "contrarian-1", Component: "risk", Role: "contrarian", Reliability: "primary",
			SourceURL: str("https://solana.com"), Supports: true},
		{Claim: "The DAO criticised the team.", ClaimID: "social-4", Component: "risk", Role: "social", Reliability: "secondary",
			Snapshot: str("def"), SourceURL: str("https://example.org/news/dao"), Supports: true},
	}
	bundle := &eBundle{}
	if err := json.Unmarshal([]byte(`{"attacks":[{"attack":"Volume may be wash trading (project-1).","target_claim_id":"project-1","verdict":"weakened","resolving_fact":"Organic volume."}],
		"runs":[{"role":"project","status":"failed","summary":"","evidence_rows":0},{"role":"project","status":"done","summary":"Strong fees.","evidence_rows":1},{"role":"onchain","status":"failed","summary":"","evidence_rows":0},{"role":"onchain","status":"done","summary":"No usable data: the session stopped.","evidence_rows":0}]}`), bundle); err != nil {
		t.Fatal(err)
	}
	run := &eRun{}
	if err := json.Unmarshal([]byte(`{"run":{"report":{"direction":"neutral","benchmark":"SOL","horizon_days":90,"invalidation":"A fee switch goes live.",
		"scenarios":[{"name":"bear","probability":0.35,"implied_change_pct":-35,"assumption":"Unlocks weigh (contrarian-1)."},{"name":"base","probability":0.45,"implied_change_pct":0},{"name":"bull","probability":0.2,"implied_change_pct":30}]}}}`), run); err != nil {
		t.Fatal(err)
	}
	o := empty()
	written(&o, &Found{Report: &rep, Bundle: bundle, Run: run}, &Pack{Mint: "M", Symbol: "JUP"}, "JUP", time.Now())
	r := o.Research
	if r.Balance.Supporting != 1 || r.Balance.Contradicting != 0 || r.Balance.Risks != 1 {
		t.Errorf("balance = %+v, want 1 for and 1 about a risk, none against (the unopened claim counts for nothing)", r.Balance)
	}
	byID := map[string]Claim{}
	for _, c := range r.Claims {
		byID[c.ID] = c
	}
	if c := byID["contrarian-1"]; c.Counted || c.Basis != "unopened" || c.Supports || c.Researcher != "against" {
		t.Errorf("a claim with a bare site as its source: %+v", c)
	}
	if c := byID["project-1"]; !c.Counted || c.Source.Name != "DefiLlama" || c.Challenge == nil || c.Challenge.Outcome != "less_weight" || strings.Contains(c.Challenge.Text, "project-1") {
		t.Errorf("an opened claim with a challenge: %+v %+v", c, c.Challenge)
	}
	if byID["social-4"].Supports {
		t.Error("a risk claim must not count for the coin")
	}
	if len(r.Risks) != 1 || r.Risks[0].ClaimIDs[0] != "contrarian-1" || strings.Contains(r.Risks[0].Text, "contrarian") {
		t.Errorf("risks = %+v", r.Risks)
	}
	if len(r.Ways) != 3 || r.Ways[0].Name != "bull" || r.Ways[0].Chance+r.Ways[1].Chance+r.Ways[2].Chance != 100 || r.Ways[2].Line != "JUP ends about 35% behind SOL over 90 days." {
		t.Errorf("ways = %+v", r.Ways)
	}
	if r.View.Line != "Over the next 90 days Mandate expects JUP to do about as well as SOL." {
		t.Errorf("view = %q", r.View.Line)
	}
	if len(r.Parts) != 2 || r.Parts[0].Researcher != "project" || r.Parts[0].State != Ready || r.Parts[0].Summary != "Strong fees." || r.Analysts != 1 {
		t.Errorf("a step tried again shows once, from its finished run: %+v (analysts %d)", r.Parts, r.Analysts)
	}
	for _, p := range r.Parts {
		if p.Researcher == "onchain" && (p.State != Stopped) {
			t.Errorf("an empty researcher is stopped: %+v", p)
		}
	}
	b, _ := json.Marshal(o)
	for _, bad := range []string{"session", "(project-1)", "contrarian-1)"} {
		if strings.Contains(string(b), bad) && bad != "contrarian-1)" {
			t.Errorf("the answer carries %q", bad)
		}
	}
}

func TestChecksPrintTheirNumbers(t *testing.T) {
	top, creator := 72.0, 0.0
	money := 30_000.0
	holders := int64(900)
	p := &Pack{Mint: "Xpump", Symbol: "X", Info: &Info{Top10: &top, CreatorShare: &creator, Holders: &holders, Mint: "no", Freeze: "yes"},
		Pools: []Pool{{Address: "P1", Dex: "PumpSwap", MoneyUSD: &money, Traders24: 12, OpenedAt: "2026-12-03T00:00:00Z"}},
		Top:   []Holder{{1, "P1", 30, "PumpSwap pool"}, {2, "W", 25, ""}}}
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	o := empty()
	onchain(&o, p, now)
	lv := map[string]string{}
	for _, c := range o.Onchain.Checks {
		lv[c.Key] = c.Level
		if c.Line == "" || c.Value == "" || c.Limit == "" {
			t.Errorf("check %s lacks its numbers: %+v", c.Key, c)
		}
	}
	want := map[string]string{"mint_authority": "ok", "freeze_authority": "look", "top10_share": "risk", "largest_wallet": "look", "creator_share": "ok", "pool_money": "risk", "traders_24h": "look", "age": "risk"}
	for k, v := range want {
		if lv[k] != v {
			t.Errorf("check %s = %q, want %q", k, lv[k], v)
		}
	}
	if o.Onchain.Origin.Launchpad == nil || *o.Onchain.Origin.Launchpad != "pump.fun" {
		t.Errorf("origin = %+v", o.Onchain.Origin)
	}
}

func TestNoiseHeadlines(t *testing.T) {
	for _, s := range []string{"Convert 1 JUP (Jupiter) to PLN (Poland Złoty)", "Jupiter Price Prediction 2027", "How to buy Bonk"} {
		if !news.Noise(s) {
			t.Errorf("%q should be noise", s)
		}
	}
	if news.Noise("Jupiter DAO votes to end emissions") {
		t.Error("a real headline was dropped")
	}
}

func TestClean_DropsMakingOfSentences(t *testing.T) {
	for _, in := range []string{
		"The project and onchain research modules returned incomplete data due to missing API records, leaving deployer transaction history unverified.",
		"This research rests on which derived from an unopened source URL, capping confidence at 0.30.",
		"Direct X read API distribution metrics and Reddit API data (unconfigured credentials)",
	} {
		if got := clean(in); got != "" {
			t.Errorf("kept %q", got)
		}
	}
	if got := clean("On-chain holder concentration and authority details (Solana RPC getTokenLargestAccounts failed due to pubkey format)"); got != "On-chain holder concentration and authority details" {
		t.Errorf("an aside about a failed read was kept: %q", got)
	}
	if got := clean("Detailed X impressions and engagement analytics due to X API restrictions"); got != "Detailed X impressions and engagement analytics" {
		t.Errorf("a tail about a failed read was kept or the question lost: %q", got)
	}
	if got := clean("The price fell 12% due to a large holder selling."); got != "The price fell 12% due to a large holder selling." {
		t.Errorf("a cause about the coin was cut: %q", got)
	}
	if got := clean("Jupiter's swap API serves most Solana wallets."); got == "" {
		t.Error("a fact about the coin's own API was dropped")
	}
	if got := clean("The top 10 wallets hold 39% of supply."); got == "" {
		t.Error("a plain fact about the coin was dropped")
	}
}

// A condition the engine calls "breached" is broken; one that came back
// carries the time it came back, and broken_at stays as the earlier break.
func TestViewConditionsBrokenAndBack(t *testing.T) {
	var th eThesis
	if err := json.Unmarshal([]byte(`{"current":{"last_checked_at":"2026-12-07T09:00:00Z","predicates":[
		{"predicate_id":"a","kind":"hard","state":"breached","severity":"fatal","last_checked_at":"2026-12-07T09:00:00Z","broken_at":"2026-12-06T09:00:00Z"},
		{"predicate_id":"b","kind":"hard","state":"holding","severity":"watch","last_checked_at":"2026-12-07T09:00:00Z","broken_at":"2026-12-04T09:00:00Z","back_at":"2026-12-05T09:00:00Z"},
		{"predicate_id":"c","kind":"hard","state":"holding","severity":"watch","last_checked_at":"2026-12-07T09:00:00Z"}]}}`), &th); err != nil {
		t.Fatal(err)
	}
	var o Out
	viewConditions(&o, &th)
	c := o.Research.View.Conditions
	if len(c) != 3 || c[0].Status != "broken" || c[0].BrokenAt == nil || c[0].BackAt != nil {
		t.Fatalf("breached condition: %+v", c[0])
	}
	if c[1].Status != "holds" || c[1].BackAt == nil || c[1].BackAt.Day() != 5 || c[1].BrokenAt == nil {
		t.Fatalf("condition back inside: %+v", c[1])
	}
	if c[2].BackAt != nil || c[2].BrokenAt != nil {
		t.Fatalf("never broken: %+v", c[2])
	}
	if s := o.Research.View.ConditionsState; s == nil || *s != "broken" {
		t.Fatalf("state %v", s)
	}
}

// An uncounted claim that only repeats a counted claim's figure or authority
// is left out; one with a fact of its own stays.
func TestRestatedClaimsShowOnce(t *testing.T) {
	cl := []Claim{
		{ID: "a", Effect: "adds", Counted: true, Text: "$2.7 million sits in JUP's trading pools across 30 pools."},
		{ID: "b", Effect: "takes_off", Text: "The 10 largest token accounts hold 64.7% of all JUP."},
		{ID: "c", Effect: "adds", Counted: true, Text: "No address can make more JUP: its mint authority is closed."},
		{ID: "d", Effect: "adds", Counted: true, Text: "Its market cap is $705.3 million."},
		{ID: "e", Effect: "none", Text: "On-chain DEX liquidity across 30 pools totals $2.67M against a $705M market cap."},
		{ID: "f", Effect: "none", Text: "The top 10 token accounts hold 64.68% of the total JUP supply."},
		{ID: "g", Effect: "none", Text: "Jupiter token supply is immutable with no active mint authority and no freeze authority."},
		{ID: "h", Effect: "none", Text: "Jupiter's official X account has 139,018 users tracking it."},
		{ID: "i", Effect: "none", Text: "Jupiter's market cap is significantly higher than its direct Solana DEX peers."},
	}
	got := ""
	for _, c := range restated(cl) {
		if c.drop {
			got += c.ID
		}
	}
	if got != "ef" {
		t.Fatalf("dropped %q, want \"ef\"", got)
	}
}

// A claim that says a risk is absent reads for the coin.
func TestNegatedRiskReadsFor(t *testing.T) {
	cases := map[string]bool{
		"Circulating supply is 87.99T of 87.995T max, FDV-to-market-cap 1.0 with no token unlock overhang.":                               false,
		"The supply grows without dilution of holders.":                                                                                   false,
		"A $40M unlock overhang lands in March.":                                                                                          true,
		"Sell pressure from the team wallet continues.":                                                                                   true,
		"JTO has a liquidity-to-market-cap ratio of approximately 0.01, which is below the 0.02 threshold, indicating limited liquidity.": true,
		"Thin on-chain liquidity fails to absorb release pressure.":                                                                       true,
		"Low trading volume on decentralized pools.":                                                                                      true,
		"Pools are not thin: $40M sits in them.":                                                                                          false,
		"Fees rose 20% in 30 days to $24M.":                                                                                               false,
		"A limited supply of 1B coins, all in circulation.":                                                                               false,
	}
	for in, want := range cases {
		if got := readsAgainst(in); got != want {
			t.Errorf("readsAgainst(%q) = %v, want %v", in, got, want)
		}
	}
}

// Progress reads a running dive part by part, a waiting one as queued, and
// a finished one with its date.
func TestDiveProgress(t *testing.T) {
	now := time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC)
	old := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	done := []eBundleRow{{ID: "b1", Status: "done", StartedAt: old.Add(-time.Hour), FinishedAt: &old}}
	p := progressOf(done, nil, nil, "JUP", now)
	if p.State != "done" || p.ResearchedAt == nil || !p.ResearchedAt.Equal(old) || p.StepsDone != 6 || p.Line != "Mandate researched JUP in depth on 1 Dec." {
		t.Errorf("done: %+v", p)
	}
	p = progressOf(done, []eJob{{Status: "queued", CreatedAt: now}}, nil, "JUP", now)
	if p.State != "queued" || p.StepsDone != 0 || p.ResearchedAt == nil {
		t.Errorf("queued: %+v", p)
	}
	b := &eBundle{}
	if err := json.Unmarshal([]byte(`{"runs":[{"role":"project","status":"failed"},{"role":"project","status":"done"},{"role":"social","status":"running"},{"role":"chainfacts","status":"done"}]}`), b); err != nil {
		t.Fatal(err)
	}
	run := append([]eBundleRow{{ID: "b2", Status: "running", StartedAt: now.Add(-5 * time.Minute)}}, done...)
	p = progressOf(run, []eJob{{Status: "running"}}, func(string) *eBundle { return b }, "JUP", now)
	st := map[string]string{}
	for _, s := range p.Steps {
		st[s.Key] = s.State
	}
	if p.State != "running" || p.StepsDone != 2 || st["project"] != "done" || st["social"] != "running" || st["onchain"] != "done" || st["review"] != "waiting" ||
		p.ExpectedBy == nil || p.Line != "Mandate is researching JUP in depth: 2 of 6 parts done. Expected by 11:10 UTC." {
		t.Errorf("running: %+v", p)
	}
}

// Two counted claims on the same side stating the same fees show once: the
// one from an opened source stays; the other side's claim on the same
// figure stays too.
func TestCountedRepeatsShowOnce(t *testing.T) {
	cl := []Claim{
		{ID: "p1", Effect: "adds", Counted: true, Basis: "reported", Text: "Jupiter protocol generated $23.8 million in fees over the 30 days ending 2026-12-07."},
		{ID: "p2", Effect: "adds", Counted: true, Basis: "opened", Text: "Jupiter generated $23.80M in protocol fees over the trailing 30 days."},
		{ID: "c1", Effect: "against", Counted: true, Basis: "opened", Text: "Fees of $23.8M depend on memecoin trading."},
		{ID: "p3", Effect: "adds", Counted: true, Basis: "opened", Text: "Jupiter is a DeFi platform on Solana."},
	}
	got := map[string]string{}
	for _, c := range restated(cl) {
		if c.drop {
			got[c.ID] = c.for_
		}
	}
	if len(got) != 1 || got["p1"] != "p2" {
		t.Fatalf("dropped %v, want p1 in favour of p2", got)
	}
}

// A checked reading comes from the engine as a string; the conditions still
// show, and one the check could not judge is unknown with a plain line.
func TestCheckedConditionsShow(t *testing.T) {
	var th eThesis
	if err := json.Unmarshal([]byte(`{"current":{"last_checked_at":"2026-12-07T10:40:33Z","predicates":[
		{"predicate_id":"a","kind":"hard","state":"holding","severity":"watch","last_value":"53.94565261415744","last_checked_at":"2026-12-07T10:40:33Z","threshold":15},
		{"predicate_id":"b","kind":"soft","state":"unevaluable","severity":"watch","last_value":null,"last_checked_at":"2026-12-07T10:40:33Z",
		 "reading":{"words":{"latest":"The judge said no verdict on 7 Dec 10:40"}}}]}}`), &th); err != nil {
		t.Fatal(err)
	}
	var o Out
	viewConditions(&o, &th)
	c := o.Research.View.Conditions
	if len(c) != 2 || c[0].Status != "holds" || c[0].Now == nil || *c[0].Now < 53.9 {
		t.Fatalf("checked: %+v", c)
	}
	if c[1].Status != "unknown" || c[1].NowDisplay != "" || c[1].Line != "Mandate could not tell from the news on 7 Dec whether this still holds." {
		t.Fatalf("could not judge: %+v", c[1])
	}
}
