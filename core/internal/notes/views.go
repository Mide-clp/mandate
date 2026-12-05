package notes

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/reading"
)

// Fingerprint is a note's memo on Solana, once it landed.
type Fingerprint struct {
	Memo      string     `json:"memo"`
	Signature string     `json:"signature"`
	Slot      *int64     `json:"slot"`
	At        *time.Time `json:"at"`
}

// LimitView is a condition's limit.
type LimitView struct {
	Value   *float64 `json:"value"`
	Text    *string  `json:"text,omitempty"`
	Display string   `json:"display"`
}

// ReadView is a condition's last reading.
type ReadView struct {
	Display string     `json:"display"`
	Value   *float64   `json:"value"`
	Text    *string    `json:"text,omitempty"`
	FactID  *int64     `json:"fact_id"`
	At      *time.Time `json:"at"`
}

// ConditionOut is a condition as the coin page reads it.
type ConditionOut struct {
	N          int        `json:"n"`
	Sentence   string     `json:"sentence"`
	Measure    string     `json:"measure"`
	Op         string     `json:"op"`
	Unit       string     `json:"unit"`
	Limit      LimitView  `json:"limit"`
	LastRead   ReadView   `json:"last_read"`
	State      string     `json:"state"`
	StateWords string     `json:"state_words"`
	StateWhy   string     `json:"state_why,omitempty"`
	Changed    *time.Time `json:"changed_at"`
	Why        string     `json:"why"`
	FactIDs    []int64    `json:"fact_ids"`
}

// CallOut is the call as the page reads it.
type CallOut struct {
	Benchmark  string  `json:"benchmark"`
	Said       string  `json:"said"`
	SaidWords  string  `json:"said_words"`
	Confidence int     `json:"confidence"`
	Horizon    int     `json:"horizon_days"`
	BandPoints float64 `json:"band_points"`
	// GradeSentence is printed under the call: "Right if it ends the week
	// more than 5 points ahead of SOL. Checked on 12 December."
	GradeSentence string   `json:"grade_sentence"`
	GradedOn      string   `json:"graded_on"`
	TokenUSD      *float64 `json:"token_price_usd"`
	BenchUSD      *float64 `json:"benchmark_price_usd"`
	TokenFact     *int64   `json:"token_price_fact_id"`
	BenchFact     *int64   `json:"benchmark_price_fact_id"`
}

// NoteOut is one written note.
type NoteOut struct {
	ID            int64          `json:"id"`
	Token         Token          `json:"token"`
	Verdict       string         `json:"verdict"`
	Call          *CallOut       `json:"call"`
	WrittenAt     *time.Time     `json:"written_at"`
	WrittenWords  string         `json:"written_words"`
	Fingerprint   *Fingerprint   `json:"fingerprint"`
	Case          string         `json:"case"`
	CaseAgainst   string         `json:"case_against"`
	CaseTokens    string         `json:"case_tokens"`
	AgainstTokens string         `json:"case_against_tokens"`
	Conditions    []ConditionOut `json:"conditions"`
	Facts         []Fact         `json:"facts"`
	SHA256        string         `json:"sha256"`
	Model         string         `json:"model"`
	CostUSD       float64        `json:"cost_usd"`
	Text          string         `json:"text"`
	WalletShort   string         `json:"wallet_short,omitempty"`
}

// PastOut is one earlier note on the coin, for its past calls.
type PastOut struct {
	ID         int64      `json:"id"`
	WrittenAt  *time.Time `json:"written_at"`
	SaidWords  string     `json:"said_words"`
	Confidence int        `json:"confidence"`
	Verdict    string     `json:"verdict"`
	SHA256     string     `json:"sha256"`
	Signature  string     `json:"fingerprint_signature,omitempty"`
}

// Step is one step of writing a note, for the writing state.
type Step struct {
	Label string `json:"label"`
}

// WritingSteps are the four steps the writing state names.
var WritingSteps = []Step{{"Read the token's measures from CoinGecko"}, {"Write the case and the conditions"},
	{"The doubter writes the case against"}, {"Check every number against a stored fact"}}

// CoinOut is GET /api/notes/tokens/{mint}.
type CoinOut struct {
	State    string     `json:"state"` // ready, writing or none
	Mint     string     `json:"mint"`
	Note     *NoteOut   `json:"note"`
	Since    *time.Time `json:"writing_since,omitempty"`
	Steps    []Step     `json:"steps,omitempty"`
	Measures []Measure  `json:"measures,omitempty"`
	Past     []PastOut  `json:"past"`
	Sentence string     `json:"sentence"`
}

