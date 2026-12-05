package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/identity"
)

// GET /api/subjects/{id}/identity against a throwaway Postgres, with
// fictional assets and obviously fake addresses.

func getIdentity(t *testing.T, srv *httptest.Server, id string) (int, identity.Identity) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/subjects/"+id+"/identity", nil)
	req.Header.Set("Authorization", "Bearer "+watchToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out identity.Identity
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, out
}

func TestSubjectIdentityEndpoint(t *testing.T) {
	pool := testPool(t)
	_, srv := watchServer(t, pool, 1)
	ctx := context.Background()
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	sym := "IDT" + tag[len(tag)-5:]
	mint := "FakeMint" + strings.Repeat("1", 34-len(tag)) + tag // base58 shaped, fictional
	mint = strings.NewReplacer("0", "2").Replace(mint)
	exec := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}

	subj := exec(`insert into subjects (kind, chain, identifier, name, symbol, status) values ('token', 'solana', $1, $2, $3, 'watchlist') returning id::text`,
		mint, "Identity Dog "+tag, sym)
	twin := exec(`insert into subjects (kind, chain, identifier, name, symbol, status) values ('token', 'base', $1, $2, $3, 'candidate') returning id::text`,
		"0xfeedfacefeedfacefeedfacefeedface"+fmt.Sprintf("%08d", rand.Intn(1e8)), "Identity Dog on Base "+tag, sym)
	excerpt, _ := json.Marshal(map[string]any{"dex": "raydium", "pair": "FakePair3333333333333333333333333333333333", "liquidity_usd": 41000})
	gate, _ := json.Marshal(map[string]any{"passed": true, "hard": map[string]any{"liquidity_usd": map[string]any{"excerpt": string(excerpt)}}, "soft": map[string]any{}})
	seen := time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC)
	exec(`insert into candidates (chain, identifier, name, feed, feeds, kind, symbol, url, first_seen, links, signals, subject_id, gate_result, gate_at, status)
		values ('solana', $1, $2, 'dexscreener', '{dexscreener}', 'token', $3, $4, $5, $6, '{"boost_amount": 10}', $7, $8, $9, 'picked') returning id::text`,
		mint, "Identity Dog "+tag, sym, "https://dexscreener.com/solana/"+mint, seen,
		`{"twitter": "https://twitter.com/identitydog`+tag+`", "website": "https://identitydog.example", "telegram": "javascript:alert(1)"}`,
		subj, gate, seen.Add(time.Hour))
	exec(`insert into evidence (subject, subject_id, source_type, source_url, claim, reliability, role) values ('{}', $1, 'official', $2, 'the project names its X account', 'official', 'project') returning id::text`,
		subj, "https://x.com/identitydog"+tag+"/status/42")
	exec(`insert into evidence (subject, subject_id, source_type, source_url, claim, reliability, role) values ('{}', $1, 'official', $2, 'docs', 'official', 'project') returning id::text`,
		subj, "https://docs.identitydog.example/start")
	exec(`insert into evidence (subject, subject_id, source_type, source_url, claim, reliability, role) values ('{}', $1, 'social', $2, 'someone posted', 'social', 'narrative') returning id::text`,
		subj, "https://x.com/someoneelse/status/7")
	Mandate := exec(`select id::text from watchlists where owner = 'mandate'`)
	exec(`insert into watchlist_items (watchlist_id, subject_id, added_by, entry_price, entry_price_at) values ($1, $2, 'mandate', 0.002, now()) returning id::text`, Mandate, subj)
	exec(`insert into price_history (subject_id, price_usd, liquidity_usd, source, ts) values ($1, 0.0015, 39000, 'dexscreener', $2) returning id::text`, subj, seen.Add(2*time.Hour))
	job := exec(`insert into jobs (kind, subject, status, subject_id) values ('research', '{}', 'done', $1) returning id::text`, subj)
	run := exec(`insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), $1, 'done', 'recorded', 'test', $2) returning id::text`, job, subj)
	report := exec(`insert into reports (subject_id, run_id, created_at) values ($1, $2, $3) returning id::text`, subj, run, seen.Add(30*time.Hour))
	bundle := exec(`insert into run_bundles (subject_id, job_id, status, started_at, finished_at) values ($1, $2, 'done', $3, $4) returning id::text`,
		subj, job, seen.Add(28*time.Hour), seen.Add(31*time.Hour))

	code, id := getIdentity(t, srv, subj)
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if id.Address != mint || id.ChainLabel != "Solana" || id.Symbol != sym {
		t.Fatalf("identity = %+v", id)
	}
	if len(id.Pairs) != 1 || id.Pairs[0].Dex != "raydium" {
		t.Errorf("pairs = %+v", id.Pairs)
	}
	direct := map[string]string{}
	for _, l := range id.Direct {
		direct[l.Label] = l.URL
	}
	if direct["DexScreener"] != "https://dexscreener.com/solana/"+mint || direct["Solscan"] != "https://solscan.io/token/"+mint {
		t.Errorf("direct = %v", direct)
	}
	var x *identity.Link
	for i, l := range id.Project {
		if strings.HasPrefix(l.URL, "javascript") || strings.Contains(l.URL, "someoneelse") {
			t.Errorf("served %q", l.URL)
		}
		if l.Kind == "x" {
			x = &id.Project[i]
		}
	}
	if x == nil || x.URL != "https://x.com/identitydog"+tag || len(x.Sources) != 2 {
		t.Errorf("x link = %+v", x)
	}
	p := id.Provenance
	if p.FoundBy != "mandate" || p.Feed != "dexscreener" || p.FirstSeen == nil || !p.FirstSeen.Equal(seen) {
		t.Errorf("provenance = %+v", p)
	}
	if p.FirstLiquidity == nil || *p.FirstLiquidity != 41000 || p.FirstPrice == nil || *p.FirstPrice != 0.0015 {
		t.Errorf("first = %+v", p)
	}
	if p.ReportID != report || p.DeepDiveID != bundle || p.LastResearched == nil || !p.LastResearched.Equal(seen.Add(31*time.Hour)) {
		t.Errorf("research = %+v", p)
	}
	if len(p.Lists) != 1 || p.Lists[0].Owner != "mandate" {
		t.Errorf("lists = %+v", p.Lists)
	}
	// The Base twin under the same symbol is a plain warning.
	found := false
	for _, w := range id.Warnings {
		if w.Code == "same_symbol" && strings.Contains(w.Text, sym) {
			found = true
		}
	}
	if !found || len(id.SameSymbol) != 1 || id.SameSymbol[0].SubjectID != twin {
		t.Errorf("same symbol: %+v %+v", id.Warnings, id.SameSymbol)
	}

	// A stock the operator added.
	stock := exec(`insert into subjects (kind, identifier, name, symbol, status) values ('stock', $1, 'Example Corp', $1, 'watchlist') returning id::text`, "EXM"+tag[len(tag)-4:])
	code, sid := getIdentity(t, srv, stock)
	if code != http.StatusOK || sid.Ticker == "" || sid.Address != "" || sid.Provenance.FoundBy != "unknown" {
		t.Errorf("stock = %d %+v", code, sid)
	}
	hasEdgar := false
	for _, l := range sid.Direct {
		hasEdgar = hasEdgar || l.Label == "SEC EDGAR"
	}
	if !hasEdgar {
		t.Errorf("stock links = %+v", sid.Direct)
	}

	// Unknown and malformed ids.
	if code, _ := getIdentity(t, srv, "00000000-0000-4000-8000-000000000999"); code != http.StatusNotFound {
		t.Errorf("unknown id answered %d", code)
	}
	if code, _ := getIdentity(t, srv, "not-a-uuid"); code != http.StatusNotFound {
		t.Errorf("malformed id answered %d", code)
	}
	// Read only: nothing was written by the reads.
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from subject_tokens where subject_id = $1`, subj).Scan(&n)
	if n != 0 {
		t.Error("the endpoint wrote a resolution")
	}
}
