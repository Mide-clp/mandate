package api

// The platform's own routes, served by the research core until a separate
// platform service is worth its cost:
//
//	GET  /api/platform/apps                     the switcher contract (no token)
//	GET  /api/platform/settings/schema?app=     an app's settings schema, as the app registered it
//	GET  /api/platform/settings?app=            an app's segment: plain keys and its versioned key
//	PUT  /api/platform/settings/{key}           one plain key {value, note?}
//	POST /api/platform/settings/{key}           the next version of a versioned key (meme.rails) {value, note}
//	/meme, /meme/*                              Memecoin app and its API, proxied to meme-core
//
// GET /api/confirm/meme.budget is the platform's confirm for a raise saved
// here; every other /api/confirm/meme.* is meme-core's (its tokens live in
// its process) and is proxied there (kill.go). Nothing here reads the desk's
// schema meme: the segment lives in schema platform, and the desk's state
// comes from meme-core's own /healthz through the proxy.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/research/platform/go/confirm"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// ConfirmMemeBudget is the confirm action a raise of a Memecoin app setting
// needs; ConfirmResume is the platform's resume.
const (
	ConfirmMemeBudget = "meme.budget"
	ConfirmResume     = "platform.resume"
)

// memeCoreURL is where the proxy finds meme-core (MEME_CORE_URL, default the
// compose service on the meme network).
func memeCoreURL() *url.URL {
	raw := os.Getenv("MEME_CORE_URL")
	if raw == "" {
		raw = "http://meme-core:8797"
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}
	return u
}

// schemaDir is where apps' settings schemas are registered
// (PLATFORM_SCHEMAS_DIR, default /platform/schemas): <app>.settings.schema.json.
func schemaDir() string {
	if d := os.Getenv("PLATFORM_SCHEMAS_DIR"); d != "" {
		return d
	}
	return "/platform/schemas"
}

// segmentApps are the apps whose settings live in schema platform (the
// research app's stay in public.settings).
var segmentApps = map[string]string{"meme": "Memecoin app"}

func (s *Server) platformRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/platform/apps", s.platformApps)
	mux.HandleFunc("GET /api/platform/settings/schema", s.platformSettingsSchema)
	mux.HandleFunc("GET /api/platform/settings", s.platformSettings)
	mux.HandleFunc("PUT /api/platform/settings/{key}", s.putPlatformSetting)
	mux.HandleFunc("POST /api/platform/settings/{key}", s.postPlatformVersion)
	mux.Handle("/meme", s.memeProxy())
	mux.Handle("/meme/", s.memeProxy())
}

// ---- the switcher contract --------------------------------------------------

type platformApp struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Line  string `json:"line"`
	Href  string `json:"href"`
	State string `json:"state"`
	// Reachable is false when the app's health route did not answer; its
	// state then reads stopped.
	Reachable bool `json:"reachable"`
}

// platformServiceLinks are the neutral platform pages; the old paths
// redirect to them.
var platformServiceLinks = []map[string]string{
	{"id": "alerts", "name": "Notifications", "href": "/platform/notifications"},
	{"id": "settings", "name": "Settings", "href": "/platform/settings"},
	{"id": "money", "name": "Spend by app", "href": "/platform/spend"},
	{"id": "keys", "name": "Keys and models", "href": "/platform/settings#platform"},
}

// platformHome is the platform's own page: every app, the kill switch and
// the way to each platform page.
var platformHome = map[string]string{"name": "Platform", "href": "/platform"}

// memeState asks meme-core's /healthz for the state word (stopped, halted,
// paper, live); the research core never reads schema meme.
func memeState(ctx context.Context) (string, bool) {
	u := memeCoreURL()
	if u == nil {
		return "stopped", false
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.JoinPath("/healthz").String(), nil)
	if err != nil {
		return "stopped", false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "stopped", false
	}
	defer resp.Body.Close()
	var body struct {
		State string `json:"state"`
	}
	if json.NewDecoder(resp.Body).Decode(&body) != nil || body.State == "" {
		return "stopped", false
	}
	switch body.State {
	case "running", "halted", "stopped", "paper", "live":
		return body.State, true
	}
	return "stopped", false
}