func (s *Service) noteOut(ctx context.Context, n Note) (*NoteOut, error) {
	facts, err := s.DB.Facts(ctx, n.FactIDs)
	if err != nil {
		return nil, err
	}
	conds, err := s.DB.Conditions(ctx, n.ID)
	if err != nil {
		return nil, err
	}
	out := &NoteOut{ID: n.ID, Token: n.Token, Verdict: n.Verdict, WrittenAt: n.WrittenAt, Case: Render(n.CaseFor, facts),
		CaseAgainst: Render(n.CaseAgainst, facts), CaseTokens: n.CaseFor, AgainstTokens: n.CaseAgainst, Model: n.Model,
		CostUSD: n.CostUSD, Text: n.Text, Conditions: []ConditionOut{}, Facts: []Fact{}}
	if n.SHA256 != nil {
		out.SHA256 = *n.SHA256
	}
	if n.WrittenAt != nil {
		out.WrittenWords = WrittenWords(*n.WrittenAt)
	}
	if n.FPState == "landed" && n.FPSignature != nil {
		out.Fingerprint = &Fingerprint{Signature: *n.FPSignature, Slot: n.FPSlot, At: n.FPAt}
		if n.FPMemo != nil {
			out.Fingerprint.Memo = *n.FPMemo
		}
	}
	var call CanonicalCall
	if len(n.Call) > 0 && json.Unmarshal(n.Call, &call) == nil {
		out.Call = &CallOut{Benchmark: call.Benchmark, Said: call.Said, SaidWords: SaidWords(call.Said, call.Benchmark),
			Confidence: call.Confidence, Horizon: call.HorizonDays, BandPoints: call.BandPoints,
			GradeSentence: call.GradeSentence, GradedOn: call.GradedOn, TokenUSD: call.TokenPriceUSD, BenchUSD: call.BenchPriceUSD,
			TokenFact: call.TokenPriceFact, BenchFact: call.BenchPriceFact}
		// the page's words are written now; the stored call is never changed
		if n.WrittenAt != nil && call.Said != "" {
			out.Call.GradeSentence = GradeSentence(call.Said, call.Benchmark, *n.WrittenAt)
		}
	}
	for _, c := range conds {
		lv := LimitView{Value: c.Limit, Text: c.LimitText}
		switch {
		case c.Limit != nil:
			lv.Display = reading.Display(*c.Limit, c.Unit)
		case c.LimitText != nil:
			lv.Display = *c.LimitText
		}
		rv := ReadView{Value: c.Value, Text: c.Text, FactID: c.ReadFact, At: c.ReadAt, Display: "not known"}
		if c.ReadFact != nil {
			if f, ok := facts[*c.ReadFact]; ok && f.Display != "" {
				rv.Display = f.Display
			}
		}
		ids := c.FactIDs
		if ids == nil {
			ids = []int64{}
		}
		out.Conditions = append(out.Conditions, ConditionOut{N: c.N, Sentence: c.Sentence, Measure: c.Measure, Op: c.Op, Unit: c.Unit,
			Limit: lv, LastRead: rv, State: c.State, StateWords: StateWords(c.State), StateWhy: c.StateWhy, Changed: c.Changed,
			Why: Render(c.Why, facts), FactIDs: ids})
	}
	for _, id := range n.FactIDs {
		if f, ok := facts[id]; ok {
			out.Facts = append(out.Facts, f)
		}
	}
	return out, nil
}

