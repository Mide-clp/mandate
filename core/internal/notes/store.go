package notes

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound means there is no such note.
var ErrNotFound = errors.New("no such note")

// DB is the notes' own tables.
type DB struct{ Pool *pgxpool.Pool }

func nzs(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// AddFact stores one figure of a note and returns it with its id.
func (d DB) AddFact(ctx context.Context, mint string, f Fact) (Fact, error) {
	if f.Source == "" {
		f.Source = "coingecko"
	}
	err := d.Pool.QueryRow(ctx, `insert into mandate.analyst_fact (mint, measure, name, label, value, text_value, unit, display, as_of,
		source, response_hash, json_path, formula) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) returning id`,
		mint, f.Measure, f.Name, f.Label, f.Value, f.Text, f.Unit, f.Display, f.AsOf.UTC(), f.Source, nzs(f.ResponseHash),
		nzs(f.JSONPath), nzs(f.Formula)).Scan(&f.ID)
	return f, err
}

// Facts loads facts by id.
func (d DB) Facts(ctx context.Context, ids []int64) (map[int64]Fact, error) {
	rows, err := d.Pool.Query(ctx, `select id, measure, name, label, value::float8, text_value, unit, display, as_of, source,
		coalesce(response_hash, ''), coalesce(json_path, ''), coalesce(formula, '') from mandate.analyst_fact where id = any($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Fact{}
	for rows.Next() {
		var f Fact
		if err := rows.Scan(&f.ID, &f.Measure, &f.Name, &f.Label, &f.Value, &f.Text, &f.Unit, &f.Display, &f.AsOf, &f.Source,
			&f.ResponseHash, &f.JSONPath, &f.Formula); err != nil {
			return nil, err
		}
		f.AsOf = f.AsOf.UTC()
		out[f.ID] = f
	}
	return out, rows.Err()
}

// Note is one note row.
type Note struct {
	ID          int64           `json:"id"`
	Token       Token           `json:"token"`
	WalletHash  string          `json:"-"`
	WalletShort string          `json:"-"`
	Status      string          `json:"status"`
	Attempts    int             `json:"-"`
	FactIDs     []int64         `json:"fact_ids"`
	CaseFor     string          `json:"-"`
	CaseAgainst string          `json:"-"`
	Text        string          `json:"text"`
	Call        json.RawMessage `json:"-"`
	Verdict     string          `json:"verdict"`
	Error       string          `json:"-"`
	Model       string          `json:"model"`
	CostUSD     float64         `json:"cost_usd"`
	Canonical   *string         `json:"-"`
	SHA256      *string         `json:"sha256"`
	CreatedAt   time.Time       `json:"created_at"`
	WrittenAt   *time.Time      `json:"written_at"`
	FPState     string          `json:"-"`
	FPMemo      *string         `json:"-"`
	FPSignature *string         `json:"-"`
	FPLastValid *int64          `json:"-"`
	FPSlot      *int64          `json:"-"`
	FPAt        *time.Time      `json:"-"`
	FPError     string          `json:"-"`
}

const noteCols = `id, mint, symbol, name, coin_id, wallet_hash, wallet_short, status, attempts, fact_ids, case_for, case_against, text,
	call, verdict, error, model, cost_usd::float8, canonical, sha256, created_at, written_at, fingerprint_state, fingerprint_memo,
	fingerprint_signature, fingerprint_last_valid, fingerprint_slot, fingerprinted_at, fingerprint_error`

func scanNote(r pgx.Row) (Note, error) {
	var n Note
	err := r.Scan(&n.ID, &n.Token.Mint, &n.Token.Symbol, &n.Token.Name, &n.Token.CoinID, &n.WalletHash, &n.WalletShort, &n.Status,
		&n.Attempts, &n.FactIDs, &n.CaseFor, &n.CaseAgainst, &n.Text, &n.Call, &n.Verdict, &n.Error, &n.Model, &n.CostUSD,
		&n.Canonical, &n.SHA256, &n.CreatedAt, &n.WrittenAt, &n.FPState, &n.FPMemo, &n.FPSignature, &n.FPLastValid, &n.FPSlot,
		&n.FPAt, &n.FPError)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

// Note loads one note.
func (d DB) Note(ctx context.Context, id int64) (Note, error) {
	return scanNote(d.Pool.QueryRow(ctx, `select `+noteCols+` from mandate.analyst_note where id = $1`, id))
}

// providerRefusal matches a writer error where the AI provider turned the
// request away for a reason another try will not fix (a key or billing
// problem), as opposed to a slow or busy provider.
// Refused says whether a writer error is the AI provider turning the
// request away (those notes get one retry the same day).
func Refused(errText string) bool { return providerRefusal.MatchString(errText) }

var providerRefusal = regexp.MustCompile(`(?i)(google|gemini|provider)[^0-9]{0,12}(401|403)|billing account|API key not valid|PERMISSION_DENIED`)

// ProviderRefused says whether the last two notes to finish since `since`
// both failed because the AI provider refused them, and gives the first
// line of the newer error.
func (d DB) ProviderRefused(ctx context.Context, since time.Time) (string, bool, error) {
	rows, err := d.Pool.Query(ctx, `select status, coalesce(error, '') from mandate.analyst_note
		where status in ('ready', 'failed') and coalesce(written_at, claimed_at, created_at) >= $1
		order by id desc limit 2`, since)
	if err != nil {
		return "", false, err
	}
	defer rows.Close()
	n, first := 0, ""
	for rows.Next() {
		var st, e string
		if err := rows.Scan(&st, &e); err != nil {
			return "", false, err
		}
		if st != "failed" || !providerRefusal.MatchString(e) {
			return "", false, nil
		}
		if n == 0 {
			first = e
		}
		n++
	}
	if err := rows.Err(); err != nil || n < 2 {
		return "", false, err
	}
	return first, true, nil
}

// Current is a token's newest ready note written since `since`, else its
// note being written, else ErrNotFound.
func (d DB) Current(ctx context.Context, mint string, since time.Time) (Note, error) {
	n, err := scanNote(d.Pool.QueryRow(ctx, `select `+noteCols+` from mandate.analyst_note where mint = $1 and status = 'ready'
		and written_at >= $2 order by written_at desc limit 1`, mint, since))
	if !errors.Is(err, ErrNotFound) {
		return n, err
	}
	return scanNote(d.Pool.QueryRow(ctx, `select `+noteCols+` from mandate.analyst_note where mint = $1 and status = 'writing' limit 1`, mint))
}

// Past are a token's ready notes, newest first.
func (d DB) Past(ctx context.Context, mint string, limit int) ([]Note, error) {
	rows, err := d.Pool.Query(ctx, `select `+noteCols+` from mandate.analyst_note where mint = $1 and status = 'ready'
		order by written_at desc limit $2`, mint, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Note
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Queue makes a note to be written. ok is false when one is already being
// written for the token.
func (d DB) Queue(ctx context.Context, t Token, walletHash, walletShort string, factIDs []int64) (int64, bool, error) {
	var id int64
	if factIDs == nil { // a note that starts with no stored fact yet
		factIDs = []int64{}
	}
	err := d.Pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, name, coin_id, wallet_hash, wallet_short, fact_ids)
		values ($1,$2,$3,$4,$5,$6,$7) on conflict (mint) where status = 'writing' do nothing returning id`,
		t.Mint, t.Symbol, t.Name, t.CoinID, walletHash, walletShort, factIDs).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// StaleAfter is how long a claimed note waits before another claim may take it.
const StaleAfter = 10 * time.Minute

// MaxAttempts is how many claims a note gets before it is failed.
const MaxAttempts = 3

// Claim takes the oldest note waiting to be written.
func (d DB) Claim(ctx context.Context, now time.Time) (Note, error) {
	if _, err := d.Pool.Exec(ctx, `update mandate.analyst_note set status = 'failed', error = 'No reply after three tries.'
		where status = 'writing' and attempts >= $1 and claimed_at < $2`, MaxAttempts, now.Add(-StaleAfter)); err != nil {
		return Note{}, err
	}
	return scanNote(d.Pool.QueryRow(ctx, `update mandate.analyst_note set claimed_at = $1, attempts = attempts + 1
		where id = (select id from mandate.analyst_note where status = 'writing' and attempts < $2
			and (claimed_at is null or claimed_at < $3) order by created_at limit 1 for update skip locked)
		returning `+noteCols, now, MaxAttempts, now.Add(-StaleAfter)))
}

// StuckAfter is how long a note may sit waiting for its words, from the
// moment it was asked for, before it is failed. Writing takes a minute or
// two; a note this old has nobody working on it.
const StuckAfter = 20 * time.Minute

// stuckErr is the reason on a note failed by FailStuck. Such a note gets the
// same one retry a refused note gets (RefusedToday).
const stuckErr = "No reply in 20 minutes."

// FailStuck fails every note that has waited longer than StuckAfter and says
// how many, so the coin is free for a new note and the retry may take it.
func (d DB) FailStuck(ctx context.Context, now time.Time) (int64, error) {
	tag, err := d.Pool.Exec(ctx, `update mandate.analyst_note set status = 'failed', error = $2
		where status = 'writing' and created_at < $1`, now.Add(-StuckAfter), stuckErr)
	return tag.RowsAffected(), err
}

// Fail ends a note without words.
func (d DB) Fail(ctx context.Context, id int64, status, why string, refused any, model string) error {
	var rj []byte
	if refused != nil {
		rj, _ = json.Marshal(refused)
	}
	_, err := d.Pool.Exec(ctx, `update mandate.analyst_note set status = $2, error = $3, refused = $4, model = case when $5 = '' then model else $5 end
		where id = $1 and status = 'writing'`, id, status, why, rj, model)
	return err
}

// StoredCondition is a condition with its reading, as stored.
type StoredCondition struct {
	Condition
	N        int
	Unit     string
	Sentence string
	FactID   *int64
	Value    *float64
	Text     *string
	State    string
	StateWhy string
}

// Finish stores a passed note: its conditions and their first readings,
// its words, call, canonical JSON and SHA-256, all at once.
func (d DB) Finish(ctx context.Context, id int64, caseFor, caseAgainst, text, verdict string, call any, check any,
	conds []StoredCondition, model string, canonical []byte, sha string, at time.Time) error {
	callJSON, _ := json.Marshal(call)
	checkJSON, _ := json.Marshal(check)
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update mandate.analyst_note set status = 'ready', case_for = $2, case_against = $3, text = $4,
			verdict = $5, call = $6, number_check = $7, model = $8, canonical = $9, sha256 = $10, written_at = $11, error = ''
			where id = $1 and status = 'writing'`, id, caseFor, caseAgainst, text, verdict, callJSON, checkJSON, model, string(canonical), sha, at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		for _, c := range conds {
			ids := c.FactIDs
			if ids == nil {
				ids = []int64{}
			}
			var cid int64
			if err := tx.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, limit_text, unit,
				sentence, why, fact_ids) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) returning id`,
				id, c.N, c.Measure, c.Op, c.Limit, nzs(c.LimitText), c.Unit, c.Sentence, c.Why, ids).Scan(&cid); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into mandate.analyst_reading (condition_id, fact_id, value, text_value, state, why, read_at)
				values ($1,$2,$3,$4,$5,$6,$7)`, cid, c.FactID, c.Value, c.Text, c.State, c.StateWhy, at); err != nil {
				return err
			}
		}
		return nil
	})
}

// ConditionView is a condition with its latest reading and when its state
// last changed.
type ConditionView struct {
	ID        int64      `json:"id"`
	N         int        `json:"n"`
	Measure   string     `json:"measure"`
	Sentence  string     `json:"sentence"`
	Op        string     `json:"op"`
	Limit     *float64   `json:"limit"`
	LimitText *string    `json:"limit_text,omitempty"`
	Unit      string     `json:"unit"`
	Why       string     `json:"why"`
	FactIDs   []int64    `json:"fact_ids"`
	ReadFact  *int64     `json:"last_read_fact_id"`
	Value     *float64   `json:"last_read_value"`
	Text      *string    `json:"last_read_text,omitempty"`
	ReadAt    *time.Time `json:"last_read_at"`
	State     string     `json:"state"`
	StateWhy  string     `json:"state_why,omitempty"`
	Changed   *time.Time `json:"changed_at"`
}

// Conditions loads a note's conditions with their latest readings.
func (d DB) Conditions(ctx context.Context, noteID int64) ([]ConditionView, error) {
	rows, err := d.Pool.Query(ctx, `select c.id, c.n, c.measure, c.sentence, c.op, c.limit_value::float8, c.limit_text, c.unit, c.why, c.fact_ids,
		r.fact_id, r.value::float8, r.text_value, r.read_at, coalesce(r.state, 'unknown'), coalesce(r.why, ''),
		(select min(x.read_at) from mandate.analyst_reading x where x.condition_id = c.id and x.state = r.state
			and x.read_at > coalesce((select max(y.read_at) from mandate.analyst_reading y where y.condition_id = c.id and y.state <> r.state), '-infinity'))
		from mandate.analyst_condition c
		left join lateral (select * from mandate.analyst_reading z where z.condition_id = c.id order by z.read_at desc, z.id desc limit 1) r on true
		where c.note_id = $1 order by c.n`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConditionView
	for rows.Next() {
		var v ConditionView
		if err := rows.Scan(&v.ID, &v.N, &v.Measure, &v.Sentence, &v.Op, &v.Limit, &v.LimitText, &v.Unit, &v.Why, &v.FactIDs,
			&v.ReadFact, &v.Value, &v.Text, &v.ReadAt, &v.State, &v.StateWhy, &v.Changed); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// AddCost records an AI cost of a note.
func (d DB) AddCost(ctx context.Context, noteID *int64, role, model string, tin, tout int, usd float64) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into mandate.analyst_cost (note_id, role, model, tokens_in, tokens_out, usd) values ($1,$2,$3,$4,$5,$6)`,
			noteID, role, model, tin, tout, usd); err != nil {
			return err
		}
		if noteID != nil {
			_, err := tx.Exec(ctx, `update mandate.analyst_note set cost_usd = cost_usd + $2 where id = $1`, *noteID, usd)
			return err
		}
		return nil
	})
}

