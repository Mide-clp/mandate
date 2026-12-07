package research

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/admin"
)

// The door's sentences.
const (
	DoorSignedOut = "Sign in with a wallet to do this."
	DoorNotYours  = "There is nothing here."
	DoorClosed    = "This is not open on Mandate."
	DoorNothing   = "There is nothing here."
	DoorDown      = "Mandate could not reach its research just now. Try again in a minute."
	DoorForeign   = "That did not work. Reload the page and try again."
)

// Who says who sent a request.
type Who struct {
	// Signed is the signed-in wallet, or "".
	Signed string
	// Admin is true for a wallet that runs this Mandate.
	Admin bool
}

// Door is the one way from a browser to the research engine:
// /api/research/{rest} is passed to the engine's /api/{rest} as it is, with
// the query, and the engine's status and body come back as they are.
//
//   - GET /api/research/session answers {signed_in, writes_enabled} for
//     this browser; nothing else under session is served.
//   - GET /api/research/healthz is the engine's /healthz.
//   - A read of a coin's research (PublicRead) is open to anyone; a list
//     is open only when it names a wallet, coin, deep dive or run (Scoped).
//   - GET subjects?wallet= and bundles?wallet= are the engine's rows on
//     that wallet's researched coins only.
//   - A signed-in wallet may ask a question on a coin Mandate sent
//     (POST subjects/{id}/asks).
//   - Every other read and every other write is for an admin wallet. The
//     engine's write token is added here, for those writes only; a browser
//     never holds it, and its cookies and sign-in never reach the engine.
//   - A write that would add a coin outside Mandate's rules, or switch on
//     finding coins, themes or trading, is refused for everyone (Closed).
type Door struct {
	Seam *Seam
	// Who identifies the request; nil: everyone is signed out.
	Who func(r *http.Request) Who
	// SameOrigin says whether a write came from Mandate's own pages; nil:
	// not checked.
	SameOrigin func(r *http.Request) bool
	// Subjects are the engine's ids of a wallet's researched coins, from
	// what Mandate last read of the wallet (it reads nothing new). Nil:
	// the lists cannot be read by wallet.
	Subjects func(ctx context.Context, wallet string) []string
	// Asked is how many questions the wallet has asked today, and how many
	// it may. Nil: not said.
	Asked func(ctx context.Context, wallet string) (today, limit int, ok bool)
}

