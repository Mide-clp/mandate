package api

// GET /api/search?q=&limit=8, the command bar's Subjects group (headers
// skill): one call returns all four kinds, subjects then bundles then runs
// then candidates, each newest first; every whitespace token of q must
// match, case-insensitively, the start of a word in kind, id, label,
// subject or status; limit defaults to 8 and caps at 8; a q under two
// characters returns no hits.

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mide-clp/mandate/research/core/internal/narrate"
)

// SearchLimit is the most hits one call returns.
const SearchLimit = 8

// searchHit is one command bar hit.
type searchHit struct {
	Kind    string    `json:"kind"`
	ID      string    `json:"id"`
	Label   string    `json:"label"`
	Subject string    `json:"subject"`
	Status  string    `json:"status"`
	Detail  string    `json:"detail"`
	Href    string    `json:"href"`
	updated time.Time // order within a kind, never sent
}

// searchKinds is the order the kinds are returned in.
var searchKinds = []string{"subject", "bundle", "run", "candidate"}

// searchTokens splits q on whitespace and lowercases it; a q under two
// characters (after trimming) has no tokens.
func searchTokens(q string) []string {
	q = strings.TrimSpace(q)
	if utf8.RuneCountInString(q) < 2 {
		return nil
	}
	return strings.Fields(strings.ToLower(q))
}

// searchLimitOf parses ?limit: default 8, never above 8, never below 1.
func searchLimitOf(raw string) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > SearchLimit {
		return SearchLimit
	}
	return n
}

func alnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// wordStartMatch reports whether token starts a word of field: at the
// start of the field, or after a character that is not a letter or digit
// ("$PEPE" matches "pepe" and "$pepe"; "#b142" matches "b142").
func wordStartMatch(field, token string) bool {
	f := []rune(strings.ToLower(field))
	t := []rune(token)
	for i := 0; i+len(t) <= len(f); i++ {
		if i > 0 && alnum(f[i-1]) {
			continue
		}
		if string(f[i:i+len(t)]) == string(t) {
			return true
		}
	}
	return false
}

// bareToken drops a token's leading punctuation, so "$pepe" also finds a
// subject named PEPE and "#b142" the bundle b142.
func bareToken(t string) string {
	return strings.TrimLeftFunc(t, func(r rune) bool { return !alnum(r) })
}

// matchHit is true when every token starts a word in one of the hit's
// kind, id, label, subject or status.
func matchHit(h searchHit, tokens []string) bool {
	if len(tokens) == 0 {
		return false
	}
	fields := []string{h.Kind, h.ID, h.Label, h.Subject, h.Status}
	for _, t := range tokens {
		bare := bareToken(t)
		ok := false
		for _, f := range fields {
			if wordStartMatch(f, t) || (bare != "" && bare != t && wordStartMatch(f, bare)) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// pickHits filters each kind's candidates (already newest first), keeps the
// kind order and cuts at limit.
func pickHits(byKind map[string][]searchHit, tokens []string, limit int) []searchHit {
	out := []searchHit{}
	for _, kind := range searchKinds {
		for _, h := range byKind[kind] {
			if len(out) >= limit {
				return out
			}
			if matchHit(h, tokens) {
				out = append(out, h)
			}
		}
	}
	return out
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	tokens := searchTokens(r.URL.Query().Get("q"))
	if len(tokens) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"hits": []searchHit{}})
		return
	}
	limit := searchLimitOf(r.URL.Query().Get("limit"))
	byKind, err := s.searchCandidates(r.Context(), tokens)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": pickHits(byKind, tokens, limit)})
}

// likeArgs escapes the tokens for an ILIKE prefilter: the database narrows
// to rows that contain every token anywhere, and matchHit applies the
// word-start rule.
func likeArgs(tokens []string) []string {
	out := make([]string, len(tokens))
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	for i, t := range tokens {
		out[i] = r.Replace(bareToken(t))
	}
	return out
}

const searchFetch = 200