func (s *Server) platformApps(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	killed := s.killState(ctx)
	var since *time.Time
	if killed {
		var t time.Time
		if s.pool.QueryRow(ctx, `select ts from events where app = 'research' and verb = 'stopped' and entity_id = 'kill_switch' order by seq desc limit 1`).Scan(&t) == nil {
			since = &t
		}
	}
	research := "running"
	if killed {
		research = "stopped"
	}
	meme, ok := memeState(ctx)
	bell := map[string]any{"count": 0}
	if c, err := notify.CountApp(ctx, s.pool, events.AppAll); err == nil {
		bell = map[string]any{"count": c.Unread, "by_app": c.ByApp}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apps": []platformApp{
			{ID: "research", Name: "Research", Line: "equities and crypto research", Href: "/", State: research, Reachable: true},
			{ID: "meme", Name: "Memecoin app", Line: "memecoins, paper trading", Href: "/meme/", State: meme, Reachable: ok},
		},
		"services": platformServiceLinks,
		"platform": platformHome,
		"bell":     bell,
		"kill":     map[string]any{"stopped": killed, "since": since},
		"source":   "platform",
	})
}

// ---- the proxy to meme-core ---------------------------------------------------

// memeProxy forwards /meme/* (Memecoin app, its API, its stream) to meme-core,
// path unchanged (meme-core serves /meme/... as /...). Writes have passed the
// platform guard already; a write signed in by the console's session (no
// bearer) is sent on with the operator's bearer, so one sign-in covers both
// apps. The session cookie itself never leaves this process.
func (s *Server) memeProxy() http.Handler {
	return s.proxyTo(func(r *http.Request) {})
}

func (s *Server) guardPassed(r *http.Request) bool { return s.guard.Passed(r) }

// memeConfirmProxy sends GET /api/confirm/meme.* on to meme-core with the
// operator's bearer, after the write rule (guard.Check) let the request
// through; a request that fails it is refused here and never reaches the
// desk.
func (s *Server) memeConfirmProxy() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d := s.guard.Check(r); d != nil {
			writeErr(w, d.Code, d.Msg)
			return
		}
		s.proxyTo(func(out *http.Request) {
			if out.Header.Get("Authorization") == "" && s.token != "" {
				out.Header.Set("Authorization", "Bearer "+s.token)
			}
		}).ServeHTTP(w, r)
	})
}

func (s *Server) proxyTo(rewrite func(*http.Request)) http.Handler {
	target := memeCoreURL()
	if target == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeErr(w, http.StatusBadGateway, "MEME_CORE_URL is not a valid http address")
		})
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path = pr.In.URL.Path
			pr.Out.URL.RawPath = pr.In.URL.RawPath
			pr.Out.Host = target.Host
			pr.Out.Header.Del("Cookie")
			if s.guardPassed(pr.In) && pr.In.Header.Get("Authorization") == "" && s.token != "" {
				pr.Out.Header.Set("Authorization", "Bearer "+s.token)
			}
			rewrite(pr.Out)
		},
		FlushInterval: -1, // the desk's event stream
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			writeErr(w, http.StatusBadGateway, "Memecoin app (meme-core) did not answer; start it with the meme profile")
		},
	}
	return rp
}

// ---- settings: the schema and the segment ------------------------------------

// fieldSpec is one field of an app's schema (meme/schemas/meme.settings.schema.json).
type fieldSpec struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Type    string   `json:"type"`
	Unit    string   `json:"unit"`
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Confirm string   `json:"confirm"`
	Options []struct {
		Value string `json:"value"`
	} `json:"options"`
}

type appSchema struct {
	App    string `json:"app"`
	Title  string `json:"title"`
	Groups []struct {
		Fields []fieldSpec `json:"fields"`
	} `json:"groups"`
	Versioned *struct {
		Key    string      `json:"key"`
		Label  string      `json:"label"`
		Fields []fieldSpec `json:"fields"`
	} `json:"versioned"`
}

var errNoSchema = errors.New("no settings schema is registered for that app")

