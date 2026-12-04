package collect

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/store"
)

// Synthetic addresses from scripts/address-pins.txt; recorded-shape answers
// written into a replay folder. No test touches the network.
const (
	wallet = "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	tok1   = "Tok1111111111111111111111111111111111111111"
	tok2   = "Tok2222222222222222222222222222222222222222"
)

func freshPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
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
	return pool
}

func recorded(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	put := func(path string, q url.Values, body string) {
		if err := os.WriteFile(filepath.Join(dir, cg.FixtureName(path, q)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("/api/v3/onchain/wallets/"+wallet+"/balances", url.Values{"networks": {"solana"}}, `{"data":{"attributes":{"balances":[
		{"address":"`+tok2+`","symbol":"TWO","name":"Two","token_type":"spl","value_usd":"5.5"},
		{"address":"native-sol","symbol":"SOL","name":"Solana","token_type":"native","value_usd":"900"},
		{"address":"`+tok1+`","symbol":"ONE","name":"One","token_type":"spl","value_usd":"100"}]}}}`)
	multi := []string{tok1, tok2, WrappedSOL}
	put("/api/v3/onchain/networks/solana/tokens/multi/"+strings.Join(sorted(multi), ","), url.Values{"include": {"top_pools"}}, `{"data":[
		{"attributes":{"address":"`+tok1+`","total_reserve_in_usd":"1000","fdv_usd":"20","market_cap_usd":"10"},
		 "relationships":{"top_pools":{"data":[{"id":"solana_poolOne"},{"id":"solana_poolTwo"}]}}},
		{"attributes":{"address":"`+WrappedSOL+`","total_reserve_in_usd":"999999"},"relationships":{"top_pools":{"data":[]}}},
		{"attributes":{"address":"`+tok2+`","total_reserve_in_usd":null},"relationships":{"top_pools":{"data":[]}}}]}`)
	put("/api/v3/onchain/networks/solana/pools/multi/poolOne,poolTwo", nil, `{"data":[
		{"id":"solana_poolOne","attributes":{"address":"poolOne","reserve_in_usd":"700"}},
		{"id":"solana_poolTwo","attributes":{"address":"poolTwo","reserve_in_usd":"300"}}]}`)
	for _, a := range multi {
		put("/api/v3/onchain/networks/solana/tokens/"+a+"/info", nil, `{"data":{"attributes":{"mint_authority":"no","freeze_authority":"no",
			"developer_holding_percentage":"1.5","holders":{"count":42,"distribution_percentage":{"top_10":"55"}}}}}`)
	}
	return dir
}

func sorted(s []string) []string {
	out := append([]string(nil), s...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func newCollector(pool *pgxpool.Pool, dir string, logs *bytes.Buffer) *Collector {
	st := store.New(pool)
	return &Collector{Pool: pool,
		CG:      cg.New(func() string { return "" }, dir, st),
		Private: cg.New(func() string { return "" }, dir, nil),
		Wallet:  func() string { return wallet },
		Now:     func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) },
		Logf:    log.New(logs, "", 0).Printf,
	}
}

func TestRunDayStoresEachReadingWithItsAnswer(t *testing.T) {
	pool := freshPool(t)
	ctx := context.Background()
	var logs bytes.Buffer
	c := newCollector(pool, recorded(t), &logs)
	s, err := c.RunDay(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 3 tokens; calls: wallet 1, tokens/multi 1, pools/multi 1, info 3.
	if s.Tokens != 3 || s.Calls != 6 {
		t.Fatalf("%+v", s)
	}
	// tok1: pool money, fdv ratio, 2 pools, 5 info; SOL: pool money + 5;
	// tok2: 5 info (no pool money given).
	if s.Readings != 9+6+5 {
		t.Fatalf("readings %d (%+v)", s.Readings, s)
	}
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from mandate.collect_reading r join mandate.response a on a.hash = r.response_hash
		where r.json_path <> ''`).Scan(&n); err != nil || n != s.Readings {
		t.Fatalf("readings with answers %d %v", n, err)
	}
	var v float64
	if err := pool.QueryRow(ctx, `select value from mandate.collect_reading where address = $1 and measure = 'pool_money' and pool = 'poolOne'`, tok1).Scan(&v); err != nil || v != 700 {
		t.Fatalf("pool money %v %v", v, err)
	}
	if err := pool.QueryRow(ctx, `select value from mandate.collect_reading where address = $1 and measure = 'top10_share'`, tok2).Scan(&v); err != nil || v != 0.55 {
		t.Fatalf("top-10 %v %v", v, err)
	}
	// The wallet is in no stored answer, no token row and no log line.
	if err := pool.QueryRow(ctx, `select count(*) from mandate.response where url like '%' || $1 || '%' or convert_from(body, 'UTF8') like '%' || $1 || '%'`, wallet).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the wallet is stored in %d answers (%v)", n, err)
	}
	if strings.Contains(logs.String(), wallet) {
		t.Fatal("the wallet is in the log")
	}
	var srcs []string
	if err := pool.QueryRow(ctx, `select sources from mandate.collect_token where address = $1`, WrappedSOL).Scan(&srcs); err != nil || fmt.Sprint(srcs) != "[demo_wallet]" {
		t.Fatalf("sources %v %v", srcs, err)
	}

	// Once a day.
	again, err := c.RunDay(ctx)
	if err != nil || again.Skipped == "" || again.Calls != 0 {
		t.Fatalf("second run %+v %v", again, err)
	}
}

func TestRunDayKeepsBudgetAndLargest(t *testing.T) {
	pool := freshPool(t)
	var logs bytes.Buffer
	c := newCollector(pool, recorded(t), &logs)
	c.MaxTokens = 2
	c.Budget = 3
	s, err := c.RunDay(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.Tokens != 2 || s.Calls != 3 || !strings.Contains(s.Note, "used") {
		t.Fatalf("%+v", s)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `select count(*) from mandate.collect_token where address = $1`, tok2).Scan(&n); err != nil || n != 0 {
		t.Fatal("the smallest holding was listed")
	}
}

func TestRunDayNoWallet(t *testing.T) {
	pool := freshPool(t)
	var logs bytes.Buffer
	c := newCollector(pool, recorded(t), &logs)
	c.Wallet = func() string { return "" }
	s, err := c.RunDay(context.Background())
	if err != nil || s.Tokens != 0 || !strings.Contains(s.Note, "no demo wallet") {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestParseBalancesLargestFirst(t *testing.T) {
	toks, err := ParseBalances([]byte(`{"data":{"attributes":{"balances":[{"address":"a","value_usd":"1"},{"address":"b","token_type":"native","value_usd":"3"}]}}}`))
	if err != nil || len(toks) != 2 || toks[0].address != WrappedSOL {
		t.Fatalf("%+v %v", toks, err)
	}
}

func TestNotesTokensComeFirst(t *testing.T) {
	pool := freshPool(t)
	var logs bytes.Buffer
	c := newCollector(pool, recorded(t), &logs)
	c.NoteTokens = func(ctx context.Context) ([]string, error) { return []string{tok2}, nil }
	c.Budget = 4 // wallet 1, tokens/multi 1, pools/multi 1, then one token's info: the note's
	s, err := c.RunDay(context.Background())
	if err != nil || s.Tokens != 3 || s.Calls != 4 {
		t.Fatalf("%+v %v", s, err)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `select count(*) from mandate.collect_reading where address = $1 and measure = 'top10_share'`, tok2).Scan(&n); err != nil || n != 1 {
		t.Fatal("the note's token was not read first", n, err)
	}
	if err := pool.QueryRow(context.Background(), `select count(*) from mandate.collect_reading where address = $1 and measure = 'top10_share'`, tok1).Scan(&n); err != nil || n != 0 {
		t.Fatal("a wallet token was read before the note's", n, err)
	}
	var srcs []string
	if err := pool.QueryRow(context.Background(), `select sources from mandate.collect_token where address = $1`, tok2).Scan(&srcs); err != nil || fmt.Sprint(srcs) != "[note demo_wallet]" {
		t.Fatalf("sources %v %v", srcs, err)
	}
	c.StartHour = 13
	if c.Due() {
		t.Fatal("the run starts from 13:00 UTC; the clock says 12:00")
	}
}
