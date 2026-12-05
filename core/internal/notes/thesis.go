package notes

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The thesis pipeline writes a note's words (internal/thesis): the
// worker builds the coin's fact pack, then its thesis (research, compile
// and the freeze, all checked in the worker), and the core stores the
// result here as the note the Record grades and the fingerprint sends.
// The draft review in review.go is not used on this path: the freeze is
// the review.

// ThesisQueue starts a note's fact pack (internal/thesis).
type ThesisQueue interface {
	QueueFactPack(ctx context.Context, noteID int64, t Token) error
}

// ThesisCondition is one hard condition of a frozen thesis as a note's
// condition: the metric, its comparison and limit, the claim in words and
// its state at writing.
type ThesisCondition struct {
	PredicateID string   `json:"predicate_id"`
	Metric      string   `json:"metric"`
	Op          string   `json:"op"`
	Threshold   *float64 `json:"threshold"`
	Unit        string   `json:"unit"`
	Claim       string   `json:"claim"`
	Why         string   `json:"why"`
	FactIDs     []int64  `json:"fact_ids"`
	Value       *float64 `json:"value"`
	State       string   `json:"state"`
	StateWhy    string   `json:"state_why"`
}

// ThesisAnswer is what a frozen thesis gives its note.
type ThesisAnswer struct {
	CaseFor     string            `json:"case_for"`
	CaseAgainst string            `json:"case_against"`
	Call        Call              `json:"call"`
	Conditions  []ThesisCondition `json:"conditions"`
	Model       string            `json:"model"`
}

// StateOf maps a thesis condition's state to a note condition's.
func StateOf(thesisState string) string {
	switch thesisState {
	case "holding":
		return Holds
	case "tripping":
		return Close
	case "breached":
		return Broken
	}
	return Unknown
}

// AppendFacts adds fact ids to a note waiting for words.
func (d DB) AppendFacts(ctx context.Context, noteID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := d.Pool.Exec(ctx, `update mandate.analyst_note set fact_ids = fact_ids || $2 where id = $1 and status = 'writing'`, noteID, ids)
	return err
}

// ConditionIDs lists a note's condition ids by number.
func (d DB) ConditionIDs(ctx context.Context, noteID int64) (map[int]int64, error) {
	rows, err := d.Pool.Query(ctx, `select n, id from mandate.analyst_condition where note_id = $1`, noteID)
	if err != nil {
		return nil, err
	}
	out := map[int]int64{}
	for rows.Next() {
		var n int
		var id int64
		if err := rows.Scan(&n, &id); err != nil {
			rows.Close()
			return nil, err
		}
		out[n] = id
	}
	return out, rows.Err()
}

// FinishThesis stores a frozen thesis as its note: the two cases, the call
// with its starting prices, the conditions with their states at writing,
// the canonical JSON and its SHA-256. It checks only what the core must
// own: every {fact:id} is one of the note's facts and the call is one of
// the three.
func (s *Service) FinishThesis(ctx context.Context, id int64, a ThesisAnswer) (AnswerResult, error) {
	n, err := s.DB.Note(ctx, id)
	if err != nil {
		return AnswerResult{}, err
	}
	if n.Status != "writing" {
		return AnswerResult{}, ErrNotWriting
	}
	facts, err := s.DB.Facts(ctx, n.FactIDs)
	if err != nil {
		return AnswerResult{}, err
	}
	var problems []string
	if strings.TrimSpace(a.CaseFor) == "" || strings.TrimSpace(a.CaseAgainst) == "" {
		problems = append(problems, "A case is empty.")
	}
	for _, t := range []string{a.CaseFor, a.CaseAgainst} {
		for _, fid := range tokensIn(t) {
			if _, ok := facts[fid]; !ok {
				problems = append(problems, fmt.Sprintf("Fact %d is not one of this note's facts.", fid))
			}
		}
	}
	switch a.Call.Said {
	case Ahead, Behind, Within:
	default:
		problems = append(problems, "The call is not ahead, behind or within.")
	}
	if a.Call.Confidence < 0 || a.Call.Confidence > 100 {
		problems = append(problems, "How sure is out of 100.")
	}
	if len(a.Conditions) == 0 {
		problems = append(problems, "There is no condition.")
	}
	if len(problems) > 0 {
		return AnswerResult{Status: "refused", Problems: problems}, s.DB.Fail(ctx, id, "refused", strings.Join(problems, " "), problems, a.Model)
	}
	at := s.now()
	bench := BenchmarkOf(facts)
	var tokenPrice, benchPrice *Fact
	for _, f := range facts {
		f := f
		switch f.Measure {
		case "price_usd":
			tokenPrice = &f
		case "benchmark_" + bench:
			benchPrice = &f
		}
	}
	var conds []StoredCondition
	var states, sentences []string
	var canon []CanonicalCondition
	for i, c := range a.Conditions {
		state := StateOf(c.State)
		sentence := strings.TrimSpace(c.Claim)
		sc := StoredCondition{Condition: Condition{Measure: c.Metric, Op: c.Op, Limit: c.Threshold, Why: c.Why, FactIDs: c.FactIDs},
			N: i + 1, Unit: c.Unit, Sentence: sentence, Value: c.Value, State: state, StateWhy: c.StateWhy}
		if len(c.FactIDs) > 0 {
			if _, ok := facts[c.FactIDs[0]]; ok {
				fid := c.FactIDs[0]
				sc.FactID = &fid
			}
		}
		conds = append(conds, sc)
		states, sentences = append(states, state), append(sentences, sentence)
		canon = append(canon, CanonicalCondition{N: sc.N, Measure: c.Metric, Op: c.Op, Limit: c.Threshold, Unit: c.Unit,
			Sentence: sentence, Why: c.Why, FactID: sc.FactID, State: state})
	}
	verdict := Verdict(states, sentences)
	a.Call.Benchmark = bench
	call := CallWith(a.Call, bench, tokenPrice, benchPrice, at)
	var fl []Fact
	for _, fid := range n.FactIDs {
		if f, ok := facts[fid]; ok {
			fl = append(fl, f)
		}
	}
	c := Canonical{Version: "mandate note v2", App: "Mandate", Token: n.Token, WrittenAt: at.Format(time.RFC3339), Model: a.Model,
		CaseFor: a.CaseFor, CaseAgainst: a.CaseAgainst, Call: call, Conditions: canon, Verdict: verdict, Facts: fl}
	raw, sha, err := c.Encode()
	if err != nil {
		return AnswerResult{}, err
	}
	d := Draft{CaseFor: a.CaseFor, CaseAgainst: a.CaseAgainst, Call: a.Call}
	for _, sc := range conds {
		d.Conditions = append(d.Conditions, sc.Condition)
	}
	text := renderText(n.Token, d, conds, facts, verdict, at)
	if err := s.DB.Finish(ctx, id, a.CaseFor, a.CaseAgainst, text, verdict, call, nil, conds, a.Model, raw, sha, at); err != nil {
		return AnswerResult{}, err
	}
	log.Printf("notes: note %d for %s is written from its thesis (sha256 %s…)", id, orStr(n.Token.Symbol, ShortAddress(n.Token.Mint)), sha[:12])
	return AnswerResult{OK: true, Status: "ready", SHA256: sha, Verdict: verdict}, nil
}

// FailNote ends a note the thesis pipeline could not write.
func (s *Service) FailNote(ctx context.Context, id int64, why, model string) error {
	err := s.DB.Fail(ctx, id, "failed", why, nil, model)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
