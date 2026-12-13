package research

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/mide-clp/mandate/internal/notes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/store"
)

// Synthetic mints and made-up ids only.
const (
	mintA = "Tok1111111111111111111111111111111111111111"
	mintB = "Tok2222222222222222222222222222222222222222"
	token = "test-write-token"
)

func testPool(t *testing.T) *pgxpool.Pool {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `delete from usage_daily where subject = 'research'`); err != nil {
		t.Fatal(err)
	}
	return pool
}

// engine is a fake research-core: the list, item, research and report
// routes Mandate uses, with what it was asked.
type engine struct {
	mu        sync.Mutex
	lists     []map[string]any
	items     map[string]string // token address -> item id
	adds      map[string]int    // token address -> adds
	researchs map[string]int    // item id -> research asked
	badAuth   int
	open      bool   // a deep dive is open
	reportID  string // the latest report, "" for none
	report    string // GET /api/reports/{id}
	run       string // GET /api/runs/{id}
	asks      string // GET /api/subjects/{id}/asks
	gone      bool   // every item read is 404
	oldItem   bool   // the item was on the list before
	asked     []string
	askCode   int      // POST /api/subjects/{id}/asks answers this (0: 201)
	again     string   // GET /api/rerearch ("" answers 404)
	breaks    []string // each PUT /api/note-breaks body
}

func newEngine() *engine {
	return &engine{items: map[string]string{}, adds: map[string]int{}, researchs: map[string]int{}, asks: `{"asks":[]}`}
}

func (e *engine) handler() http.Handler {
	mux := http.NewServeMux()
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+token {
				e.mu.Lock()
				e.badAuth++
				e.mu.Unlock()
				http.Error(w, `{"error":"not signed in"}`, http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("GET /api/watchlists", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		out := append([]map[string]any{{"id": "list-mandate", "owner": "mandate", "name": ListName}}, e.lists...)
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("POST /api/watchlists", auth(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		e.mu.Lock()
		defer e.mu.Unlock()
		l := map[string]any{"id": "list-1", "owner": "user", "name": in.Name}
		e.lists = append(e.lists, l)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(l)
	}))
	mux.HandleFunc("POST /api/watchlists/{id}/items", auth(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		e.mu.Lock()
		defer e.mu.Unlock()
		if r.PathValue("id") != "list-1" || in["chain"] != "solana" || in["token_address"] == "" {
			http.Error(w, "bad add", http.StatusBadRequest)
			return
		}
		a := in["token_address"]
		e.adds[a]++
		id, ok := e.items[a]
		if !ok {
			id = "item-" + a[3:7]
			e.items[a] = id
		}
		at := time.Now().UTC()
		if e.oldItem {
			at = at.Add(-48 * time.Hour)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "subject_id": "subj-" + a[3:7], "added_at": at, "research": nil})
	}))
	mux.HandleFunc("POST /api/watchlist-items/{id}/research", auth(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.researchs[r.PathValue("id")]++
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"job":{"id":"job-1","status":"queued"}}`))
	}))
	mux.HandleFunc("GET /api/watchlist-items/{id}/research", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.gone {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		out := map[string]any{"item_id": r.PathValue("id"), "open": nil, "last_report_id": e.reportID}
		if e.open {
			out["open"] = map[string]any{"id": "job-1", "status": "running"}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("GET /api/reports/{id}", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		_, _ = w.Write([]byte(e.report))
	})
	mux.HandleFunc("GET /api/runs/{id}", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		_, _ = w.Write([]byte(e.run))
	})
	mux.HandleFunc("GET /api/subjects/{id}/asks", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		_, _ = w.Write([]byte(e.asks))
	})
	mux.HandleFunc("POST /api/subjects/{id}/asks", auth(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		var in struct {
			Question string `json:"question"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if e.askCode != 0 {
			w.WriteHeader(e.askCode)
			_, _ = w.Write([]byte(`{"error":"no more questions today"}`))
			return
		}
		e.asked = append(e.asked, r.PathValue("id")+" "+in.Question)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ask":{"id":"a1"},"job_id":"j1","line":"queued"}`))
	}))
	mux.HandleFunc("GET /api/rerearch", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.again == "" || r.URL.Query().Get("subject_id") == "" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(e.again))
	})
	mux.HandleFunc("PUT /api/note-breaks", auth(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		b, _ := io.ReadAll(r.Body)
		e.breaks = append(e.breaks, string(b))
		_, _ = w.Write([]byte(`{"broken":0,"new":0}`))
	}))
	return mux
}

