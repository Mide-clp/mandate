// Package snapshot is the no-keys snapshot (PLAN-v3 1f, Fri 11): what the
// Record, Home, the coin pages, broken conditions and Activity need to show
// Mandate's own notes on a copy that has no keys of its own.
//
// Export (mandate snapshot export <dir>) reads the running database and
// writes a directory, committed at core/internal/snapshot/data:
//
//	snapshot.json        the format, the day it was taken, counts, the rows
//	                     of each table (a fixed list of columns per table)
//	                     and the stored CoinGecko answers' details
//	answers/<hash>.json  each answer's body, as stored
//
// It holds the analyst notes with their conditions, readings, facts, 7-day
// results and fingerprints (signature, slot, time), the CoinGecko answers
// those facts and results open, the watch set and its rule, the batches'
// counts, and the demo wallet as the sample wallet (Snapshot.Wallet: its
// latest Holdings read, each holding's coin, amount, value and note, its
// short form and the read time). It never holds a wallet or Squads address,
// a wallet hash, other wallets' holdings, sessions, teams, members, keys or
// an RPC URL: notes written for any wallet but the demo wallet are left
// out, the batches' wallet counts and notes are blanked, Solana replies are
// never exported, and any address in an answer that is not a coin's mint is
// replaced by redacted-N before writing (as make record does).
//
// Load puts a snapshot into an empty database, marked snapshot = true and
// recorded in mandate.snapshot with the day it was taken. Unload removes it
// again. Nothing else writes these rows.
//
// A snapshot with a sample wallet is loaded with it (mandate.snapshot's
// sample_wallet), and a keyless copy serves it as the sample wallet
// (internal/holdings): GET /api/wallets/sample, /wallet/sample, Home's
// "a sample wallet" and /holdings, labelled with the snapshot's line,
// read-only and never refreshed. With none, a snapshot copy has no sample
// wallet, and those links stay hidden.
package snapshot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/notes"
)

// Format is the snapshot format this code writes and reads.
const Format = 1

// Snapshot is one export.
type Snapshot struct {
	Format  int    `json:"format"`
	TakenOn string `json:"taken_on"` // 2026-12-11, UTC
	About   string `json:"about"`
	// Synthetic: made from made-up test data, never from a copy's notes.
	// A copy loads it only when asked (MANDATE_SNAPSHOT=on).
	Synthetic bool   `json:"synthetic,omitempty"`
	Counts    Counts `json:"counts"`
	Tables    Tables `json:"tables"`
	// Answers are the stored CoinGecko answers the facts and results open;
	// each body is answers/<hash>.json beside snapshot.json.
	Answers []Answer `json:"answers"`
	// Wallet is the demo wallet as the sample wallet: its short form and
	// latest holdings, never its address or wallet hash. Nil: none.
	Wallet *SampleWallet `json:"sample_wallet,omitempty"`
}

// SampleWallet is the demo wallet's latest Holdings read as a snapshot
// carries it.
type SampleWallet struct {
	Short  string    `json:"short"` // the short form only, 7Dxp…hTZK
	ReadAt time.Time `json:"read_at"`
	// More is how many more holdings CoinGecko could price beyond these.
	More     int             `json:"more,omitempty"`
	Holdings []SampleHolding `json:"holdings"`
}

// SampleHolding is one of the sample wallet's holdings.
type SampleHolding struct {
	Rank     int      `json:"rank"`
	Mint     string   `json:"mint"`
	Symbol   string   `json:"symbol"`
	Amount   *float64 `json:"amount"`
	ValueUSD *float64 `json:"value_usd"`
	Judged   bool     `json:"judged"`
	WhyNot   string   `json:"why_not,omitempty"`
	// NoteID is the snapshot's latest note on the coin (its page is
	// /coin/{mint}); nil when it has none.
	NoteID *int64 `json:"note_id"`
}

