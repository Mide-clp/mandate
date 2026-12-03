package api

import (
	"net/http"
	"strconv"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/record"
	"github.com/mide-clp/mandate/internal/store"
)

// gradesOut gives every grade a sentence: a due grade with none yet says
// its day.
func gradesOut(gs []store.GradeRow) []store.GradeRow {
	for i := range gs {
		if gs[i].Sentence == "" && gs[i].Status == record.Due {
			gs[i].Sentence = "The " + strconv.Itoa(gs[i].HorizonDays) + "-day grade is due on " + reading.Day(gs[i].DueOn) + "."
		}
	}
	return gs
}

func gradeCounts(gs []store.GradeRow) record.Counts {
	rs := make([]record.Grade, 0, len(gs))
	for _, g := range gs {
		rs = append(rs, record.Grade{Status: g.Status, InsideLimit: g.InsideLimit})
	}
	return record.Count(rs)
}

// getRecord is GET /api/record (F29): every grade and the counts with
// their sample size.
func (s *Server) getRecord(w http.ResponseWriter, r *http.Request, c Ctx) {
	gs, err := s.Store.Grades(r.Context(), c.Team.ID, 0)
	if err != nil {
		internalError(w, err)
		return
	}
	counts := gradeCounts(gs)
	writeJSON(w, http.StatusOK, map[string]any{"grades": gradesOut(gs), "counts": counts, "sentence": counts.Sentence()})
}