func rig(t *testing.T, perDay int) (*Seam, *engine, *pgxpool.Pool) {
	pool := testPool(t)
	e := newEngine()
	srv := httptest.NewServer(e.handler())
	t.Cleanup(srv.Close)
	s := New(Config{BaseURL: srv.URL + "/", Token: func() string { return token }, PerDay: perDay, Pool: pool})
	return s, e, pool
}

func TestSentOnce(t *testing.T) {
	s, e, pool := rig(t, 10)
	ctx := context.Background()
	for range 3 {
		if err := s.Add(ctx, mintA, "aaa", ViaCoin); err != nil {
			t.Fatal(err)
		}
	}
	if e.adds[mintA] != 1 || e.researchs["item-1111"] != 1 || e.badAuth != 0 || len(e.lists) != 1 {
		t.Fatalf("adds %v research %v bad auth %d lists %v", e.adds, e.researchs, e.badAuth, e.lists)
	}
	var via, subj string
	if err := pool.QueryRow(ctx, `select via, subject_id from mandate.research_subject where mint = $1`, mintA).Scan(&via, &subj); err != nil || via != ViaCoin || subj != "subj-1111" {
		t.Fatalf("row %q %q %v", via, subj, err)
	}
	if n, _ := s.SentToday(ctx); n != 1 {
		t.Fatalf("counted %d", n)
	}
	// the background way: sent once however often it is brought
	for range 5 {
		s.Bring(ctx, mintB, "bbb", ViaWallet)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, _, ok, _ := s.Added(ctx, mintB); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never sent")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if e.adds[mintB] != 1 {
		t.Fatalf("adds %v", e.adds)
	}
	if n, _ := s.SentToday(ctx); n != 2 {
		t.Fatalf("counted %d", n)
	}
}

// A coin already on the engine's list goes in the table and costs nothing.
func TestAlreadyThere(t *testing.T) {
	s, e, _ := rig(t, 10)
	e.oldItem = true
	if err := s.Add(context.Background(), mintA, "", ViaWallet); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.SentToday(context.Background()); n != 0 {
		t.Fatalf("counted %d", n)
	}
}

func TestCap(t *testing.T) {
	s, e, _ := rig(t, 1)
	ctx := context.Background()
	if err := s.Add(ctx, mintA, "", ViaCoin); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(ctx, mintB, "", ViaCoin); !errors.Is(err, ErrCap) {
		t.Fatalf("over the cap: %v", err)
	}
	if e.adds[mintB] != 0 {
		t.Fatalf("sent over the cap: %v", e.adds)
	}
	// none a day
	s0, e0, _ := rig(t, 0)
	if err := s0.Add(ctx, mintA, "", ViaCoin); !errors.Is(err, ErrCap) || len(e0.adds) != 0 {
		t.Fatalf("cap 0: %v %v", err, e0.adds)
	}
}

func TestOffAndUnreachable(t *testing.T) {
	ctx := context.Background()
	if New(Config{BaseURL: " "}) != nil {
		t.Fatal("no URL should be off")
	}
	var none *Seam
	none.Bring(context.Background(), mintA, "", ViaCoin) // a nil seam does nothing
	if _, ok := none.Report(ctx, mintA, ""); ok {
		t.Fatal("nil seam report")
	}
	if err := none.Add(ctx, mintA, "", ViaCoin); !errors.Is(err, ErrOff) {
		t.Fatal(err)
	}

	pool := testPool(t)
	// no write token: nothing is sent
	e := newEngine()
	srv := httptest.NewServer(e.handler())
	defer srv.Close()
	s := New(Config{BaseURL: srv.URL, Token: func() string { return "" }, PerDay: 5, Pool: pool})
	if err := s.Add(ctx, mintA, "", ViaCoin); !errors.Is(err, ErrOff) || len(e.adds) != 0 || len(e.lists) != 0 {
		t.Fatalf("no token: %v %v", err, e.adds)
	}

	// an engine that is down
	down := httptest.NewServer(http.NotFoundHandler())
	url := down.URL
	down.Close()
	s = New(Config{BaseURL: url, Token: func() string { return token }, PerDay: 5, Pool: pool})
	err := s.Add(ctx, mintA, "", ViaCoin)
	if err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("down: %v", err)
	}
	if _, _, ok, _ := s.Added(ctx, mintA); ok {
		t.Fatal("kept a coin that was never sent")
	}
	if n, _ := s.SentToday(ctx); n != 0 {
		t.Fatalf("counted %d", n)
	}
	// a coin sent before, with the engine down: no report, no error
	if _, err := pool.Exec(ctx, `insert into mandate.research_subject (mint, subject_id, item_id, via) values ($1, 's', 'i', 'coin')`, mintA); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, ok := s.Report(ctx, mintA, "AAA"); ok {
		t.Fatal("report from a down engine")
	}
	if time.Since(start) > readTimeout+time.Second {
		t.Fatal("too slow")
	}
	// a coin never sent is not read at all
	if _, ok := s.Report(ctx, mintB, ""); ok {
		t.Fatal("report on a coin never sent")
	}
}