// Counts say what a snapshot holds.
type Counts struct {
	Notes      int `json:"notes"`
	Conditions int `json:"conditions"`
	Readings   int `json:"readings"`
	Results    int `json:"results_7_days"`
	Facts      int `json:"facts"`
	Answers    int `json:"answers"`
	Coins      int `json:"watch_set_coins"`
}

// Tables are each table's rows as JSON objects, in a fixed order.
type Tables struct {
	Watchset        []json.RawMessage `json:"watchset"`
	WatchsetCoin    []json.RawMessage `json:"watchset_coin"`
	WatchsetDropped []json.RawMessage `json:"watchset_dropped"`
	WatchsetBatch   []json.RawMessage `json:"watchset_batch"`
	Facts           []json.RawMessage `json:"analyst_fact"`
	Notes           []json.RawMessage `json:"analyst_note"`
	Conditions      []json.RawMessage `json:"analyst_condition"`
	Readings        []json.RawMessage `json:"analyst_reading"`
	Results         []json.RawMessage `json:"analyst_grade"`
}

// Answer is a stored CoinGecko answer. Body travels in answers/<hash>.json
// (and inside a dump); Redacted counts the addresses replaced in it, so its
// body no longer hashes to Hash when Redacted > 0.
type Answer struct {
	Hash      string    `json:"hash"`
	Source    string    `json:"source"`
	URL       string    `json:"url"`
	Endpoint  string    `json:"endpoint"`
	Status    int       `json:"status"`
	FetchedAt time.Time `json:"fetched_at"`
	Bytes     int       `json:"bytes"`
	Recorded  bool      `json:"recorded"`
	Pruned    bool      `json:"pruned,omitempty"`
	Redacted  int       `json:"redacted,omitempty"`
	Body      []byte    `json:"body,omitempty"`
}

// table is one exported table: its name, the columns kept (never more:
// a new column is not exported until it is added here) and the select that
// reads them, in a stable order.
type table struct {
	name     string
	cols     string
	identity bool // the table's id is an identity column
	marked   bool // the table has its own snapshot column
	sel      string
}

// The notes exported: written and ready, not a snapshot themselves, and
// never one written for a wallet (its coin may be a holding), except the
// sample wallet's (walletHash, a hex digest, or "" for none).
func exportedNotesFor(walletHash string) string {
	q := `select id from mandate.analyst_note where status = 'ready' and written_at is not null and not snapshot and (wallet_hash = ''`
	if hexDigest.MatchString(walletHash) {
		q += ` or wallet_hash = '` + walletHash + `'`
	}
	return q + `)`
}

var hexDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// exportable says a stored answer may be published: CoinGecko's, and never
// a wallet's balances.
const exportable = `r.source = 'coingecko' and r.endpoint not like '%wallets%' and r.url not like '%/wallets/%'`

var tables = tablesFor("")