// byWallet serves GET subjects?wallet= and bundles?wallet=: the engine's
// own rows, only those on the wallet's researched coins, newest first.
func (d *Door) byWallet(w http.ResponseWriter, r *http.Request, rest string) {
	ctx := r.Context()
	ids := d.Subjects(ctx, r.URL.Query().Get("wallet"))
	out := []json.RawMessage{}
	switch rest {
	case "subjects":
		mine := map[string]bool{}
		for _, id := range ids {
			mine[id] = true
		}
		var rows []json.RawMessage
		if len(ids) > 0 {
			if err := d.Seam.call(ctx, readTimeout, http.MethodGet, "/api/subjects?limit=500", nil, &rows, http.StatusOK); err != nil {
				doorSay(w, http.StatusBadGateway, DoorDown)
				return
			}
		}
		for _, row := range rows {
			var k struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(row, &k) == nil && mine[k.ID] {
				out = append(out, row)
			}
		}
	case "bundles":
		type dated struct {
			row json.RawMessage
			at  string
		}
		var all []dated
		for _, id := range ids {
			var rows []json.RawMessage
			if err := d.Seam.call(ctx, readTimeout, http.MethodGet, "/api/bundles?subject_id="+url.QueryEscape(id), nil, &rows, http.StatusOK); err != nil {
				doorSay(w, http.StatusBadGateway, DoorDown)
				return
			}
			for _, row := range rows {
				var k struct {
					At string `json:"started_at"`
				}
				_ = json.Unmarshal(row, &k)
				all = append(all, dated{row, k.At})
			}
		}
		sort.SliceStable(all, func(i, j int) bool { return all[i].at > all[j].at })
		for _, a := range all {
			out = append(out, a.row)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// Prefix is where the door is served.
const Prefix = "/api/research/"

// PublicRead says whether GET {rest} is open to anyone: one coin's
// research, a deep dive, a report, a question, and the lists of those by
// coin. The live events, AI sessions (runs) and the engine's counts tell of
// every job and coin at once, so they are for admin wallets only.
func PublicRead(rest string) bool {
	if strings.HasSuffix(rest, "/retry") || strings.HasSuffix(rest, "/cost") {
		return false // what a coin's research cost is for admin wallets
	}
	switch rest {
	case "healthz", "bundles", "evidence", "reports", "thesis/states", "subjects":
		return true
	}
	for _, pre := range []string{"subjects/", "reports/", "bundles/", "asks/", "thesis/",
		"portfolio/price-history/", "portfolio/assets/", "portfolio/positions/"} {
		if strings.HasPrefix(rest, pre) && len(rest) > len(pre) {
			return true
		}
	}
	return false
}

// Scoped says whether a read of {rest} names what it is about. A list is
// open only with a filter the engine or the door applies (a wallet, a
// coin, a run); every coin at once is for admin wallets.
func Scoped(rest string, q url.Values) bool {
	has := func(k string) bool { return strings.TrimSpace(q.Get(k)) != "" }
	switch rest {
	case "subjects":
		return has("wallet") // filtered here (byWallet)
	case "bundles":
		return has("wallet") || has("subject_id")
	case "evidence":
		return has("run_id") || has("subject_id")
	case "reports":
		return has("subject_id")
	case "thesis":
		return false // the engine lists this whole
	}
	return true
}

// Closed says whether a write to {rest} is refused for everyone: Mandate
// alone sends coins to the engine (inside its rules and daily count), and
// it never finds coins, follows themes or trades.
func Closed(rest string) bool {
	for _, pre := range []string{"session", "watchlists", "watchlist-items", "themes", "theme-categories", "lead", "candidates",
		"picks", "signoff", "trading", "platform/apps", "portfolio/holdings", "portfolio/portfolios"} {
		if rest == pre || strings.HasPrefix(rest, pre+"/") {
			return true
		}
	}
	return false
}

// askOn returns the subject of POST subjects/{id}/asks, or "".
func askOn(method, rest string) string {
	if method != http.MethodPost || !strings.HasPrefix(rest, "subjects/") || !strings.HasSuffix(rest, "/asks") {
		return ""
	}
	id := strings.TrimSuffix(strings.TrimPrefix(rest, "subjects/"), "/asks")
	if id == "" || strings.Contains(id, "/") {
		return ""
	}
	return id
}

// Knows says whether Mandate sent the subject to the engine.
func (s *Seam) Knows(ctx context.Context, subjectID string) bool {
	if s == nil || s.cfg.Pool == nil || subjectID == "" {
		return false
	}
	var n int
	err := s.cfg.Pool.QueryRow(ctx, `select count(*) from mandate.research_subject where subject_id = $1`, subjectID).Scan(&n)
	return err == nil && n > 0
}

// Handler serves the door.
func (d *Door) Handler() http.Handler {
	base, err := url.Parse(strings.TrimRight(d.Seam.cfg.BaseURL, "/"))
	if err != nil || base.Host == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { doorSay(w, http.StatusServiceUnavailable, DoorDown) })
	}
	type ctxKey struct{}
	type target struct {
		path  string
		write bool
		admin bool
		// asker and askOn: a question being asked, to keep whose it is
		asker, askOn string
		// own, when set, are the asker's own questions: the only ones a
		// wallet that is not an admin reads in a coin's list
		own map[string]bool
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			t := pr.In.Context().Value(ctxKey{}).(target)
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = base.Scheme, base.Host, base.Host
			pr.Out.URL.Path, pr.Out.URL.RawPath = t.path, ""
			q := pr.In.URL.Query()
			q.Del("wallet") // a wallet's address never reaches the engine
			pr.Out.URL.RawQuery = q.Encode()
			// nothing of the browser's sign-in reaches the engine
			h := http.Header{}
			for _, k := range []string{"Accept", "Content-Type", "Content-Length", "Last-Event-ID", "Cache-Control", "If-None-Match"} {
				if v := pr.In.Header.Get(k); v != "" {
					h.Set(k, v)
				}
			}
			if t.write {
				if tok := d.Seam.token(); tok != "" {
					h.Set("Authorization", "Bearer "+tok)
				}
			}
			pr.Out.Header = h
		},
		FlushInterval: -1, // live events go out as they come
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			resp.Header.Del("Access-Control-Allow-Origin")
			resp.Header.Del("Access-Control-Allow-Credentials")
			// costs, AI models and the engine's own errors are for admin
			// wallets only
			t, _ := resp.Request.Context().Value(ctxKey{}).(target)
			if t.askOn != "" && resp.StatusCode >= 200 && resp.StatusCode < 300 {
				d.Seam.noteAsk(resp.Request.Context(), askIDOf(resp), t.askOn, t.asker)
			}
			if !t.admin || t.own != nil {
				return plainResponse(resp, t.own)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() != nil {
				return // the reader went away
			}
			log.Printf("research: door: %s", clients.RedactText(err.Error()))
			doorSay(w, http.StatusBadGateway, DoorDown)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, Prefix) || path.Clean(p) != p || strings.Contains(p, "..") || strings.ContainsAny(p, "\\%") {
			doorSay(w, http.StatusNotFound, DoorNothing)
			return
		}
		rest := strings.TrimPrefix(p, Prefix)
		var who Who
		if d.Who != nil {
			who = d.Who(r)
		}
		read := r.Method == http.MethodGet || r.Method == http.MethodHead
		if rest == "recent" && read {
			d.recent(w, r)
			return
		}
		if rest == "session" && read {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			// signed_in: any signed-in wallet (it may ask a question); admin: an
			// admin wallet (every other change)
			out := map[string]any{"signed_in": who.Signed != "", "admin": who.Admin, "writes_enabled": d.Seam.token() != ""}
			if d.Asked != nil && who.Signed != "" {
				if n, lim, ok := d.Asked(r.Context(), who.Signed); ok {
					out["asks_today"], out["asks_limit"] = n, lim
				}
			}
			_ = json.NewEncoder(w).Encode(out)
			return
		}
		if read && d.Subjects != nil && (rest == "subjects" || rest == "bundles") && r.URL.Query().Get("wallet") != "" {
			d.byWallet(w, r, rest)
			return
		}
		switch {
		case read && (who.Admin || (PublicRead(rest) && Scoped(rest, r.URL.Query()))):
		case read:
			// a read only an admin wallet may make: as if it did not exist
			doorSay(w, http.StatusNotFound, DoorNothing)
			return
		case r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch && r.Method != http.MethodDelete:
			doorSay(w, http.StatusMethodNotAllowed, DoorNothing)
			return
		case !who.Admin && askOn(r.Method, rest) == "":
			// every change but a question is an admin wallet's: as if it did not exist
			doorSay(w, http.StatusNotFound, DoorNothing)
			return
		case Closed(rest):
			doorSay(w, http.StatusForbidden, DoorClosed)
			return
		case d.SameOrigin != nil && !d.SameOrigin(r):
			doorSay(w, http.StatusForbidden, DoorForeign)
			return
		case who.Admin:
		case who.Signed == "":
			doorSay(w, http.StatusUnauthorized, DoorSignedOut)
			return
		case d.Seam.Knows(r.Context(), askOn(r.Method, rest)):
		default:
			doorSay(w, http.StatusForbidden, DoorNotYours)
			return
		}
		t := target{path: "/api/" + rest, write: !read, admin: who.Admin}
		if sub := askOn(r.Method, rest); sub != "" {
			t.asker, t.askOn = who.Signed, sub
		}
		// a question is its asker's own, for an admin wallet too: only the
		// console asks for every wallet's, with all=1
		every := false
		if q := r.URL.Query(); q.Has("all") {
			every = who.Admin && q.Get("all") == "1"
			q.Del("all")
			r.URL.RawQuery = q.Encode()
		}
		if read && !every {
			if id, ok := strings.CutPrefix(rest, "asks/"); ok && !d.Seam.AsksOf(r.Context(), who.Signed, "")[id] {
				doorSay(w, http.StatusNotFound, DoorNothing)
				return
			}
			if sub, ok := strings.CutPrefix(rest, "subjects/"); ok && strings.HasSuffix(sub, "/asks") {
				t.own = d.Seam.AsksOf(r.Context(), who.Signed, strings.TrimSuffix(sub, "/asks"))
			}
		}
		if rest == "healthz" {
			t.path = "/healthz"
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, t)))
	})
}