// SpentToday is the notes' AI spend since 00:00 UTC.
func (d DB) SpentToday(ctx context.Context, now time.Time) (float64, error) {
	var v float64
	day := now.UTC().Truncate(24 * time.Hour)
	err := d.Pool.QueryRow(ctx, `select coalesce(sum(usd), 0)::float8 from mandate.analyst_cost where at >= $1`, day).Scan(&v)
	return v, err
}

// WrittenToday counts the notes queued since 00:00 UTC.
func (d DB) WrittenToday(ctx context.Context, now time.Time) (int, error) {
	var n int
	err := d.Pool.QueryRow(ctx, `select count(*) from mandate.analyst_note where created_at >= $1 and status <> 'failed'`,
		now.UTC().Truncate(24*time.Hour)).Scan(&n)
	return n, err
}

// FailedToday is how many of a coin's notes failed today (UTC).
func (d DB) FailedToday(ctx context.Context, mint string, now time.Time) (int, error) {
	var n int
	err := d.Pool.QueryRow(ctx, `select count(*) from mandate.analyst_note where mint = $1 and created_at >= $2 and status = 'failed'`,
		mint, now.UTC().Truncate(24*time.Hour)).Scan(&n)
	return n, err
}

// Holding is one row of a wallet's holdings read.
type Holding struct {
	Rank     int      `json:"rank"`
	Mint     string   `json:"mint"`
	Symbol   string   `json:"symbol"`
	Name     string   `json:"name,omitempty"`
	ValueUSD *float64 `json:"value_usd"`
	// Amount is how much of the coin, in whole coins; nil for a read
	// stored before amounts were kept.
	Amount      *float64 `json:"amount,omitempty"`
	ValueFactID *int64   `json:"value_fact_id"`
	Judged      bool     `json:"judged"` // researched
	WhyNot      string   `json:"why_not,omitempty"`
	// Rule is the holdings rule that keeps it from research
	// (holdingrules codes), empty when researched.
	Rule      string   `json:"rule,omitempty"`
	Trades24h *int     `json:"trades_24h,omitempty"`
	PoolUSD   *float64 `json:"pool_usd,omitempty"`
}