// Coin is a coin's page: its note from the last 24 hours, or the writing
// state, and its past calls.
func (s *Service) Coin(ctx context.Context, mint string) (CoinOut, error) {
	out := CoinOut{Mint: mint, Past: []PastOut{}}
	n, err := s.DB.Current(ctx, mint, s.now().Add(-CacheFor))
	switch {
	case errors.Is(err, ErrNotFound):
		out.State = "none"
	case err != nil:
		return out, err
	case n.Status == "writing":
		out.State = "writing"
		t := n.CreatedAt
		out.Since = &t
	default:
		out.State = "ready"
		no, err := s.noteOut(ctx, n)
		if err != nil {
			return out, err
		}
		out.Note = no
	}
	if out.State != "ready" {
		out.Steps, out.Measures = WritingSteps, s.Measures()
		out.Sentence = "Mandate has no note on this coin from the last 24 hours."
		if out.State == "writing" {
			out.Sentence = "Mandate is writing a note on this coin."
		}
	}
	past, err := s.DB.Past(ctx, mint, 20)
	if err != nil {
		return out, err
	}
	for _, p := range past {
		if out.Note != nil && p.ID == out.Note.ID {
			continue
		}
		po := PastOut{ID: p.ID, WrittenAt: p.WrittenAt, Verdict: p.Verdict}
		if p.SHA256 != nil {
			po.SHA256 = *p.SHA256
		}
		if p.FPState == "landed" && p.FPSignature != nil {
			po.Signature = *p.FPSignature
		}
		var call CanonicalCall
		if json.Unmarshal(p.Call, &call) == nil {
			po.SaidWords, po.Confidence = SaidWords(call.Said, call.Benchmark), call.Confidence
		}
		out.Past = append(out.Past, po)
	}
	return out, nil
}

// HoldingOut is one row of a wallet's holdings with its note.
type HoldingOut struct {
	Holding
	Share *float64 `json:"share"`
	State string   `json:"state"` // ready, writing, none, or listed
	Note  *NoteOut `json:"note"`
}

// WalletOut is GET /api/notes/wallets/{address}.
type WalletOut struct {
	Wallet   string       `json:"wallet"` // short form only
	ReadAt   *time.Time   `json:"read_at"`
	TotalUSD *float64     `json:"total_usd"`
	Rows     []HoldingOut `json:"rows"`
	More     int          `json:"more"`
	Sentence string       `json:"sentence"`
	// Skipped is the holdings rules' line; the coins it leaves out are
	// not among Rows.
	Skipped string `json:"skipped"`
}

// Wallet is a wallet's holdings as last read, each judged one with its
// note. It reads only what is stored: it never reads the wallet itself.
func (s *Service) Wallet(ctx context.Context, address string) (WalletOut, error) {
	out := WalletOut{Wallet: ShortAddress(address), Rows: []HoldingOut{}}
	_, at, hs, more, err := s.DB.Holdings(ctx, WalletHash(address))
	if err != nil {
		return out, err
	}
	if at == nil {
		out.Sentence = "Mandate has not read this wallet."
		return out, nil
	}
	out.ReadAt, out.More = at, more
	vs := make([]holdingrules.Verdict, 0, len(hs))
	kept := hs[:0:0]
	for _, h := range hs {
		v := holdingrules.Verdict{Code: h.Rule}
		vs = append(vs, v)
		if v.Shown() {
			kept = append(kept, h)
		}
	}
	out.Skipped = s.rules().Line(holdingrules.Count(vs))
	hs = kept
	var total float64
	for _, h := range hs {
		total += val(h.ValueUSD)
	}
	if total > 0 {
		out.TotalUSD = &total
	}
	for _, h := range hs {
		row := HoldingOut{Holding: h, State: "listed"}
		if h.ValueUSD != nil && total > 0 {
			sh := *h.ValueUSD / total
			row.Share = &sh
		}
		if h.Judged {
			row.State = "none"
			n, err := s.DB.Current(ctx, h.Mint, s.now().Add(-CacheFor))
			switch {
			case err == nil && n.Status == "writing":
				row.State = "writing"
			case err == nil:
				row.State = "ready"
				if row.Note, err = s.noteOut(ctx, n); err != nil {
					return out, err
				}
			case !errors.Is(err, ErrNotFound):
				return out, err
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// View is a stored note as the pages read it.
func (s *Service) View(ctx context.Context, n Note) (*NoteOut, error) { return s.noteOut(ctx, n) }

// PastView is an earlier note as the coin page's list reads it.
func PastView(p Note) PastOut {
	po := PastOut{ID: p.ID, WrittenAt: p.WrittenAt, Verdict: p.Verdict}
	if p.SHA256 != nil {
		po.SHA256 = *p.SHA256
	}
	if p.FPState == "landed" && p.FPSignature != nil {
		po.Signature = *p.FPSignature
	}
	var call CanonicalCall
	if json.Unmarshal(p.Call, &call) == nil {
		po.SaidWords, po.Confidence = SaidWords(call.Said, call.Benchmark), call.Confidence
	}
	return po
}
