package callrecord

import (
	"context"
	"fmt"
	"time"

	"github.com/mide-clp/longtail-platform/go/rate"

	"github.com/mide-clp/mandate/internal/usercoins"
)

// ProofMin is how many graded calls the proof line needs before it gives a
// share; until then it says there are not enough.
const ProofMin = 10

// VerifyLine is the one note on checking a fingerprint.
const VerifyLine = "Every note Mandate writes is hashed with SHA-256, and the hash is written on Solana in a memo that reads " +
	"\"mandate note v1\" and the hash. To check a note, take its text as kept on its page, hash it, and compare the result " +
	"with the memo in the transaction its fingerprint links to."

// Proof is the Record's one line of proof: Mandate's calls on coins people
// brought, graded at 7 days. It names no coin.
type Proof struct {
	// Since is when the first of these notes was written; null before any.
	Since  *time.Time `json:"since"`
	Graded int        `json:"graded"`
	Right  int        `json:"right"`
	// Rate is the share right with its likely range, from rate.MinSample
	// graded calls; null before.
	Rate *rate.Share `json:"rate"`
	// Min is how many graded calls the line needs before it gives a share.
	Min int `json:"min"`
	// FirstGradeOn is the day the first call is graded (YYYY-MM-DD), while
	// none is.
	FirstGradeOn string `json:"first_grade_on,omitempty"`
	Line         string `json:"line"`
	Verify       string `json:"verify"`
}

// ProofOf is the proof over the notes people brought, on mints only when
// mints is not nil.
func (r *Record) ProofOf(ctx context.Context, mints []string) (Proof, error) {
	p := Proof{Min: ProofMin, Verify: VerifyLine}
	err := r.Pool.QueryRow(ctx, `select min(n.written_at), count(g.note_id), count(g.note_id) filter (where g.is_right)
		from mandate.analyst_note n left join mandate.analyst_grade g on g.note_id = n.id
		where n.status = 'ready' and n.written_at is not null and n.id in (`+usercoins.NotesSQL+`)
		  and ($1::text[] is null or n.mint = any($1))`, mints).Scan(&p.Since, &p.Graded, &p.Right)
	if err != nil {
		return p, err
	}
	switch {
	case p.Since == nil:
		p.Line = "Mandate has no calls yet."
		return p, nil
	case p.Graded == 0:
		first := p.Since.UTC().AddDate(0, 0, 7)
		p.FirstGradeOn = first.Format("2006-01-02")
		p.Line = fmt.Sprintf("Mandate's calls since %s: none graded yet. The first are graded on %s.", dayWords(*p.Since), dayWords(first))
		return p, nil
	case p.Graded < ProofMin:
		p.Line = fmt.Sprintf("Mandate's calls since %s: %d graded, %d right. A share appears once %d are graded.", dayWords(*p.Since), p.Graded, p.Right, ProofMin)
		return p, nil
	}
	pct := float64(p.Right) / float64(p.Graded)
	p.Line = fmt.Sprintf("Mandate's calls since %s: %d graded, %s right.", dayWords(*p.Since), p.Graded, rate.Pct(pct))
	if s := rate.New(p.Right, p.Graded); s.Value != nil {
		p.Rate = &s
		p.Line = fmt.Sprintf("Mandate's calls since %s: %d graded, %s right (likely %s to %s).", dayWords(*p.Since), p.Graded,
			rate.Pct(*s.Value), rate.Pct(*s.Lo), rate.Pct(*s.Hi))
	}
	return p, nil
}