const fullReport = `{"report":{"id":"rep-1","subject_id":"subj-1111","run_id":"run-1","created_at":"2026-12-08T13:21:00Z",
	"summary":"s","risks":["More than half of supply is still to be released.","",7],"unknowns":["Will the release date hold?"]},
	"evidence":[{"source_url":"https://a.example/1","claim_id":"project-1"},{"source_url":"https://a.example/1","claim_id":"project-2"},
	{"source_url":"https://b.example/2","claim_id":"onchain-1"},{"source_url":null,"claim_id":"social-1"}],"snapshots":[]}`

const fullRun = `{"run":{"id":"run-1","report":{"benchmark":"SOL","claims":[{"claim_id":"project-1"},{"claim_id":"onchain-1"}],
	"scenarios":[
	 {"name":"bear","probability":0.17,"assumption":"The largest wallets sell.","implied_change_pct":-22.4,"horizon_days":30},
	 {"name":"base","probability":0.372,"assumption":"The busy week fades.","implied_change_pct":0.3,"horizon_days":30},
	 {"name":"bull","probability":0.458,"assumption":"Trading stays busy.","implied_change_pct":18,"horizon_days":30}]}}}`

func TestReportMapped(t *testing.T) {
	s, e, pool := rig(t, 10)
	ctx := context.Background()
	if err := s.Add(ctx, mintA, "AAA", ViaCoin); err != nil {
		t.Fatal(err)
	}
	e.open, e.reportID, e.report, e.run = true, "rep-1", fullReport, fullRun
	e.asks = `{"asks":[{"id":"ask-1","question":"What would break the case?","fresh":true,"status":"done","created_at":"2026-12-12T16:40:00Z",
		"answer":{"answer":"Pools under $20 million [S1].","answer_sources":[{"ref":"S1","source":"CoinGecko pools","date":"2026-12-14","url":"https://www.geckoterminal.com/solana/pools","web":false},{"ref":"W1","source":"A page","date":null,"url":"javascript:alert(1)","web":true}],"would_change":["A release date brought forward"],"sources":[{"claim":"Pools: $25 million","ref":"S1","source":"CoinGecko","date":"2026-12-14","url":null}],"gaps":["No release calendar."],"fresh":{"asked":true}}},
		{"question":"Still waiting?","fresh":false,"status":"queued","created_at":"2026-12-13T10:00:00Z","answer":null}]}`
	r, ok := s.Report(ctx, mintA, "AAA")
	if !ok || !r.Researching {
		t.Fatalf("report %+v %v", r, ok)
	}
	if len(r.Ways) != 3 || r.Ways[0].Chance+r.Ways[1].Chance+r.Ways[2].Chance != 100 {
		t.Fatalf("ways %+v", r.Ways)
	}
	want := []Way{
		{"AAA ends about 18% ahead of SOL in 30 days", 46, "Trading stays busy."},
		{"AAA ends level with SOL in 30 days", 37, "The busy week fades."},
		{"AAA ends about 22% behind SOL in 30 days", 17, "The largest wallets sell."},
	}
	for i := range want {
		if r.Ways[i] != want[i] {
			t.Fatalf("way %d: %+v", i, r.Ways[i])
		}
	}
	for _, w := range r.Ways {
		if strings.Contains(w.Text, "$") {
			t.Fatalf("a price in %q", w.Text)
		}
	}
	if len(r.Risks) != 1 || r.Risks[0].Text != "More than half of supply is still to be released." || r.Risks[0].Facts == nil || len(r.Risks[0].Facts) != 0 {
		t.Fatalf("risks %+v", r.Risks)
	}
	if len(r.OpenQuestions) != 1 || r.OpenQuestions[0] != "Will the release date hold?" {
		t.Fatalf("open %+v", r.OpenQuestions)
	}
	d := r.Dive
	if d == nil || d.ID != "rep-1" || !d.At.Equal(time.Date(2026, 12, 8, 13, 21, 0, 0, time.UTC)) || d.Sources != 2 || d.Claims != 4 || d.Kept == nil || *d.Kept != 2 {
		t.Fatalf("dive %+v", d)
	}
	// the shared report lists nobody's questions; a wallet reads its own
	if r.Asks == nil || len(r.Asks) != 0 {
		t.Fatalf("asks %+v", r.Asks)
	}
	if got, ok := s.Mine(ctx, mintA, walletAsk); !ok || len(got) != 0 {
		t.Fatalf("no question asked: %+v %v", got, ok)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.research_ask (ask_id, subject_id, wallet_hash) select 'ask-1', subject_id, $2 from mandate.research_subject where mint = $1`,
		mintA, notes.WalletHash(walletAsk)); err != nil {
		t.Fatal(err)
	}
	mine, ok := s.Mine(ctx, mintA, walletAsk)
	if !ok || len(mine) != 1 {
		t.Fatalf("mine %+v %v", mine, ok)
	}
	a := mine[0]
	if a.ID != "ask-1" || a.State != "done" || a.Question != "What would break the case?" || !a.Fresh || a.Answer != "Pools under $20 million [S1]." || len(a.WouldChange) != 1 ||
		len(a.Sources) != 1 || a.Sources[0] != (AskSource{"Pools: $25 million", "S1", "CoinGecko", "2026-12-14", ""}) || len(a.Gaps) != 1 ||
		len(a.AnswerSources) != 2 || a.AnswerSources[0].Ref != "S1" || a.AnswerSources[0].URL != "https://www.geckoterminal.com/solana/pools" ||
		a.AnswerSources[1].URL != "" || !a.AnswerSources[1].Web || a.AnswerSources[1].Date != nil {
		t.Fatalf("ask %+v", a)
	}
	if other, _ := s.Mine(ctx, mintA, "WaLLetOther"+strings.Repeat("A", 32)); len(other) != 0 {
		t.Fatalf("another wallet reads it: %+v", other)
	}
	// kept a minute
	e.mu.Lock()
	e.open = false
	e.mu.Unlock()
	if r, _ = s.Report(ctx, mintA, "AAA"); !r.Researching {
		t.Fatal("not kept")
	}
}

func TestReportAbsentParts(t *testing.T) {
	s, e, pool := rig(t, 10)
	ctx := context.Background()
	if err := s.Add(ctx, mintA, "AAA", ViaCoin); err != nil {
		t.Fatal(err)
	}
	// sent, nothing written yet; asking is open, with no question yet
	r, ok := s.Report(ctx, mintA, "AAA")
	if !ok || r.Researching || r.Ways != nil || r.Risks != nil || r.OpenQuestions != nil || r.Dive != nil || r.Asks == nil || len(r.Asks) != 0 {
		t.Fatalf("empty %+v %v", r, ok)
	}
	// a report with no risks or open questions, and two cases only
	s.forget(mintA)
	e.reportID = "rep-2"
	e.report = `{"report":{"id":"rep-2","run_id":"run-2","created_at":"2026-12-09T10:00:00Z","risks":[],"unknowns":null},"evidence":[]}`
	e.run = `{"run":{"report":{"scenarios":[{"name":"bear","probability":0.5,"implied_change_pct":-10},{"name":"bull","probability":0.5,"implied_change_pct":10}]}}}`
	r, _ = s.Report(ctx, mintA, "AAA")
	if r.Ways != nil || r.Risks != nil || r.OpenQuestions != nil || r.Dive == nil || r.Dive.Kept != nil || r.Dive.Claims != 0 {
		t.Fatalf("absent %+v dive %+v", r, r.Dive)
	}
	// cases without a move, or that do not add up, give no ways
	for _, scs := range []string{
		`[{"name":"bear","probability":0.2},{"name":"base","probability":0.5,"implied_change_pct":0},{"name":"bull","probability":0.3,"implied_change_pct":9}]`,
		`[{"name":"bear","probability":0.2,"implied_change_pct":-9},{"name":"base","probability":0.2,"implied_change_pct":0},{"name":"bull","probability":0.2,"implied_change_pct":9}]`,
		`[{"name":"bull","probability":0.2,"implied_change_pct":-9},{"name":"bull","probability":0.5,"implied_change_pct":0},{"name":"bull","probability":0.3,"implied_change_pct":9}]`,
	} {
		var x []scenario
		if err := json.Unmarshal([]byte(scs), &x); err != nil {
			t.Fatal(err)
		}
		if w := ways(x, "SOL", "AAA"); w != nil {
			t.Fatalf("ways from %s: %+v", scs, w)
		}
	}
	// the engine lost the coin: it is sent again when next brought
	s.forget(mintA)
	e.gone = true
	if _, ok := s.Report(ctx, mintA, "AAA"); ok {
		t.Fatal("report on a lost coin")
	}
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from mandate.research_subject where mint = $1`, mintA).Scan(&n)
	if n != 0 {
		t.Fatal("stale row kept")
	}
}