func readSchema(app string) ([]byte, *appSchema, error) {
	if _, ok := segmentApps[app]; !ok {
		return nil, nil, errNoSchema
	}
	path := filepath.Join(schemaDir(), app+".settings.schema.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("platform settings: read schema %s: %v", path, err)
		return nil, nil, errNoSchema
	}
	// The cause goes to the log (a parse error with its offset, or the app the
	// file names); the browser gets the plain sentence.
	var sc appSchema
	if err := json.Unmarshal(raw, &sc); err != nil {
		log.Printf("platform settings: schema %s (%d bytes) is not valid JSON: %v", path, len(raw), err)
		return nil, nil, fmt.Errorf("the %s settings schema is not valid JSON for that app", app)
	}
	if sc.App != app {
		log.Printf("platform settings: schema %s names app %q, not %q", path, sc.App, app)
		return nil, nil, fmt.Errorf("the %s settings schema names another app", app)
	}
	return raw, &sc, nil
}

func (sc *appSchema) plain(key string) (fieldSpec, bool) {
	for _, g := range sc.Groups {
		for _, f := range g.Fields {
			if f.Key == key {
				return f, true
			}
		}
	}
	return fieldSpec{}, false
}

func segmentOf(w http.ResponseWriter, app string) (*appSchema, []byte, bool) {
	raw, sc, err := readSchema(app)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, errNoSchema) {
			code = http.StatusNotFound
		}
		writeErr(w, code, err.Error())
		return nil, nil, false
	}
	return sc, raw, true
}