func doorSay(w http.ResponseWriter, code int, sentence string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(said(sentence))
}

// OpenAsks switches on the engine's answering of questions when it is off
// (the engine ships with it off). Each question is still inside the
// engine's own cost limit, the day's AI allowance and a wallet's questions
// a day. It needs the write token.
func (s *Seam) OpenAsks(ctx context.Context) error {
	if s == nil || s.token() == "" {
		return ErrOff
	}
	var got struct {
		Sections []struct {
			Knobs []struct {
				Key   string `json:"key"`
				Value any    `json:"value"`
			} `json:"knobs"`
		} `json:"sections"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/settings/knobs", nil, &got, http.StatusOK); err != nil {
		return err
	}
	for _, sec := range got.Sections {
		for _, k := range sec.Knobs {
			if on, _ := k.Value.(bool); k.Key == "asks_enabled" && on {
				return nil
			}
		}
	}
	return s.call(ctx, writeTimeout, http.MethodPut, "/api/settings/knobs/asks_enabled",
		map[string]any{"value": true, "actor": "mandate", "reason": "questions are open to signed-in wallets"}, nil, http.StatusOK)
}

// Stages says which of the engine's stages are paused ("all" among them).
func (s *Seam) Stages(ctx context.Context) (map[string]bool, error) {
	if s == nil {
		return nil, ErrOff
	}
	var got struct {
		All struct {
			Paused bool `json:"paused"`
		} `json:"all"`
		Stages []struct {
			Key    string `json:"key"`
			Paused bool   `json:"paused"`
		} `json:"stages"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/controls", nil, &got, http.StatusOK); err != nil {
		return nil, err
	}
	out := map[string]bool{"all": got.All.Paused}
	for _, st := range got.Stages {
		out[st.Key] = st.Paused
	}
	return out, nil
}

