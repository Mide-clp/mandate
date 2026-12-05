package api

import (
	"net/http"
	"strconv"

	"github.com/mide-clp/mandate/research/core/internal/feeds"
)

// valueCols are a report's value axis columns, for a report row with
// no alias; valueColsP the same for the alias p.
const (
	valueCols = `value_score::float8 as value_score, value_word, value_band, value_gap_pct, value_low_pct, value_high_pct,
		value_confidence::float8 as value_confidence, value_anchor_usd, value_version`
	valueColsP = `p.value_score::float8 as value_score, p.value_word, p.value_band, p.value_gap_pct, p.value_low_pct, p.value_high_pct,
		p.value_confidence::float8 as value_confidence, p.value_anchor_usd, p.value_version`
)

// valueAxis is the value axis as rows carry it.
type valueAxis struct {
	Score   float64  `json:"score"`
	Word    string   `json:"word"`
	Band    string   `json:"band"`
	GapPct  *float64 `json:"gap_pct,omitempty"`
	LowPct  *float64 `json:"low_pct,omitempty"`
	HighPct *float64 `json:"high_pct,omitempty"`
}

// valueFromRow reads value_score, value_word, value_band and the gap
// columns from a row; nil when the report has no value axis.
func valueFromRow(row map[string]any) *valueAxis {
	score, ok := row["value_score"].(float64)
	word, _ := row["value_word"].(string)
	if !ok || word == "" {
		return nil
	}
	v := &valueAxis{Score: score, Word: word}
	v.Band, _ = row["value_band"].(string)
	f := func(k string) *float64 {
		if x, ok := row[k].(float64); ok {
			return &x
		}
		return nil
	}
	v.GapPct, v.LowPct, v.HighPct = f("value_gap_pct"), f("value_low_pct"), f("value_high_pct")
	return v
}

func (s *Server) qualityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/feeds/daily", s.feedsDaily)
	mux.HandleFunc("GET /api/rerearch", s.rerearchLog)
}

// feedsDaily serves found, gated and passed per feed per UTC day for the
// last ?days= days (default 14, at most 90), newest first, zeros included.
func (s *Server) feedsDaily(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 {
		days = 14
	}
	if days > 90 {
		days = 90
	}
	rows, err := feeds.Daily(r.Context(), s.pool, days)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "rows": rows})
}

// rerearchLog serves the re-research trigger's last 100 runs with why.
func (s *Server) rerearchLog(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select l.id, l.subject_id::text, coalesce(s.name, s.identifier) as subject, l.job_id::text, l.reason, l.detail, l.created_at,
		j.status as job_status
		from rerearch_log l join subjects s on s.id = l.subject_id left join jobs j on j.id = l.job_id
		order by l.created_at desc limit 100`)
}