// SaveHoldings stores one read of a wallet's holdings.
func (d DB) SaveHoldings(ctx context.Context, walletHash, walletShort string, at time.Time, hs []Holding, more int) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		for _, h := range hs {
			if _, err := tx.Exec(ctx, `insert into mandate.analyst_holding (wallet_hash, wallet_short, read_at, rank, mint, symbol, value_usd,
				value_fact_id, judged, why_not, more, rule, trades_24h, pool_usd, name, amount) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
				walletHash, walletShort, at, h.Rank, h.Mint, h.Symbol, h.ValueUSD, h.ValueFactID, h.Judged, h.WhyNot, more, h.Rule, h.Trades24h, h.PoolUSD, h.Name, h.Amount); err != nil {
				return err
			}
		}
		// the read itself, kept even when it found nothing
		_, err := tx.Exec(ctx, `insert into mandate.wallet_read (wallet_hash, wallet_short, read_at, coins) values ($1, $2, $3, $4)
			on conflict (wallet_hash) do update set wallet_short = excluded.wallet_short, read_at = excluded.read_at, coins = excluded.coins
			where mandate.wallet_read.read_at <= excluded.read_at`, walletHash, walletShort, at, len(hs))
		return err
	})
}

// Holdings is a wallet's latest holdings read. A read that found no coin
// has its time and no holdings.
func (d DB) Holdings(ctx context.Context, walletHash string) (string, *time.Time, []Holding, int, error) {
	var at *time.Time
	var short string
	var coins int
	err := d.Pool.QueryRow(ctx, `select read_at, wallet_short, coins from mandate.wallet_read where wallet_hash = $1`, walletHash).Scan(&at, &short, &coins)
	if err == nil && coins == 0 {
		t := at.UTC()
		return short, &t, nil, 0, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil, 0, err
	}
	err = d.Pool.QueryRow(ctx, `select read_at, wallet_short from mandate.analyst_holding where wallet_hash = $1 order by read_at desc limit 1`,
		walletHash).Scan(&at, &short)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil, 0, nil
	}
	if err != nil {
		return "", nil, nil, 0, err
	}
	rows, err := d.Pool.Query(ctx, `select rank, mint, symbol, value_usd::float8, value_fact_id, judged, why_not, more, rule, trades_24h, pool_usd::float8, name, amount::float8
		from mandate.analyst_holding where wallet_hash = $1 and read_at = $2 order by rank`, walletHash, *at)
	if err != nil {
		return "", nil, nil, 0, err
	}
	defer rows.Close()
	var out []Holding
	more := 0
	seen := map[string]bool{}
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.Rank, &h.Mint, &h.Symbol, &h.ValueUSD, &h.ValueFactID, &h.Judged, &h.WhyNot, &more, &h.Rule, &h.Trades24h, &h.PoolUSD, &h.Name, &h.Amount); err != nil {
			return "", nil, nil, 0, err
		}
		// a read stored before one coin's token accounts were added up
		// can hold the coin twice, each row with the coin's whole value
		if seen[h.Mint] {
			continue
		}
		seen[h.Mint] = true
		h.Rank = len(out) + 1
		out = append(out, h)
	}
	return short, at, out, more, rows.Err()
}

// Latest is a token's newest ready note, whatever its age (the coin page
// shows it with its written time), else ErrNotFound.
func (d DB) Latest(ctx context.Context, mint string) (Note, error) {
	return scanNote(d.Pool.QueryRow(ctx, `select `+noteCols+` from mandate.analyst_note where mint = $1 and status = 'ready'
		order by written_at desc limit 1`, mint))
}

// Stopped says whether the token's last try at a note ended with no note:
// its newest row is neither written nor being written.
func (d DB) Stopped(ctx context.Context, mint string) bool {
	var status string
	if d.Pool.QueryRow(ctx, `select status from mandate.analyst_note where mint = $1 order by id desc limit 1`, mint).Scan(&status) != nil {
		return false
	}
	return status != "ready" && status != "writing"
}

// Writing is the token's note being written now, else ErrNotFound.
func (d DB) Writing(ctx context.Context, mint string) (Note, error) {
	return scanNote(d.Pool.QueryRow(ctx, `select `+noteCols+` from mandate.analyst_note where mint = $1 and status = 'writing' limit 1`, mint))
}

// BySymbol is the token Mandate last wrote a ready note on under this
// ticker (any case), else ErrNotFound.
func (d DB) BySymbol(ctx context.Context, symbol string) (Token, error) {
	var t Token
	err := d.Pool.QueryRow(ctx, `select mint, symbol, name, coin_id from mandate.analyst_note where upper(symbol) = upper($1) and status = 'ready'
		order by written_at desc limit 1`, symbol).Scan(&t.Mint, &t.Symbol, &t.Name, &t.CoinID)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}