func (s *Server) platformSettingsSchema(w http.ResponseWriter, r *http.Request) {
	_, raw, ok := segmentOf(w, r.URL.Query().Get("app"))
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

type versionRow struct {
	Version   int             `json:"version"`
	Value     json.RawMessage `json:"value,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	Author    string          `json:"author"`
	Note      *string         `json:"note"`
	Active    bool            `json:"active"`
}

func (s *Server) platformSettings(w http.ResponseWriter, r *http.Request) {
	app := r.URL.Query().Get("app")
	sc, _, ok := segmentOf(w, app)
	if !ok {
		return
	}
	ctx := r.Context()
	values := map[string]json.RawMessage{}
	updated := map[string]map[string]any{}
	rows, err := s.pool.Query(ctx, `select key, value, updated_at, updated_by from platform.settings where app = $1 order by key`, app)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	for rows.Next() {
		var k string
		var v json.RawMessage
		var at time.Time
		var by *string
		if err := rows.Scan(&k, &v, &at, &by); err != nil {
			rows.Close()
			writeDBErr(w, err)
			return
		}
		values[k], updated[k] = v, map[string]any{"at": at, "by": by}
	}
	rows.Close()
	out := map[string]any{"app": app, "values": values, "updated": updated, "versioned": nil}
	if sc.Versioned != nil {
		vs, active, err := s.versions(ctx, app, sc.Versioned.Key)
		if err != nil {
			writeDBErr(w, err)
			return
		}
		out["versioned"] = map[string]any{"key": sc.Versioned.Key, "active": active, "versions": vs}
	}
	writeJSON(w, http.StatusOK, out)
}

// versions lists a versioned key newest first (without values) and returns
// the active one with its value.
func (s *Server) versions(ctx context.Context, app, key string) ([]versionRow, *versionRow, error) {
	rows, err := s.pool.Query(ctx, `select version, value, created_at, author, note, active from platform.settings_versions
		where app = $1 and key = $2 order by version desc`, app, key)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []versionRow{}
	var active *versionRow
	for rows.Next() {
		var v versionRow
		if err := rows.Scan(&v.Version, &v.Value, &v.CreatedAt, &v.Author, &v.Note, &v.Active); err != nil {
			return nil, nil, err
		}
		if v.Active {
			a := v
			active = &a
		}
		v.Value = nil
		out = append(out, v)
	}
	return out, active, rows.Err()
}

// ---- settings: validation, raises and the confirm ------------------------------

// canonical is the JSON a confirm token binds: decoded and encoded again, so
// key order and spacing do not matter.
func canonical(raw json.RawMessage) (string, any, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", nil, err
	}
	b, _ := json.Marshal(v)
	return string(b), v, nil
}

// chatRefreshKey is the one internal Memecoin app key the operator writes:
// the Chats group's "refresh available chats" request.
const chatRefreshKey = "meme.tg.refresh_requested_at"

// sourceSwitch is a per source key the operator may write for any source,
// listed in the schema or not (a chat or a wallet): its switch, and its
// exemption from the retro's automatic switch off.
var sourceSwitch = regexp.MustCompile(`^meme\.sources\.[A-Za-z0-9_:.-]+\.(enabled|auto_off_exempt)$`)

// checkValue validates one value against its field.
func checkValue(f fieldSpec, v any) error {
	num := func() (float64, error) {
		n, ok := v.(float64)
		if !ok {
			return 0, fmt.Errorf("%s must be a number", f.Label)
		}
		if f.Type == "integer" && n != math.Trunc(n) {
			return 0, fmt.Errorf("%s must be a whole number", f.Label)
		}
		if f.Min != nil && n < *f.Min {
			return 0, fmt.Errorf("%s must be at least %v", f.Label, *f.Min)
		}
		if f.Max != nil && n > *f.Max {
			return 0, fmt.Errorf("%s must be at most %v", f.Label, *f.Max)
		}
		return n, nil
	}
	switch f.Type {
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s must be true or false", f.Label)
		}
	case "number", "integer":
		_, err := num()
		return err
	case "choice":
		sv, _ := v.(string)
		for _, o := range f.Options {
			if o.Value == sv {
				return nil
			}
		}
		return fmt.Errorf("%s must be one of its choices", f.Label)
	case "text":
		if _, ok := v.(string); !ok {
			return fmt.Errorf("%s must be text", f.Label)
		}
	case "json", "chat_list":
		if v == nil {
			return fmt.Errorf("%s needs a value", f.Label)
		}
	default:
		return fmt.Errorf("%s has a type the platform does not know", f.Label)
	}
	return nil
}

// raises reports whether moving from old to new raises a field that needs
// a confirm: a larger number, or a switch turned on. A field never set
// counts as a raise.
func raises(f fieldSpec, old, nu any) bool {
	if f.Confirm == "" {
		return false
	}
	switch n := nu.(type) {
	case float64:
		o, ok := old.(float64)
		return !ok || n > o
	case bool:
		o, _ := old.(bool)
		return n && !o
	}
	return false
}

// pathGet reads a dotted path (breakers.loss_streak) from a decoded object.
func pathGet(v any, path string) (any, bool) {
	for _, p := range strings.Split(path, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[p]; !ok {
			return nil, false
		}
	}
	return v, true
}

// planned is a write the platform settings routes are about to make, with
// what it raises.
type planned struct {
	app, key  string
	binding   string
	value     any
	old       any
	raised    []fieldSpec
	versioned bool
}

func (s *Server) planWrite(ctx context.Context, key string, raw json.RawMessage, versioned bool) (*planned, int, error) {
	app := strings.SplitN(key, ".", 2)[0]
	_, sc, err := readSchema(app)
	if err != nil {
		return nil, http.StatusNotFound, fmt.Errorf("%s is not in an app segment the platform holds", key)
	}
	bind, v, err := canonical(raw)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("value must be JSON")
	}
	p := &planned{app: app, key: key, binding: key + "\n" + bind, value: v, versioned: versioned}
	if versioned {
		if sc.Versioned == nil || sc.Versioned.Key != key {
			return nil, http.StatusBadRequest, fmt.Errorf("%s is not a versioned key; save it with PUT", key)
		}
		if _, ok := v.(map[string]any); !ok {
			return nil, http.StatusBadRequest, fmt.Errorf("%s must be an object", sc.Versioned.Label)
		}
		var oldRaw json.RawMessage
		err := s.pool.QueryRow(ctx, `select value from platform.settings_versions where app = $1 and key = $2 and active`, app, key).Scan(&oldRaw)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, http.StatusInternalServerError, err
		}
		if oldRaw != nil {
			_ = json.Unmarshal(oldRaw, &p.old)
		}
		for _, f := range sc.Versioned.Fields {
			nv, ok := pathGet(v, f.Key)
			if !ok {
				return nil, http.StatusBadRequest, fmt.Errorf("%s is missing from the rule set", f.Label)
			}
			if err := checkValue(f, nv); err != nil {
				return nil, http.StatusBadRequest, err
			}
			ov, _ := pathGet(p.old, f.Key)
			if raises(f, ov, nv) {
				p.raised = append(p.raised, f)
			}
		}
		return p, 0, nil
	}
	if sc.Versioned != nil && sc.Versioned.Key == key {
		return nil, http.StatusBadRequest, fmt.Errorf("%s is versioned: save a new rule set with POST", key)
	}
	f, ok := sc.plain(key)
	if !ok {
		if sourceSwitch.MatchString(key) {
			f = fieldSpec{Key: key, Label: "Source switch", Type: "boolean"}
		} else if key == chatRefreshKey {
			// the Chats group's refresh request: an RFC 3339 time,
			// internal to the schema, written by the operator only
			str, ok := v.(string)
			if _, err := time.Parse(time.RFC3339, str); !ok || err != nil {
				return nil, http.StatusBadRequest, fmt.Errorf("%s must be an RFC 3339 time", key)
			}
			return p, 0, nil
		} else {
			return nil, http.StatusBadRequest, fmt.Errorf("%s is not a setting in the %s schema", key, segmentApps[app])
		}
	}
	if f.Type == "mode_switch" {
		// An app's paper or live switch: the Mode control runs the app's
		// own switch, which writes the key itself once it has finished (platform
		// 0005 refuses this key from the platform API as well).
		return nil, http.StatusConflict, fmt.Errorf("%s is switched with the Mode control in Settings, which runs %s's own switch (PUT /%s/api/policy/mode); it is never written here",
			f.Label, segmentApps[app], app)
	}
	if err := checkValue(f, v); err != nil {
		return nil, http.StatusBadRequest, err
	}
	var oldRaw json.RawMessage
	err = s.pool.QueryRow(ctx, `select value from platform.settings where app = $1 and key = $2`, app, key).Scan(&oldRaw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, http.StatusInternalServerError, err
	}
	if oldRaw != nil {
		_ = json.Unmarshal(oldRaw, &p.old)
	}
	if raises(f, p.old, v) {
		p.raised = append(p.raised, f)
	}
	return p, 0, nil
}

func show(v any, unit string) string {
	if v == nil {
		return "unset"
	}
	b, _ := json.Marshal(v)
	if unit == "" {
		return string(b)
	}
	return string(b) + " " + unit
}

// confirmSentence names the money: what rises, from what to what.
func (p *planned) confirmSentence() (string, string) {
	name := segmentApps[p.app]
	var parts []string
	for _, f := range p.raised {
		var ov, nv any
		if p.versioned {
			ov, _ = pathGet(p.old, f.Key)
			nv, _ = pathGet(p.value, f.Key)
		} else {
			ov, nv = p.old, p.value
		}
		parts = append(parts, fmt.Sprintf("%s %s to %s", f.Label, show(ov, f.Unit), show(nv, f.Unit)))
	}
	sort.Strings(parts)
	if p.versioned {
		return "Save a new rule set for " + name + "?", strings.Join(parts, "; ") + ". Paper only. Applies from the next decision; the go-live clock restarts with the new rule set."
	}
	return "Raise " + name + "'s " + strings.ToLower(p.raised[0].Label) + "?", strings.Join(parts, "; ") + ". Applies from the desk's next tick."
}

// confirmMemeBudget is GET /api/confirm/meme.budget?key=&value=: the
// sentence and a token bound to that key and that exact value.
func (s *Server) confirmMemeBudget(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	rawValue := r.URL.Query().Get("value")
	if key == "" || rawValue == "" {
		writeErr(w, http.StatusBadRequest, "meme.budget needs key and value (the JSON value to save)")
		return
	}
	_, sc, err := readSchema(strings.SplitN(key, ".", 2)[0])
	versioned := err == nil && sc.Versioned != nil && sc.Versioned.Key == key
	p, code, err := s.planWrite(r.Context(), key, json.RawMessage(rawValue), versioned)
	if err != nil {
		writeErr(w, code, err.Error())
		return
	}
	tok, exp := confirms.Issue(ConfirmMemeBudget, p.binding)
	out := map[string]any{"action": ConfirmMemeBudget, "token": tok, "expires_at": exp.UTC(), "key": key,
		"raises": len(p.raised) > 0, "back_out": "Keep as is", "confirm": "Save"}
	if len(p.raised) > 0 {
		out["title"], out["body"] = p.confirmSentence()
		if versioned {
			out["confirm"] = "Save rule set"
		} else {
			out["confirm"] = "Raise"
		}
	} else {
		out["title"], out["body"] = "Save this change?", "Nothing rises, so no confirm is needed."
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// needConfirm redeems the token when the write raises a field; it answers
// and returns false when the write must not go ahead.
func needConfirm(w http.ResponseWriter, r *http.Request, p *planned) bool {
	if len(p.raised) == 0 {
		return true
	}
	err := confirms.Redeem(r.Header.Get(confirm.Header), ConfirmMemeBudget, p.binding)
	if err == nil {
		return true
	}
	code := http.StatusPreconditionRequired
	if !errors.Is(err, confirm.ErrMissing) {
		code = http.StatusConflict
	}
	writeJSON(w, code, map[string]any{"error": "raising " + p.raised[0].Label + " needs the meme.budget confirm: " + err.Error(), "confirm": ConfirmMemeBudget})
	return false
}

type settingWrite struct {
	Value json.RawMessage `json:"value"`
	Note  *string         `json:"note"`
}

func readSettingWrite(w http.ResponseWriter, r *http.Request) (settingWrite, bool) {
	var in settingWrite
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil || len(in.Value) == 0 {
		writeErr(w, http.StatusBadRequest, "body must be {value, note?}")
		return in, false
	}
	return in, true
}

func (s *Server) putPlatformSetting(w http.ResponseWriter, r *http.Request) {
	in, ok := readSettingWrite(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	p, code, err := s.planWrite(r.Context(), key, in.Value, false)
	if err != nil {
		writeErr(w, code, err.Error())
		return
	}
	if !needConfirm(w, r, p) {
		return
	}
	b, _ := json.Marshal(p.value)
	if _, err := s.pool.Exec(r.Context(), `select platform.set_setting($1, $2::jsonb, 'operator', $3)`, key, string(b), in.Note); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": key, "value": p.value, "previous": p.old})
}

func (s *Server) postPlatformVersion(w http.ResponseWriter, r *http.Request) {
	in, ok := readSettingWrite(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	p, code, err := s.planWrite(r.Context(), key, in.Value, true)
	if err != nil {
		writeErr(w, code, err.Error())
		return
	}
	if in.Note == nil || strings.TrimSpace(*in.Note) == "" {
		writeErr(w, http.StatusBadRequest, "a new rule set needs a note saying why")
		return
	}
	if !needConfirm(w, r, p) {
		return
	}
	ctx := r.Context()
	b, _ := json.Marshal(p.value)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('platform.settings_versions:' || $1))`, key); err != nil {
		writeDBErr(w, err)
		return
	}
	var old json.RawMessage
	_ = tx.QueryRow(ctx, `select value from platform.settings_versions where app = $1 and key = $2 and active`, p.app, key).Scan(&old)
	if _, err := tx.Exec(ctx, `update platform.settings_versions set active = false where app = $1 and key = $2 and active`, p.app, key); err != nil {
		writeDBErr(w, err)
		return
	}
	var out versionRow
	if err := tx.QueryRow(ctx, `insert into platform.settings_versions (app, key, version, value, author, note, active)
		values ($1, $2, coalesce((select max(version) from platform.settings_versions where app = $1 and key = $2), 0) + 1, $3::jsonb, 'operator', $4, true)
		returning version, value, created_at, author, note, active`, p.app, key, string(b), *in.Note).
		Scan(&out.Version, &out.Value, &out.CreatedAt, &out.Author, &out.Note, &out.Active); err != nil {
		writeDBErr(w, err)
		return
	}
	if _, err := tx.Exec(ctx, `insert into platform.settings_audit (app, key, old_value, new_value, actor, note)
		values ($1, $2, $3::jsonb, $4::jsonb, 'operator', $5)`, p.app, key, nullJSON(old), string(b), fmt.Sprintf("rule set v%d: %s", out.Version, *in.Note)); err != nil {
		writeDBErr(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}