// SetStage pauses or resumes one of the engine's stages; what is running
// finishes. It needs the write token.
func (s *Seam) SetStage(ctx context.Context, stage string, paused bool) error {
	if s == nil || s.token() == "" {
		return ErrOff
	}
	verb := "resume"
	if paused {
		verb = "pause"
	}
	return s.call(ctx, writeTimeout, http.MethodPost, "/api/controls/"+url.PathEscape(stage)+"/"+verb, map[string]string{"note": "from Running Mandate"}, nil, http.StatusOK)
}

// Money is what the engine spent on AI today and its day's limit, in USD.
func (s *Seam) Money(ctx context.Context) (spent, limit float64, err error) {
	if s == nil {
		return 0, 0, ErrOff
	}
	var got struct {
		Spent  json.Number `json:"spent_today"`
		Budget json.Number `json:"budget_today"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/money/home", nil, &got, http.StatusOK); err != nil {
		return 0, 0, err
	}
	spent, _ = got.Spent.Float64()
	limit, _ = got.Budget.Float64()
	return spent, limit, nil
}

// SpentToday is what the engine spent on AI in the UTC day of now, in USD.
func (s *Seam) SpentToday(ctx context.Context, now time.Time) (float64, error) {
	if s == nil {
		return 0, ErrOff
	}
	var got struct {
		ByDay []struct {
			Day string      `json:"day"`
			USD json.Number `json:"usd"`
		} `json:"by_day"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/spend", nil, &got, http.StatusOK); err != nil {
		return 0, err
	}
	today := now.UTC().Format("2006-01-02")
	for _, d := range got.ByDay {
		if strings.HasPrefix(d.Day, today) {
			v, _ := d.USD.Float64()
			return v, nil
		}
	}
	return 0, nil
}

// Queue is the engine's work that is running or waiting, in Mandate's words.
func (s *Seam) Queue(ctx context.Context) ([]admin.Job, error) {
	if s == nil {
		return nil, ErrOff
	}
	type job struct {
		Kind      string    `json:"kind"`
		Subject   string    `json:"subject"`
		CreatedAt time.Time `json:"created_at"`
	}
	var got struct {
		Running []job `json:"running"`
		Next    []job `json:"next"`
		Waiting []job `json:"waiting"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/queue", nil, &got, http.StatusOK); err != nil {
		return nil, err
	}
	var out []admin.Job
	add := func(js []job, words string) {
		for _, j := range js {
			name, ok := map[string]string{"research": "Deep dive", "ask": "Question", "asset_ask": "Question"}[j.Kind]
			if !ok {
				continue // the engine's own upkeep is not shown
			}
			coin := j.Subject
			if len(coin) > 12 {
				coin = Short(coin)
			}
			out = append(out, admin.Job{Job: name, Coin: coin, AskedAt: j.CreatedAt.UTC(), StateWords: words})
		}
	}
	add(got.Running, "Running")
	add(got.Next, "Next in line")
	add(got.Waiting, waitingWords)
	return out, nil
}

// not yet tried, so not a retry
const waitingWords = "Waiting to start"

// said is a refusal's body: the sentence, under both names the pages read.
func said(sentence string) map[string]string {
	return map[string]string{"error": sentence, "sentence": sentence}
}
