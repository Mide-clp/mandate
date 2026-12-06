package thesis

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/social"
)

// CoinGecko is the reads the worker may ask the core to make (cg.Client).
type CoinGecko interface {
	Get(ctx context.Context, endpoint, path string, query url.Values) (cg.Answer, error)
	Live() bool
}

// Service is the thesis engine's core side.
type Service struct {
	DB     DB
	Notes  *notes.Service
	CG     CoinGecko
	Killed func(ctx context.Context) bool
	Now    func() time.Time
	// Policy is the active model policy handed to the worker with an AI job.
	Policy func(ctx context.Context) any
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// QueueFactPack starts a note's pipeline: its coin's fact pack, then the
// thesis build that writes the note (notes.ThesisQueue).
func (s *Service) QueueFactPack(ctx context.Context, noteID int64, t notes.Token) error {
	subject := map[string]any{"mint": t.Mint, "coin_id": t.CoinID, "symbol": t.Symbol, "name": t.Name, "note_id": noteID,
		"then": ThesisBuild}
	_, _, err := s.DB.Queue(ctx, FactPack, t.Mint, &noteID, subject, s.now())
	return err
}

// The CoinGecko reads the worker may ask for, by endpoint template. Each is
// a GET under /api/v3; any other path is refused.
var cgRoutes = []struct {
	Endpoint string
	Path     *regexp.Regexp
}{
	{"/coins/{id}", regexp.MustCompile(`^/api/v3/coins/[a-z0-9-]{1,80}$`)},
	{"/coins/{id}/market_chart", regexp.MustCompile(`^/api/v3/coins/[a-z0-9-]{1,80}/market_chart$`)},
	{"/coins/{id}/contract/{contract_address}", regexp.MustCompile(`^/api/v3/coins/solana/contract/[1-9A-HJ-NP-Za-km-z]{32,44}$`)},
	{"/search", regexp.MustCompile(`^/api/v3/search$`)},
	{"/global", regexp.MustCompile(`^/api/v3/global$`)},
	{"/onchain/networks/solana/tokens/{address}/info", regexp.MustCompile(`^/api/v3/onchain/networks/solana/tokens/[1-9A-HJ-NP-Za-km-z]{32,44}/info$`)},
	{"/onchain/networks/solana/tokens/{address}/pools", regexp.MustCompile(`^/api/v3/onchain/networks/solana/tokens/[1-9A-HJ-NP-Za-km-z]{32,44}/pools$`)},
	{"/onchain/networks/solana/tokens/{address}/top_holders", regexp.MustCompile(`^/api/v3/onchain/networks/solana/tokens/[1-9A-HJ-NP-Za-km-z]{32,44}/top_holders$`)},
}

// cgEndpoint is the template a path matches, or "".
func cgEndpoint(path string) string {
	for _, r := range cgRoutes {
		if r.Path.MatchString(path) {
			return r.Endpoint
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, code int, kind, sentence string) {
	writeJSON(w, code, map[string]string{"error": kind, "sentence": sentence})
}

func oops(w http.ResponseWriter, err error) {
	log.Printf("thesis: %s", clients.RedactText(err.Error()))
	problem(w, http.StatusInternalServerError, "server", "Something went wrong.")
}

func read(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20))
	return dec.Decode(v)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusBadRequest, "bad_id", "The id is a number.")
		return 0, false
	}
	return id, true
}

// Internal adds the worker's routes (behind the internal token):
//
//	POST /internal/thesis/claim               the oldest due job, with what it needs
//	POST /internal/thesis/jobs/{id}/finish    done, failed or retry, with its result
//	POST /internal/thesis/coingecko           one CoinGecko read, on the notes' daily ceiling
//	POST /internal/thesis/packs               a coin's fact pack; its facts become the note's
//	GET  /internal/thesis/packs/{mint}        the coin's pack built within max_age_hours (36)
//	GET  /internal/thesis/theses/{mint}       the coin's theses, newest first, with breaks
//	GET  /internal/thesis/active              every active thesis with its conditions
//	POST /internal/thesis/theses              a frozen thesis; writes its note
//	POST /internal/thesis/theses/{id}/checks  one predicate check pass over a thesis
//	POST /internal/thesis/reviews             a book review
//	GET  /internal/thesis/social/{coin_id}    the coin's stored daily social readings (days, 30)
func (s *Service) Internal(mux *http.ServeMux) {
	mux.HandleFunc("POST /internal/thesis/claim", s.claim)
	mux.HandleFunc("POST /internal/thesis/jobs/{id}/finish", s.finish)
	mux.HandleFunc("POST /internal/thesis/coingecko", s.coingecko)
	mux.HandleFunc("POST /internal/thesis/packs", s.savePack)
	mux.HandleFunc("GET /internal/thesis/packs/{mint}", s.getPack)
	mux.HandleFunc("GET /internal/thesis/theses/{mint}", s.versions)
	mux.HandleFunc("GET /internal/thesis/active", s.active)
	mux.HandleFunc("POST /internal/thesis/theses", s.saveThesis)
	mux.HandleFunc("POST /internal/thesis/theses/{id}/checks", s.checks)
	mux.HandleFunc("POST /internal/thesis/reviews", s.saveReview)
	mux.HandleFunc("GET /internal/thesis/social/{coin_id}", s.social)
}