// tablesFor are the exported tables, with the sample wallet's notes when
// walletHash is set.
func tablesFor(walletHash string) []table {
	exportedNotes := exportedNotesFor(walletHash)
	return []table{
		{name: "watchset", marked: true,
			cols: "frozen_at, rule, drop_rule, mint_source, markets_url, markets_hash, list_hash, category_hashes",
			sel:  `select frozen_at, rule, drop_rule, mint_source, markets_url, markets_hash, list_hash, category_hashes from mandate.watchset where not snapshot`},
		{name: "watchset_coin", marked: true,
			cols: "rank, coin_id, symbol, name, mint, market_cap_usd, market_cap_rank, price_usd, frozen_at, response_hash, pool_usd",
			sel:  `select rank, coin_id, symbol, name, mint, market_cap_usd, market_cap_rank, price_usd, frozen_at, response_hash, pool_usd from mandate.watchset_coin where not snapshot order by rank`},
		{name: "watchset_dropped", marked: true,
			cols: "position, coin_id, symbol, name, market_cap_usd, reason",
			sel:  `select position, coin_id, symbol, name, market_cap_usd, reason from mandate.watchset_dropped where not snapshot order by position`},
		// the wallet's notes and the batch's problems (which may name it) are blanked
		{name: "watchset_batch", marked: true,
			cols: "day, started_at, finished_at, ranks, started, skipped, failed, wallet_notes, note",
			sel:  `select day, started_at, finished_at, ranks, started, skipped, failed, 0 as wallet_notes, '' as note from mandate.watchset_batch where not snapshot order by day`},
		// a fact read from a Solana reply (whose stored address is the RPC URL) keeps its value but not its answer
		{name: "analyst_fact", identity: true, marked: true,
			cols: "id, mint, measure, name, label, value, text_value, unit, display, as_of, source, response_hash, json_path, formula, worked, created_at",
			sel: `select f.id, f.mint, f.measure, f.name, f.label, f.value, f.text_value, f.unit, f.display, f.as_of, f.source,
			(select r.hash from mandate.response r where r.hash = f.response_hash and ` + exportable + `) as response_hash,
			f.json_path, f.formula, f.worked, f.created_at
		from mandate.analyst_fact f where f.id in (
			select unnest(fact_ids) from mandate.analyst_note where id in (` + exportedNotes + `)
			union select unnest(c.fact_ids) from mandate.analyst_condition c where c.note_id in (` + exportedNotes + `)
			union select r.fact_id from mandate.analyst_reading r join mandate.analyst_condition c on c.id = r.condition_id
				where c.note_id in (` + exportedNotes + `) and r.fact_id is not null)
		order by f.id`},
		{name: "analyst_note", identity: true, marked: true,
			cols: "id, mint, symbol, name, coin_id, status, fact_ids, case_for, case_against, text, call, verdict, number_check, model, canonical, sha256, created_at, written_at, fingerprint_state, fingerprint_memo, fingerprint_signature, fingerprint_slot, fingerprinted_at",
			sel: `select id, mint, symbol, name, coin_id, status, fact_ids, case_for, case_against, text, call, verdict, number_check, model,
			canonical, sha256, created_at, written_at, fingerprint_state, fingerprint_memo, fingerprint_signature, fingerprint_slot, fingerprinted_at
		from mandate.analyst_note where id in (` + exportedNotes + `) order by id`},
		{name: "analyst_condition", identity: true,
			cols: "id, note_id, n, measure, op, limit_value, limit_text, unit, sentence, why, fact_ids",
			sel: `select id, note_id, n, measure, op, limit_value, limit_text, unit, sentence, why, fact_ids
		from mandate.analyst_condition where note_id in (` + exportedNotes + `) order by id`},
		{name: "analyst_reading", identity: true,
			cols: "id, condition_id, fact_id, value, text_value, state, why, read_at",
			sel: `select r.id, r.condition_id, r.fact_id, r.value, r.text_value, r.state, r.why, r.read_at
		from mandate.analyst_reading r join mandate.analyst_condition c on c.id = r.condition_id
		where c.note_id in (` + exportedNotes + `) order by r.id`},
		{name: "analyst_grade",
			cols: "note_id, horizon_days, target_at, benchmark, said, came, is_right, gap_points, token_start_usd, bench_start_usd, token_usd, token_at, token_response_hash, token_json_path, bench_usd, bench_at, bench_response_hash, bench_json_path, graded_at, source, token_then_usd, token_then_at, token_then_json_path, bench_then_usd, bench_then_at, bench_then_json_path",
			sel: `select note_id, horizon_days, target_at, benchmark, said, came, is_right, gap_points, token_start_usd, bench_start_usd, token_usd, token_at,
			token_response_hash, token_json_path, bench_usd, bench_at, bench_response_hash, bench_json_path, graded_at, source,
			token_then_usd, token_then_at, token_then_json_path, bench_then_usd, bench_then_at, bench_then_json_path
		from mandate.analyst_grade where note_id in (` + exportedNotes + `) order by note_id`},
	}
}