func (s *Server) searchCandidates(ctx context.Context, tokens []string) (map[string][]searchHit, error) {
	args := likeArgs(tokens)
	queries := map[string]string{
		"subject": `select 'subject', s.id::text, coalesce(nullif(s.name, ''), s.identifier, ''), coalesce(nullif(s.name, ''), s.identifier, ''),
			s.status, coalesce((select max(p.score_total)::float8 from reports p where p.subject_id = s.id)::text, ''), s.updated_at
			from subjects s where s.kind <> 'theme' and (select bool_and(concat_ws(' ', 'subject', s.id::text, s.name, s.identifier, s.status) ilike '%' || t || '%')
				from unnest($1::text[]) t)
			order by s.updated_at desc limit $2`,
		"bundle": `select 'bundle', b.id::text, b.id::text, coalesce(nullif(s.name, ''), s.identifier, 'n/a'), b.status,
			coalesce((select p.score_total::float8 from reports p where p.bundle_id = b.id order by p.created_at desc limit 1)::text, ''),
			coalesce(b.finished_at, b.started_at)
			from run_bundles b left join subjects s on s.id = b.subject_id
			where (select bool_and(concat_ws(' ', 'bundle', b.id::text, s.name, s.identifier, b.status) ilike '%' || t || '%') from unnest($1::text[]) t)
			order by coalesce(b.finished_at, b.started_at) desc limit $2`,
		"run": `select 'run', r.id::text, r.id::text, coalesce(nullif(s.name, ''), s.identifier, 'n/a'), r.status, coalesce(r.role, ''),
			coalesce(r.finished_at, r.started_at)
			from runs r left join run_bundles b on b.id = r.bundle_id left join subjects s on s.id = coalesce(r.subject_id, b.subject_id)
			where (select bool_and(concat_ws(' ', 'run', r.id::text, s.name, s.identifier, r.status, r.role) ilike '%' || t || '%') from unnest($1::text[]) t)
			order by coalesce(r.finished_at, r.started_at) desc limit $2`,
		"candidate": `select 'candidate', c.id::text, coalesce(nullif(c.symbol, ''), nullif(c.name, ''), c.identifier, ''),
			coalesce(nullif(c.symbol, ''), nullif(c.name, ''), c.identifier, ''),
			case when c.gate_passed is false then 'gate failed' when c.gate_passed then 'gate passed' else c.status end, '', c.last_seen
			from candidates c
			where (select bool_and(concat_ws(' ', 'candidate', c.id::text, c.symbol, c.name, c.identifier, c.status,
				case when c.gate_passed is false then 'gate failed' when c.gate_passed then 'gate passed' end) ilike '%' || t || '%') from unnest($1::text[]) t)
			order by c.last_seen desc limit $2`,
	}
	out := map[string][]searchHit{}
	for _, kind := range searchKinds {
		rows, err := s.pool.Query(ctx, queries[kind], args, searchFetch)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var h searchHit
			var figure string
			if err := rows.Scan(&h.Kind, &h.ID, &h.Label, &h.Subject, &h.Status, &figure, &h.updated); err != nil {
				rows.Close()
				return nil, err
			}
			out[kind] = append(out[kind], shapeHit(h, figure))
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// tickerLabel prints a symbol as "$PEPE"; names with spaces stay as they are.
func tickerLabel(s string) string {
	if s == "" {
		return "n/a"
	}
	if strings.HasPrefix(s, "$") || strings.ContainsAny(s, " ") || len(s) > 10 {
		return s
	}
	return "$" + strings.ToUpper(s)
}

// shapeHit sets the display label, the one figure and the href by kind.
func shapeHit(h searchHit, figure string) searchHit {
	short := func(id string) string {
		if len(id) > 12 {
			return id[:7]
		}
		return id
	}
	score := func() string {
		if f, err := strconv.ParseFloat(figure, 64); err == nil {
			return narrate.Score(f)
		}
		return "n/a"
	}
	switch h.Kind {
	case "subject":
		if h.Label == "" {
			h.Label = "n/a"
		}
		h.Subject = h.Label
		h.Detail = score()
		h.Href = "/assets/" + url.PathEscape(h.ID)
	case "bundle":
		h.Label = "#" + short(h.ID)
		h.Detail = score()
		h.Href = "/deep-dives/" + url.PathEscape(h.ID)
	case "run":
		h.Label = short(h.ID)
		h.Detail = figure
		if h.Detail == "" {
			h.Detail = "n/a"
		}
		h.Href = "/runs/" + url.PathEscape(h.ID)
	case "candidate":
		h.Label = tickerLabel(h.Label)
		h.Subject = h.Label
		h.Detail = "n/a"
		h.Href = "/ideas?pick=" + url.QueryEscape(h.ID)
	}
	return h
}