func TestHundred(t *testing.T) {
	for _, c := range [][]float64{{33.3333, 33.3333, 33.3334}, {16.7, 41.6, 41.7}, {0, 0, 100}} {
		got := hundred(c)
		if got[0]+got[1]+got[2] != 100 {
			t.Fatalf("%v -> %v", c, got)
		}
	}
}

// A visitor's share is asked only for a coin new to the engine; refused,
// the coin is not sent.
func TestAllow(t *testing.T) {
	s, e, _ := rig(t, 10)
	ctx := context.Background()
	asked := 0
	refuse := true
	s.cfg.Allow = func(context.Context) error {
		asked++
		if refuse {
			return errors.New("visitor's share used")
		}
		return nil
	}
	s.Bring(ctx, mintA, "aaa", ViaCoin)
	time.Sleep(200 * time.Millisecond)
	if _, _, ok, _ := s.Added(ctx, mintA); ok || asked != 1 || e.adds[mintA] != 0 {
		t.Fatalf("refused coin sent: asked %d adds %v", asked, e.adds)
	}
	refuse = false
	s.Bring(ctx, mintA, "aaa", ViaCoin)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, _, ok, _ := s.Added(ctx, mintA); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("allowed coin not sent")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// already in the engine: the share is not asked again
	s.Bring(ctx, mintA, "aaa", ViaCoin)
	if asked != 2 {
		t.Fatalf("asked %d", asked)
	}
}