func (t *Tables) rows(name string) *[]json.RawMessage {
	switch name {
	case "watchset":
		return &t.Watchset
	case "watchset_coin":
		return &t.WatchsetCoin
	case "watchset_dropped":
		return &t.WatchsetDropped
	case "watchset_batch":
		return &t.WatchsetBatch
	case "analyst_fact":
		return &t.Facts
	case "analyst_note":
		return &t.Notes
	case "analyst_condition":
		return &t.Conditions
	case "analyst_reading":
		return &t.Readings
	case "analyst_grade":
		return &t.Results
	}
	panic("snapshot: no table " + name)
}

// About is the snapshot's own sentence.
func About(takenOn time.Time, synthetic bool) string {
	if synthetic {
		return "A made-up snapshot for testing, taken " + takenOn.UTC().Format("2 Jan 2006") + "."
	}
	return "A snapshot of Mandate's own copy, taken " + takenOn.UTC().Format("2 Jan 2006") + "."
}

// NoKeys follows About on every page that shows a snapshot.
const NoKeys = "This copy has no keys, so it writes no notes of its own."

// Dump reads a snapshot from the database: this copy's own notes (never
// snapshot rows), taken on takenOn. Bodies are as stored; Write redacts.
func Dump(ctx context.Context, pool *pgxpool.Pool, takenOn time.Time) (*Snapshot, error) {
	return DumpWith(ctx, pool, takenOn, "")
}

// DumpWith is Dump with the demo wallet (its full address, never written)
// as the sample wallet: its latest Holdings read and the notes written for
// it. "" or a wallet never read: no sample wallet.
func DumpWith(ctx context.Context, pool *pgxpool.Pool, takenOn time.Time, demoWallet string) (*Snapshot, error) {
	wh := ""
	if demoWallet = strings.TrimSpace(demoWallet); demoWallet != "" {
		wh = notes.WalletHash(demoWallet)
	}
	day := takenOn.UTC().Truncate(24 * time.Hour)
	s := &Snapshot{Format: Format, TakenOn: day.Format("2006-01-02"), About: About(day, false)}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.Background())
	// timestamps in the rows are written in UTC, whatever the server's zone
	if _, err := tx.Exec(ctx, `set local timezone to 'UTC'`); err != nil {
		return nil, err
	}
	for _, t := range tablesFor(wh) {
		var raw []byte
		if err := tx.QueryRow(ctx, `select coalesce(jsonb_agg(to_jsonb(x)), '[]'::jsonb)::text from (`+t.sel+`) x`).Scan(&raw); err != nil {
			return nil, fmt.Errorf("%s: %w", t.name, err)
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, fmt.Errorf("%s: %w", t.name, err)
		}
		*s.Tables.rows(t.name) = rows
	}
	if len(s.Tables.Notes) == 0 {
		return nil, errors.New("this copy has no notes of its own to export")
	}
	// the answers the exported facts and results open
	q, err := tx.Query(ctx, `select r.hash, r.source, r.url, r.endpoint, r.status, r.fetched_at, r.bytes, r.recorded, r.body
		from mandate.response r where `+exportable+` and r.hash in (
			select f.response_hash from mandate.analyst_fact f where f.id = any($1)
			union select g.token_response_hash from mandate.analyst_grade g where g.note_id = any($2)
			union select g.bench_response_hash from mandate.analyst_grade g where g.note_id = any($2))
		order by r.hash`, ids(s.Tables.Facts, "id"), ids(s.Tables.Notes, "id"))
	if err != nil {
		return nil, err
	}
	s.Answers, err = pgx.CollectRows(q, func(r pgx.CollectableRow) (Answer, error) {
		var a Answer
		err := r.Scan(&a.Hash, &a.Source, &a.URL, &a.Endpoint, &a.Status, &a.FetchedAt, &a.Bytes, &a.Recorded, &a.Body)
		a.FetchedAt = a.FetchedAt.UTC()
		a.Pruned = a.Body == nil
		return a, err
	})
	if err != nil {
		return nil, err
	}
	// every 7-day result names its two answers; one that cannot be published stops the export
	have := map[string]bool{}
	for _, a := range s.Answers {
		have[a.Hash] = true
	}
	for _, g := range s.Tables.Results {
		var x struct {
			NoteID int64  `json:"note_id"`
			Token  string `json:"token_response_hash"`
			Bench  string `json:"bench_response_hash"`
		}
		if err := json.Unmarshal(g, &x); err != nil {
			return nil, err
		}
		if !have[x.Token] || !have[x.Bench] {
			return nil, fmt.Errorf("the 7-day result of note %d opens an answer that cannot be published", x.NoteID)
		}
	}
	if wh != "" {
		if s.Wallet, err = dumpWallet(ctx, tx, wh, notes.ShortAddress(demoWallet), s.Tables.Notes); err != nil {
			return nil, fmt.Errorf("the sample wallet: %w", err)
		}
	}
	s.count()
	return s, tx.Commit(ctx)
}

