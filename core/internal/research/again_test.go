package research

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/notes"
)

func againRows(t *testing.T, raw string) []againRow {
	t.Helper()
	var rows []againRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

const againLog = `[
 {"reason":"note_condition_broken","outcome":null,"finished_at":null,"detail":{"sentence":"Still running"}},
 {"reason":"thesis_breach","outcome":"changed","finished_at":"2026-12-15T08:00:00Z","detail":{}},
 {"reason":"note_condition_broken","outcome":"changed","finished_at":"2026-12-14T09:05:00Z",
  "detail":{"condition_id":7,"sentence":"Holders stay above 1,000.","limit":"1,000","reading":"640"},
  "outcome_detail":{"why":"Each change rests on a new fact.","changes":[
    {"what":"fair_value","was":"$2.00","now":"$1.40","facts":[{"claim":"Fees fell by a third."}]},
    {"what":"call","was":"neutral","now":"overvalued","benchmark":"BTC","facts":[{"claim":"Holders of AAA fell to 640 on 13 Dec (onchain-2)."}]}]}},
 {"reason":"note_condition_broken","outcome":"unchanged","finished_at":"2026-12-01T09:05:00Z","detail":{"sentence":"An older one"}}
]`

func TestAgainLine(t *testing.T) {
	rows := againRows(t, againLog)
	// the call comes first, with the new fact it rests on; the engine's claim names are not shown
	want := "Mandate researched AAA again on 14 Dec at 09:05 UTC because a condition broke: Holders stay above 1,000. " +
		"The longer view changed from level with Bitcoin to behind Bitcoin, because of a new fact: Holders of AAA fell to 640 on 13 Dec."
	if got := againLine(rows[2], "AAA"); got != want {
		t.Fatalf("changed:\n got %q\nwant %q", got, want)
	}
	if got := againLine(rows[3], "AAA"); got != "Mandate researched AAA again on 1 Dec at 09:05 UTC because a condition broke: An older one. Nothing changed." {
		t.Fatalf("unchanged: %q", got)
	}
	// a change the engine refused reads as nothing changed, like one that changed nothing
	refused := againRows(t, `[{"reason":"note_condition_broken","outcome":"refused","finished_at":"2026-12-14T23:30:00+01:00","detail":{},
		"outcome_detail":{"why":"The new research was not kept.","changes":[]}}]`)[0]
	if got := againLine(refused, ""); got != "Mandate researched this coin again on 14 Dec at 22:30 UTC because a condition broke. Nothing changed." {
		t.Fatalf("refused: %q", got)
	}
	value := againRows(t, `[{"reason":"note_condition_broken","outcome":"changed","finished_at":"2026-12-14T09:05:00Z","detail":{"sentence":"Pool money stays above $30 million"},
		"outcome_detail":{"changes":[{"what":"fair_value","was":"$2.00","now":"$1.40","facts":[{"claim":"Fees fell by a third."}]}]}}]`)[0]
	if got := againLine(value, "AAA"); !strings.HasSuffix(got, "The price Mandate expects in its middle case changed from $2.00 to $1.40, because of a new fact: Fees fell by a third.") {
		t.Fatalf("value: %q", got)
	}
	for _, line := range []string{againLine(rows[2], "AAA"), againLine(refused, ""), againLine(value, "AAA")} {
		for _, w := range []string{"engine", "job", "refused", "claim", "undervalued", "overvalued", "neutral", "fair_value"} {
			if strings.Contains(strings.ToLower(line), w) {
				t.Fatalf("%q is not a reader's word: %q", w, line)
			}
		}
	}
}

func TestReportSaysResearchedAgain(t *testing.T) {
	s, e, _ := rig(t, 10)
	ctx := context.Background()
	if err := s.Add(ctx, mintA, "AAA", ViaCoin); err != nil {
		t.Fatal(err)
	}
	e.reportID, e.report, e.run = "rep-1", fullReport, fullRun
	// no log of research started again: nothing is said
	if r, ok := s.Report(ctx, mintA, "AAA"); !ok || r.Again != nil {
		t.Fatalf("with no log: %+v %v", r.Again, ok)
	}
	s.forget(mintA)
	e.again = againLog
	r, ok := s.Report(ctx, mintA, "AAA")
	if !ok || r.Again == nil {
		t.Fatalf("report %+v %v", r, ok)
	}
	// the newest finished one that a note's condition started; the running one and the other reason are passed over
	if !r.Again.At.Equal(time.Date(2026, 12, 14, 9, 5, 0, 0, time.UTC)) || !strings.Contains(r.Again.Line, "from level with Bitcoin to behind Bitcoin") {
		t.Fatalf("again %+v", r.Again)
	}
}

func TestSendBreaks(t *testing.T) {
	s, e, pool := rig(t, 10)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `insert into mandate.research_subject (mint, subject_id, item_id, via) values ($1, 'sub-1', 'item-1', 'coin')`, mintA); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 13, 11, 0, 0, 0, time.UTC)
	n, err := s.SendBreaks(ctx, []notes.Break{
		{ConditionID: 7, Mint: mintA, Symbol: "AAA", Sentence: "Holders stay above 1,000", Limit: "1,000", Number: "640", BrokeAt: at},
		{ConditionID: 8, Mint: mintB, Symbol: "BBB", Sentence: "A coin never sent for research", BrokeAt: at},
	})
	if err != nil || n != 1 || len(e.breaks) != 1 || e.badAuth != 0 {
		t.Fatalf("sent %d, %v, bodies %v, bad auth %d", n, err, e.breaks, e.badAuth)
	}
	var body struct {
		Broken []map[string]any `json:"broken"`
	}
	if err := json.Unmarshal([]byte(e.breaks[0]), &body); err != nil || len(body.Broken) != 1 {
		t.Fatalf("body %s: %v", e.breaks[0], err)
	}
	b := body.Broken[0]
	if b["subject_id"] != "sub-1" || b["condition_id"] != float64(7) || b["sentence"] != "Holders stay above 1,000" || b["limit"] != "1,000" ||
		b["reading"] != "640" || b["broke_at"] != "2026-12-13T11:00:00Z" {
		t.Fatalf("break sent as %v", b)
	}
	// nothing broken: the empty set is still sent, so the engine takes back what held again
	if n, err := s.SendBreaks(ctx, nil); err != nil || n != 0 || len(e.breaks) != 2 || !strings.Contains(e.breaks[1], `"broken":[]`) {
		t.Fatalf("empty set: %d %v %v", n, err, e.breaks)
	}
	// without the write token nothing is sent
	off := New(Config{BaseURL: "http://127.0.0.1:1", Token: func() string { return "" }, Pool: pool})
	if _, err := off.SendBreaks(ctx, nil); err != ErrOff {
		t.Fatalf("no token: %v", err)
	}
}