func TestAsk(t *testing.T) {
	s, e, _ := rig(t, 10)
	ctx := context.Background()
	// a coin never sent goes on the engine's list for the question, with no deep dive
	if err := s.Ask(ctx, mintA, "Who holds it?", walletAsk); err != nil || len(e.asked) != 1 || e.asked[0] != "subj-1111 Who holds it?" {
		t.Fatalf("asked: %v %v", err, e.asked)
	}
	if e.adds[mintA] != 1 || e.researchs["item-1111"] != 0 {
		t.Fatalf("listed %d times, %d deep dives asked", e.adds[mintA], e.researchs["item-1111"])
	}
	// at today's cap a new coin cannot be asked about
	s2, e2, _ := rig(t, 0)
	if err := s2.Ask(ctx, mintB, "Who holds it?", walletAsk); !errors.Is(err, ErrCap) || len(e2.asked) != 0 {
		t.Fatalf("at the cap: %v %v", err, e2.asked)
	}
	e.askCode = http.StatusTooManyRequests
	var ref Refused
	if err := s.Ask(ctx, mintA, "Again?", walletAsk); !errors.As(err, &ref) || ref.Code != http.StatusTooManyRequests {
		t.Fatalf("refused: %v", err)
	}
	if r, ok := s.Report(ctx, mintA, "AAA"); !ok || r.Asks == nil || len(r.Asks) != 0 {
		t.Fatalf("asks read as an empty list: %+v %v", r.Asks, ok)
	}
}

// A made-up wallet for the questions.
var walletAsk = "WaLLetAsk" + strings.Repeat("A", 34)