// dumpWallet reads a wallet's latest holdings read: each holding's coin,
// value, amount (its value over the price it was valued at, the price fact
// its value fact names) and the latest exported note on the coin. Nil when
// the wallet was never read.
func dumpWallet(ctx context.Context, tx pgx.Tx, walletHash, short string, noteRows []json.RawMessage) (*SampleWallet, error) {
	rows, err := tx.Query(ctx, `with last as (select read_at from mandate.analyst_holding where wallet_hash = $1 order by read_at desc limit 1)
		select h.rank, h.mint, h.symbol, h.value_usd::float8, h.judged, h.why_not, h.more, h.read_at,
			(select (h.value_usd / nullif(pf.value, 0))::float8 from mandate.analyst_fact vf
				join mandate.analyst_fact pf on pf.id = (substring(vf.formula from '\(fact ([0-9]+)\)'))::bigint
				where vf.id = h.value_fact_id) as amount
		from mandate.analyst_holding h join last on h.read_at = last.read_at
		where h.wallet_hash = $1 order by h.rank`, walletHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	latest := map[string]struct {
		id int64
		at string
	}{}
	for _, r := range noteRows {
		var x struct {
			ID        int64  `json:"id"`
			Mint      string `json:"mint"`
			WrittenAt string `json:"written_at"`
		}
		if json.Unmarshal(r, &x) == nil && (latest[x.Mint].id == 0 || x.WrittenAt > latest[x.Mint].at) {
			latest[x.Mint] = struct {
				id int64
				at string
			}{x.ID, x.WrittenAt}
		}
	}
	w := &SampleWallet{Short: short, Holdings: []SampleHolding{}}
	for rows.Next() {
		var h SampleHolding
		var at time.Time
		if err := rows.Scan(&h.Rank, &h.Mint, &h.Symbol, &h.ValueUSD, &h.Judged, &h.WhyNot, &w.More, &at, &h.Amount); err != nil {
			return nil, err
		}
		w.ReadAt = at.UTC()
		if n, ok := latest[h.Mint]; ok && h.Judged {
			id := n.id
			h.NoteID = &id
		}
		w.Holdings = append(w.Holdings, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(w.Holdings) == 0 {
		return nil, nil
	}
	return w, nil
}

func (s *Snapshot) count() {
	t := s.Tables
	s.Counts = Counts{Notes: len(t.Notes), Conditions: len(t.Conditions), Readings: len(t.Readings), Results: len(t.Results),
		Facts: len(t.Facts), Answers: len(s.Answers), Coins: len(t.WatchsetCoin)}
}

// ids is the integer field of each row, sorted.
func ids(rows []json.RawMessage, field string) []int64 {
	var out []int64
	for _, r := range rows {
		var m map[string]json.RawMessage
		if json.Unmarshal(r, &m) != nil {
			continue
		}
		var n int64
		if json.Unmarshal(m[field], &n) == nil {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// strs is the string field of each row (non-empty), as a set.
func strs(rows []json.RawMessage, field string) map[string]bool {
	out := map[string]bool{}
	for _, r := range rows {
		var m map[string]json.RawMessage
		if json.Unmarshal(r, &m) != nil {
			continue
		}
		var v string
		if json.Unmarshal(m[field], &v) == nil && v != "" {
			out[v] = true
		}
	}
	return out
}