// social hands the fact pack the coin's stored Telegram and Discord
// readings (internal/social takes one a day); the pack never reads those
// services itself.
func (s *Service) social(w http.ResponseWriter, r *http.Request) {
	days := 30
	if v, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && v > 0 {
		days = min(v, 120)
	}
	rs, err := social.Readings(r.Context(), s.DB.Pool, r.PathValue("coin_id"), days)
	if err != nil {
		oops(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"readings": rs})
}

func (s *Service) claim(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if s.Killed != nil && s.Killed(ctx) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	left := 0.0
	if s.Notes != nil {
		left = s.Notes.BudgetLeft(ctx)
	}
	// The worker may name the kinds it takes (one that makes no AI call
	// names fact_pack only); the AI kinds wait while the limit is spent.
	var in struct {
		Kinds []string `json:"kinds"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
	want := map[string]bool{}
	for _, k := range in.Kinds {
		want[k] = true
	}
	var kinds []string
	for _, k := range Kinds {
		if (len(want) == 0 || want[k]) && (!AIKinds[k] || left > 0) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	j, err := s.DB.Claim(ctx, kinds, s.now())
	if errors.Is(err, ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		oops(w, err)
		return
	}
	if AIKinds[j.Kind] && j.NoteID != nil && s.Notes != nil {
		// this note's own room: the day's limit and the note's cap
		left = s.Notes.NoteLeft(ctx, *j.NoteID)
	}
	out := map[string]any{"job": j, "budget_left_usd": left}
	if AIKinds[j.Kind] && s.Policy != nil {
		out["model_policy"] = s.Policy(ctx)
	}
	if j.NoteID != nil && s.Notes != nil {
		if n, err := s.Notes.DB.Note(ctx, *j.NoteID); err == nil {
			out["note"] = map[string]any{"id": n.ID, "token": n.Token, "status": n.Status, "benchmark": notes.BenchmarkFor(n.Token),
				"horizon_days": notes.HorizonDays, "band_points": notes.BandPoints}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) finish(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status      string          `json:"status"`
		Result      json.RawMessage `json:"result"`
		Error       string          `json:"error"`
		WaitSeconds int             `json:"wait_seconds"`
	}
	if err := read(r, &in); err != nil || (in.Status != "done" && in.Status != "failed" && in.Status != "retry") {
		problem(w, http.StatusBadRequest, "bad_body", "Send status done, failed or retry.")
		return
	}
	ctx := r.Context()
	j, err := s.DB.Job(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			problem(w, http.StatusNotFound, "not_found", "There is no such job.")
			return
		}
		oops(w, err)
		return
	}
	wait := time.Duration(min(max(in.WaitSeconds, 60), 6*3600)) * time.Second
	var result any
	if len(in.Result) > 0 {
		result = in.Result
	}
	if err := s.DB.Finish(ctx, id, in.Status, result, in.Error, wait, s.now()); err != nil {
		if errors.Is(err, ErrNotFound) {
			problem(w, http.StatusConflict, "not_running", "This job is not running.")
			return
		}
		oops(w, err)
		return
	}
	// A note whose pipeline failed ends as failed, with the reason kept.
	if in.Status == "failed" && j.NoteID != nil && s.Notes != nil && (j.Kind == FactPack || j.Kind == ThesisBuild) {
		why := strings.TrimSpace(in.Error)
		if why == "" {
			why = "The thesis could not be written."
		}
		if err := s.Notes.FailNote(ctx, *j.NoteID, why, ""); err != nil {
			log.Printf("thesis: note %d: %s", *j.NoteID, err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Service) coingecko(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path  string            `json:"path"`
		Query map[string]string `json:"query"`
	}
	if err := read(r, &in); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send a path and its query.")
		return
	}
	endpoint := cgEndpoint(in.Path)
	if endpoint == "" {
		problem(w, http.StatusBadRequest, "not_allowed", "That read is not one the worker may ask for.")
		return
	}
	if s.CG == nil || !s.CG.Live() {
		problem(w, http.StatusServiceUnavailable, "no_key", "CoinGecko cannot be read now.")
		return
	}
	q := url.Values{}
	for k, v := range in.Query {
		q.Set(k, v)
	}
	a, err := s.CG.Get(r.Context(), endpoint, in.Path, q)
	if err != nil && a.Status == 0 {
		if strings.Contains(err.Error(), "used") {
			problem(w, http.StatusTooManyRequests, "limit", "No more CoinGecko reads today.")
			return
		}
		problem(w, http.StatusBadGateway, "unavailable", clients.RedactText(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": a.Status, "url": a.URL, "hash": a.Hash, "fetched_at": a.FetchedAt,
		"body": json.RawMessage(validJSON(a.Body))})
}

func validJSON(b []byte) []byte {
	if len(b) == 0 || !json.Valid(b) {
		return []byte("null")
	}
	return b
}

// PackFact is one valued field of a pack, as the note cites it.
type PackFact struct {
	Key          string   `json:"key"`
	Label        string   `json:"label"`
	Value        *float64 `json:"value"`
	Text         *string  `json:"text"`
	Unit         string   `json:"unit"`
	Display      string   `json:"display"`
	Source       string   `json:"source"`
	AsOf         string   `json:"as_of"`
	ResponseHash string   `json:"response_hash"`
	JSONPath     string   `json:"json_path"`
	Formula      string   `json:"formula"`
}

// sourceKind is the analyst_fact source of a pack field's source line.
func sourceKind(f PackFact) string {
	src := strings.ToLower(f.Source)
	switch {
	case f.ResponseHash != "" || strings.Contains(src, "coingecko"):
		return "coingecko"
	case strings.Contains(src, "llama"):
		return "defillama"
	case strings.Contains(src, "alternative.me"):
		return "alternative_me"
	case strings.Contains(src, "github"):
		return "github"
	case strings.Contains(src, "rss") || strings.Contains(src, "news"):
		return "news"
	}
	return "derived"
}

func (s *Service) savePack(w http.ResponseWriter, r *http.Request) {
	var in struct {
		JobID        *int64          `json:"job_id"`
		Mint         string          `json:"mint"`
		CoinID       string          `json:"coin_id"`
		Pack         json.RawMessage `json:"pack"`
		FactHash     string          `json:"fact_hash"`
		TriggerHash  string          `json:"trigger_hash"`
		BuildSeconds *float64        `json:"build_seconds"`
		Coverage     json.RawMessage `json:"coverage"`
		Failures     json.RawMessage `json:"failures"`
		Changed      bool            `json:"changed"`
		Diff         json.RawMessage `json:"diff"`
		Facts        []PackFact      `json:"facts"`
	}
	if err := read(r, &in); err != nil || in.Mint == "" || len(in.Pack) == 0 || !json.Valid(in.Pack) {
		problem(w, http.StatusBadRequest, "bad_body", "Send the mint and its pack.")
		return
	}
	ctx := r.Context()
	var job *Job
	if in.JobID != nil {
		if j, err := s.DB.Job(ctx, *in.JobID); err == nil {
			job = &j
		}
	}
	ids := map[string]int64{}
	var noteFacts []int64
	if s.Notes != nil {
		for _, f := range in.Facts {
			if f.Key == "" || (f.Value == nil && f.Text == nil) {
				continue
			}
			at, err := time.Parse(time.RFC3339, f.AsOf)
			if err != nil {
				at = s.now()
			}
			got, err := s.Notes.DB.AddFact(ctx, in.Mint, notes.Fact{Measure: f.Key, Name: f.Key, Label: f.Label, Value: f.Value, Text: f.Text,
				Unit: f.Unit, Display: f.Display, AsOf: at, Source: sourceKind(f), ResponseHash: f.ResponseHash, JSONPath: f.JSONPath,
				Formula: strings.TrimSpace(f.Formula + " " + f.Source)})
			if err != nil {
				oops(w, err)
				return
			}
			ids[f.Key] = got.ID
			noteFacts = append(noteFacts, got.ID)
		}
	}
	if err := s.DB.SavePack(ctx, in.Mint, in.CoinID, in.JobID, in.Pack, in.FactHash, in.TriggerHash, in.BuildSeconds, in.Coverage,
		in.Failures, in.Changed, in.Diff, ids); err != nil {
		oops(w, err)
		return
	}
	out := map[string]any{"ok": true, "fact_ids": ids}
	// A note's pack: its facts join the note and its thesis build follows.
	if job != nil && job.NoteID != nil && s.Notes != nil {
		if err := s.Notes.DB.AppendFacts(ctx, *job.NoteID, noteFacts); err != nil {
			oops(w, err)
			return
		}
		var subj map[string]any
		_ = json.Unmarshal(job.Subject, &subj)
		if then, _ := subj["then"].(string); then == ThesisBuild {
			delete(subj, "then")
			if id, ok, err := s.DB.Queue(ctx, ThesisBuild, in.Mint, job.NoteID, subj, s.now()); err != nil {
				oops(w, err)
				return
			} else if ok {
				out["queued"] = id
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) getPack(w http.ResponseWriter, r *http.Request) {
	hours := 36.0
	if v, err := strconv.ParseFloat(r.URL.Query().Get("max_age_hours"), 64); err == nil && v > 0 {
		hours = v
	}
	p, err := s.DB.StoredPack(r.Context(), r.PathValue("mint"), time.Duration(hours*float64(time.Hour)))
	if errors.Is(err, ErrNotFound) {
		problem(w, http.StatusNotFound, "not_found", "No fresh pack for this coin.")
		return
	}
	if err != nil {
		oops(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Service) versions(w http.ResponseWriter, r *http.Request) {
	vs, err := s.DB.Versions(r.Context(), r.PathValue("mint"))
	if err != nil {
		oops(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": vs})
}

func (s *Service) active(w http.ResponseWriter, r *http.Request) {
	ts, err := s.DB.Active(r.Context(), r.URL.Query().Get("mint"))
	if err != nil {
		oops(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"theses": ts})
}

func (s *Service) saveThesis(w http.ResponseWriter, r *http.Request) {
	var in struct {
		NewThesis
		Note *notes.ThesisAnswer `json:"note"`
	}
	if err := read(r, &in); err != nil || in.Mint == "" || len(in.Predicates) == 0 {
		problem(w, http.StatusBadRequest, "bad_body", "Send the mint, the thesis and its conditions.")
		return
	}
	ctx := r.Context()
	id, version, err := s.DB.SaveThesis(ctx, in.NewThesis)
	if err != nil {
		oops(w, err)
		return
	}
	out := map[string]any{"ok": true, "id": id, "version": version}
	if in.NoteID != nil && in.Note != nil && s.Notes != nil {
		res, err := s.Notes.FinishThesis(ctx, *in.NoteID, *in.Note)
		if err != nil {
			oops(w, err)
			return
		}
		out["note"] = res
		if res.OK {
			if cids, err := s.Notes.DB.ConditionIDs(ctx, *in.NoteID); err == nil {
				link := map[string]int64{}
				for i, c := range in.Note.Conditions {
					if cid, ok := cids[i+1]; ok && c.PredicateID != "" {
						link[c.PredicateID] = cid
					}
				}
				if err := s.DB.LinkConditions(ctx, id, link); err != nil {
					oops(w, err)
					return
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) checks(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Checks []Check `json:"checks"`
	}
	if err := read(r, &in); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send the checks.")
		return
	}
	ctx := r.Context()
	at := s.now()
	conds, err := s.DB.RecordChecks(ctx, id, in.Checks, at)
	if err != nil {
		oops(w, err)
		return
	}
	if s.Notes != nil {
		for cid, c := range conds {
			if err := s.Notes.DB.AddReading(ctx, cid, nil, c.Value, nil, notes.StateOf(c.State), c.Why, at); err != nil {
				oops(w, err)
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "readings": len(conds)})
}

func (s *Service) saveReview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		JobID  *int64          `json:"job_id"`
		Review json.RawMessage `json:"review"`
	}
	if err := read(r, &in); err != nil || len(in.Review) == 0 || !json.Valid(in.Review) {
		problem(w, http.StatusBadRequest, "bad_body", "Send the review.")
		return
	}
	id, err := s.DB.SaveReview(r.Context(), in.JobID, in.Review)
	if err != nil {
		oops(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

// QueueDaily queues one predicate check for each coin with an active
// thesis that has none today, and returns how many it queued.
func (s *Service) QueueDaily(ctx context.Context) (int, error) {
	day := s.now().Truncate(24 * time.Hour)
	done, err := s.DB.CheckedToday(ctx, day)
	if err != nil {
		return 0, err
	}
	ts, err := s.DB.Active(ctx, "")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, t := range ts {
		if done[t.Mint] {
			continue
		}
		if _, ok, err := s.DB.Queue(ctx, PredicateCheck, t.Mint, t.NoteID, map[string]any{"mint": t.Mint, "thesis_id": t.ID}, s.now()); err != nil {
			return n, err
		} else if ok {
			n++
		}
		done[t.Mint] = true
	}
	return n, nil
}

// QueueReview queues a book review when none ran in the last week.
func (s *Service) QueueReview(ctx context.Context) (bool, error) {
	if _, at, err := s.DB.LatestReview(ctx); err == nil && s.now().Sub(at) < 7*24*time.Hour {
		return false, nil
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return false, err
	}
	ts, err := s.DB.Active(ctx, "")
	if err != nil || len(ts) == 0 {
		return false, err
	}
	_, ok, err := s.DB.Queue(ctx, BookReview, "watchset", nil, map[string]any{"book": "watchset"}, s.now())
	return ok, err
}
