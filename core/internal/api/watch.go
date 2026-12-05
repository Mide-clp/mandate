package api

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/store"
)

// "Check this every hour" (HANDOFF S16, /watch/{address}): from a Squads
// check-up to a team Mandate checks every hour, in four steps. Mandate
// reads Solana and never changes anything on it: the team adds the agent's
// key in Squads themselves, and nobody is ever asked for a private key.
//
//	GET  /api/watch/{address}?checkup=&share=  who is signed in, whether that
//	     wallet is a member (read from Solana), the team if there is one, and
//	     the suggested rules with where each stands at the check-up
//	POST /api/watch {address, checkup?, share?, rules: [{id, limit}]}
//	     checks membership again, makes the team and its agent key, saves
//	     the rules kept and starts the first check
//	GET  /api/t/{team}/agent-key  whether the agent's key is a member of the
//	     Squads and what it may do, read from Solana (polled each minute)

// WatchFixed is the fixed sentence about who does what (PRODUCT-VOICE).
const WatchFixed = "Mandate only ever proposes; a person approves in Squads."

// Rule states as the page shows them.
const (
	ruleHolds      = "holds"
	ruleOut        = "out"
	ruleUnknown    = "unknown"
	ruleNotChecked = "not_checked"
)

// watchInput is a rule's limit box: what it shows and the range the core
// accepts, in the box's own unit (percent for a share).
type watchInput struct {
	Value  float64 `json:"value"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Step   float64 `json:"step"`
	Suffix string  `json:"suffix"`
	// Scale turns the box's number into the core's: 100 for a share.
	Scale    float64 `json:"scale"`
	Editable bool    `json:"editable"`
}

// watchRule is one suggested rule with where it stands at the check-up.
type watchRule struct {
	ID     string `json:"id"`
	Metric string `json:"metric"`
	Op     string `json:"op"`
	Unit   string `json:"unit"`
	Name   string `json:"name"`
	// Before and After are the rule's sentence around its limit.
	Before   string     `json:"before"`
	After    string     `json:"after"`
	Limit    float64    `json:"limit"`
	Input    watchInput `json:"input"`
	Now      *float64   `json:"now"`
	NowWords string     `json:"now_words"`
	State    string     `json:"state"`
	// Why says why a rule could not be checked, or when it will be.
	Why      string `json:"why,omitempty"`
	On       bool   `json:"on"`
	Severity string `json:"-"`
}

// watchSource is what the rules are suggested from.
type watchSource struct {
	rep     *checkup.Report
	id      string
	asOf    string
	address string // the address the check-up was of (full)
}

func (s *Server) watchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/watch/{address}", s.getWatch)
	mux.HandleFunc("POST /api/watch", s.postWatch)
	mux.HandleFunc("GET /api/agent-key", s.read(s.getAgentKey))
}

// watchCheckup finds the check-up the rules come from: the maker's own id,
// a share token, or the latest finished check-up of the address in the
// last day. nil when there is none.
func (s *Server) watchCheckup(ctx context.Context, address, id, token string) *watchSource {
	var cu store.Checkup
	var err error
	switch {
	case id != "" && checkupToken.MatchString(id):
		cu, err = s.Store.Checkup(ctx, id)
	case token != "" && checkupToken.MatchString(token):
		cu, _, err = s.Store.SharedCheckup(ctx, token, false)
	case address != "":
		cu, err = s.Store.RecentCheckup(ctx, address, nil, s.now().Add(-24*time.Hour))
	default:
		return nil
	}
	if err != nil || cu.Status != store.CheckupReady || len(cu.Report) == 0 {
		return nil
	}
	var rep checkup.Report
	if json.Unmarshal(cu.Report, &rep) != nil {
		return nil
	}
	// a check-up of another address never suggests rules for this one
	if address != "" && token == "" && cu.Address != address && (rep.Multisig == nil || *rep.Multisig != address) && rep.Vault != address {
		return nil
	}
	return &watchSource{rep: &rep, id: cu.ID, asOf: rep.AsOfWords, address: cu.Address}
}

// multisigOf is the Squads a check-up was of, and its vault index.
func (w *watchSource) multisigOf() (string, int, bool) {
	if w == nil || w.rep == nil || w.rep.Multisig == nil || w.rep.Kind == checkup.KindWallet {
		return "", 0, false
	}
	vi := 0
	if w.rep.VaultIndex != nil {
		vi = *w.rep.VaultIndex
	}
	return *w.rep.Multisig, vi, true
}

// suggestRules are the starter rules (seed.StarterPolicy) with the
// check-up's own suggested limits, each with where it stands at the
// check-up. With no check-up every rule is "Not checked yet".
func suggestRules(rep *checkup.Report) []watchRule {
	var out []watchRule
	for _, l := range seed.StarterPolicy() {
		r := watchRule{ID: l.LineID, Metric: l.Metric, Op: l.Op, Unit: l.Unit, Limit: l.Threshold, Severity: l.Severity, On: true, State: ruleNotChecked}
		switch l.LineID {
		case "largest":
			r.Name, r.Before, r.After = "No token too big", "No single token is more than ", " of the treasury."
			if rep != nil && rep.Money.Limit != nil && rep.Money.Limit.Value != nil {
				r.Limit = *rep.Money.Limit.Value
			}
		case "runway":
			r.Name, r.Before, r.After = "Runway", "Stablecoins cover at least ", " of spending."
			if rep != nil && rep.Runway.Minimum != nil && rep.Runway.Minimum.Value != nil {
				r.Limit = *rep.Runway.Minimum.Value
			}
		case "stables":
			r.Name, r.Before, r.After = "Enough in stablecoins", "At least ", " of the treasury is in stablecoins."
		case "exit":
			r.Name, r.Before, r.After = "Quick to sell", "Every token can be sold within ", " without pushing its price down."
		case "authority":
			r.Name, r.Before = "Nobody else controls a token", l.Sentence
		default:
			continue
		}
		r.Input = inputFor(r.Unit, r.Limit, l.LineID != "authority")
		if rep != nil {
			standAt(&r, rep)
		} else {
			r.Why = "Run the check-up to see where this stands today."
		}
		if r.Now != nil {
			r.NowWords = reading.Display(*r.Now, r.Unit)
			r.State = stateOf(r.Op, *r.Now, r.Limit)
		}
		out = append(out, r)
	}
	return out
}

func inputFor(unit string, limit float64, editable bool) watchInput {
	switch unit {
	case "share":
		return watchInput{Value: round1(limit * 100), Min: 1, Max: 100, Step: 1, Suffix: "%", Scale: 100, Editable: editable}
	case "months":
		return watchInput{Value: limit, Min: 1, Max: 36, Step: 1, Suffix: "months", Scale: 1, Editable: editable}
	case "days":
		return watchInput{Value: limit, Min: 1, Max: 90, Step: 1, Suffix: "days", Scale: 1, Editable: editable}
	}
	return watchInput{Value: limit, Min: limit, Max: limit, Step: 1, Scale: 1, Editable: false}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// standAt fills where a rule stands at the check-up.
func standAt(r *watchRule, rep *checkup.Report) {
	m := rep.Money
	switch r.ID {
	case "largest":
		switch {
		case m.Largest != nil && m.Largest.Share != nil && m.Largest.Share.Value != nil:
			v := *m.Largest.Share.Value
			r.Now = &v
		case m.Total != nil && len(m.Holdings) > 0 && m.Largest == nil:
			v := 0.0 // everything is in stablecoins
			r.Now = &v
		default:
			r.State, r.Why = ruleUnknown, "The check-up could not work out the largest token's share."
		}
	case "runway":
		if rep.Runway.Known && rep.Runway.Months != nil && rep.Runway.Months.Value != nil {
			v := *rep.Runway.Months.Value
			r.Now = &v
		} else {
			r.State, r.Why = ruleUnknown, "The check-up could not work out the monthly spending, so runway cannot be checked yet."
		}
	case "stables":
		if m.Total != nil && m.Total.Value != nil && *m.Total.Value > 0 && m.Stables != nil && m.Stables.Value != nil {
			v := *m.Stables.Value / *m.Total.Value
			r.Now = &v
		} else {
			r.State, r.Why = ruleUnknown, "The check-up has no prices to work out the stablecoin share."
		}
	case "exit":
		slow, known := 0.0, false
		for _, h := range m.Holdings {
			if h.Stable || h.Value == nil {
				continue
			}
			if h.DaysToSell == nil || h.DaysToSell.Value == nil {
				r.State, r.Why = ruleUnknown, "There is not enough trading in "+h.Symbol+" on CoinGecko to work out how long it would take to sell."
				return
			}
			slow, known = math.Max(slow, *h.DaysToSell.Value), true
		}
		if known {
			r.Now = &slow
		} else {
			r.State, r.Why = ruleUnknown, "There is no token other than stablecoins to sell."
		}
	case "authority":
		r.Why = "The check-up does not look at this. The first hourly check does."
	}
}

func stateOf(op string, now, limit float64) string {
	ok := false
	switch op {
	case "lte":
		ok = now <= limit+1e-9
	case "lt":
		ok = now < limit
	case "gte":
		ok = now >= limit-1e-9
	case "gt":
		ok = now > limit
	case "eq":
		ok = math.Abs(now-limit) < 1e-9
	}
	if ok {
		return ruleHolds
	}
	return ruleOut
}

// readSquads reads the Squads and whether wallet is one of its members.
// The agent's key is never counted as a person.
func (s *Server) readSquads(ctx context.Context, multisig string, vaultIndex int, agent string) (*chainread.Treasury, bool, error) {
	t, err := s.Chain.Treasury(ctx, multisig, uint8(vaultIndex), agent)
	if err != nil {
		return nil, false, err
	}
	return t, t.Status != "not_found", nil
}

func memberOf(t *chainread.Treasury, wallet string) bool {
	for _, m := range t.Members {
		if m.Address == wallet && !m.IsAgent {
			return true
		}
	}
	return false
}

func (s *Server) getWatch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	address := strings.TrimSpace(r.PathValue("address"))
	q := r.URL.Query()
	src := s.watchCheckup(ctx, func() string {
		if q.Get("share") != "" {
			return ""
		}
		return address
	}(), q.Get("checkup"), q.Get("share"))
	if src == nil && q.Get("share") == "" {
		if _, err := checkup.ParseAddress(address); err != nil {
			problem(w, http.StatusBadRequest, "bad_address", checkup.ErrAddress.Error())
			return
		}
	}
	out := map[string]any{"fixed": WatchFixed, "checkup": nil, "team": nil, "member": nil, "rules": []watchRule{}}
	kind, multisig, vi := "unknown", "", 0
	short := checkup.Short(address)
	if src != nil {
		short = checkup.Short(src.address)
		out["checkup"] = map[string]any{"as_of_words": src.asOf, "sample": src.rep.Sample}
		if ms, v, ok := src.multisigOf(); ok {
			kind, multisig, vi = "squads", ms, v
		} else if src.rep.Kind == checkup.KindWallet {
			kind = "wallet"
		}
	} else if q.Get("share") == "" {
		multisig = address
	}
	out["short"] = short
	if kind == "wallet" {
		out["kind"] = kind
		if q.Get("share") == "" {
			out["address"] = address
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if multisig != "" {
		if t, err := s.Store.TeamByMultisig(ctx, multisig); err == nil && t.IsDemo {
			out["kind"], out["team"] = "squads", map[string]any{"id": t.ID, "name": t.Name, "demo": true}
			writeJSON(w, http.StatusOK, out)
			return
		}
	}
	id, ok := s.Guard.Identify(r)
	if !ok || id.Subject == "" {
		out["kind"], out["signed_in"] = kind, false
		writeJSON(w, http.StatusOK, out)
		return
	}
	out["signed_in"], out["wallet_short"] = true, checkup.Short(id.Subject)
	if multisig == "" {
		out["kind"] = kind
		writeJSON(w, http.StatusOK, out)
		return
	}
	if !s.limit(w, r, "user:"+id.Subject, "watch") {
		return
	}
	t, found, err := s.readSquads(ctx, multisig, vi, "")
	if err != nil {
		problem(w, http.StatusBadGateway, "chain", "Mandate could not ask Solana about this Squads just now. Try again in a minute.")
		return
	}
	if !found {
		out["kind"] = "none"
		writeJSON(w, http.StatusOK, out)
		return
	}
	member := memberOf(t, id.Subject)
	people, signers := 0, 0
	for _, m := range t.Members {
		if m.IsAgent {
			continue
		}
		people++
		if contains(m.Permissions, "vote") {
			signers++
		}
	}
	out["kind"], out["member"], out["members"], out["signers"], out["threshold"] = "squads", member, people, signers, t.Threshold
	if !member {
		writeJSON(w, http.StatusOK, out)
		return
	}
	out["address"] = multisig
	if team, err := s.Store.TeamByMultisig(ctx, multisig); err == nil {
		pub := s.Store.AgentPub(ctx, team.ID)
		_, perr := s.Store.ActivePolicy(ctx, team.ID)
		out["team"] = map[string]any{"id": team.ID, "name": team.Name, "demo": false, "has_rules": perr == nil, "agent": nilIfEmpty(pub)}
		// the member list is kept as Solana says, so a member who just
		// arrived can open the team
		_ = s.Store.SetMembers(ctx, team.ID, membersMap(t))
	}
	var rep *checkup.Report
	if src != nil {
		rep = src.rep
	}
	out["rules"] = suggestRules(rep)
	if rep != nil && rep.Runway.MonthlySpend != nil {
		out["monthly_spend"] = rep.Runway.MonthlySpend.Display
	}
	writeJSON(w, http.StatusOK, out)
}

func membersMap(t *chainread.Treasury) map[string][]string {
	m := map[string][]string{}
	for _, x := range t.Members {
		m[x.Address] = x.Permissions
	}
	return m
}

type watchIn struct {
	Address string `json:"address"`
	Checkup string `json:"checkup"`
	Share   string `json:"share"`
	Rules   []struct {
		ID    string  `json:"id"`
		Limit float64 `json:"limit"` // in the box's unit (percent for a share)
	} `json:"rules"`
}

func (s *Server) postWatch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := s.Guard.Identify(r)
	if !ok || id.Subject == "" {
		problem(w, http.StatusUnauthorized, "signed_out", "Sign in with a wallet that signs for this Squads first.")
		return
	}
	var in watchIn
	if err := readJSON(r, &in); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send the Squads address and the rules to keep.")
		return
	}
	if len(in.Rules) == 0 {
		problem(w, http.StatusBadRequest, "no_rules", "Choose at least one rule.")
		return
	}
	in.Address = strings.TrimSpace(in.Address)
	addr := in.Address
	if in.Share != "" {
		addr = ""
	}
	src := s.watchCheckup(ctx, addr, in.Checkup, in.Share)
	multisig, vi, ok := src.multisigOf()
	switch {
	case src == nil:
		problem(w, http.StatusConflict, "no_checkup", "Mandate suggests rules from a check-up of this Squads. Run the check-up first.")
		return
	case !ok:
		problem(w, http.StatusBadRequest, "wallet", "This is a wallet, not a Squads. Open its holdings instead.")
		return
	}
	// the rules kept, each limit inside what the core accepts
	sug := map[string]watchRule{}
	for _, x := range suggestRules(src.rep) {
		sug[x.ID] = x
	}
	var lines []store.NewLine
	seen := map[string]bool{}
	for _, k := range in.Rules {
		x, ok := sug[k.ID]
		if !ok || seen[k.ID] {
			problem(w, http.StatusBadRequest, "bad_rule", "One of the rules is not one Mandate suggested.")
			return
		}
		seen[k.ID] = true
		lim := x.Limit
		if x.Input.Editable {
			if math.IsNaN(k.Limit) || k.Limit < x.Input.Min || k.Limit > x.Input.Max {
				problem(w, http.StatusBadRequest, "bad_limit", x.Name+": the limit is from "+reading.Value(x.Input.Min, "count")+" to "+reading.Value(x.Input.Max, "count")+" "+x.Input.Suffix+".")
				return
			}
			lim = k.Limit / x.Input.Scale
		}
		li := LineInput{LineID: x.ID, Metric: x.Metric, Op: x.Op, Threshold: lim, Unit: x.Unit, Severity: x.Severity, ConsecutiveChecks: 3,
			Sentence: sentenceOf(x, lim)}
		if p := li.Validate(); p != "" {
			problem(w, http.StatusBadRequest, "bad_limit", x.Name+": "+p)
			return
		}
		lines = append(lines, store.NewLine{LineID: li.LineID, Metric: li.Metric, Op: li.Op, Threshold: li.Threshold, Unit: li.Unit,
			Sentence: li.Sentence, Severity: li.Severity, ConsecutiveChecks: li.ConsecutiveChecks})
	}
	t, found, err := s.readSquads(ctx, multisig, vi, "")
	if err != nil {
		problem(w, http.StatusBadGateway, "chain", "Mandate could not ask Solana about this Squads just now. Nothing was saved. Try again in a minute.")
		return
	}
	if !found {
		problem(w, http.StatusNotFound, "not_found", "Solana has no Squads at this address.")
		return
	}
	if !memberOf(t, id.Subject) {
		problem(w, http.StatusForbidden, "not_member", "This wallet is not a member of this Squads, so it cannot set its rules.")
		return
	}
	team, err := s.Store.TeamByMultisig(ctx, multisig)
	switch {
	case err == nil && team.IsDemo:
		problem(w, http.StatusConflict, "demo", "This is the sample Squads. Its example team already has its rules.")
		return
	case err == nil:
		if _, perr := s.Store.ActivePolicy(ctx, team.ID); perr == nil {
			problem(w, http.StatusConflict, "watched", "Mandate already checks this Squads every hour. Change its rules on the team's Home.")
			return
		}
		if err := s.Store.SetMembers(ctx, team.ID, membersMap(t)); err != nil {
			internalError(w, err)
			return
		}
	case errors.Is(err, store.ErrNotFound):
		if !s.limit(w, r, "user:"+id.Subject, "register") {
			return
		}
		var code int
		var key, sentence string
		team, code, key, sentence = s.makeTeam(ctx, id.Subject, "Squads "+checkup.Short(multisig), multisig, vi, membersMap(t))
		if code != 0 {
			problem(w, code, key, sentence)
			return
		}
	default:
		internalError(w, err)
		return
	}
	var burn float64
	if sp := src.rep.Runway.MonthlySpend; sp != nil && sp.Value != nil && *sp.Value > 0 {
		burn = *sp.Value
	}
	var stables []string
	for _, h := range src.rep.Money.Holdings {
		if h.Stable && h.Mint != "" {
			stables = append(stables, h.Mint)
		}
	}
	tr, err := s.Store.TreasuryOf(ctx, team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	p, err := s.Store.SavePolicy(ctx, team.ID, tr.ID, burn, stables, lines, id.Subject)
	if err != nil {
		internalError(w, err)
		return
	}
	_, _ = s.Store.Emit(ctx, team.ID, "policy_saved", "policy:"+itoa(p.Version), "Your rules were set from the check-up.")
	s.startCheck(team, "boot")
	var outside []map[string]any
	for _, k := range in.Rules {
		x := sug[k.ID]
		lim := x.Limit
		if x.Input.Editable {
			lim = k.Limit / x.Input.Scale
		}
		if x.Now != nil && stateOf(x.Op, *x.Now, lim) == ruleOut {
			outside = append(outside, map[string]any{"name": x.Name, "now": x.NowWords, "limit": reading.Value(lim, x.Unit)})
		}
	}
	if outside == nil {
		outside = []map[string]any{}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"team":    teamOut{team.ID, team.Name, false, false},
		"agent":   map[string]any{"address": nilIfEmpty(s.Store.AgentPub(ctx, team.ID))},
		"rules":   len(lines),
		"outside": outside,
		"fixed":   WatchFixed,
	})
}

func sentenceOf(x watchRule, lim float64) string {
	if !x.Input.Editable {
		return x.Before
	}
	return x.Before + reading.Value(lim, x.Unit) + x.After
}

// makeTeam registers a multisig as a team for a member wallet: the team,
// its members as Solana lists them, its agent key (made and sealed here,
// never shown but by its public address) and its treasury. code is 0 when
// it worked, else the problem to send.
func (s *Server) makeTeam(ctx context.Context, wallet, name, multisig string, vaultIndex int, members map[string][]string) (store.Team, int, string, string) {
	if s.MaxTeamsPerWallet > 0 {
		var n int
		if err := s.Store.Pool.QueryRow(ctx, `select count(*) from mandate.team where created_by = $1 and status <> 'deleted'`, wallet).Scan(&n); err != nil {
			return store.Team{}, http.StatusInternalServerError, "internal", "Mandate could not do that just now. Try again in a minute."
		}
		if n >= s.MaxTeamsPerWallet {
			return store.Team{}, http.StatusTooManyRequests, "too_many_teams", "This wallet has added as many teams as Mandate allows, " + itoa(s.MaxTeamsPerWallet) + ". Another member of this Squads can add it."
		}
	}
	if s.SealKey == nil {
		return store.Team{}, http.StatusServiceUnavailable, "no_master_key", "Mandate cannot make the agent's key: the service is not set up for it. Ask the service operator."
	}
	key, err := s.SealKey()
	if err != nil {
		return store.Team{}, http.StatusServiceUnavailable, "no_master_key", "Mandate cannot make the agent's key: the service is not set up for it. Ask the service operator."
	}
	pub, sealed, err := keystore.Generate(key)
	if err != nil {
		return store.Team{}, http.StatusInternalServerError, "internal", "Mandate could not do that just now. Try again in a minute."
	}
	fail := func() (store.Team, int, string, string) {
		return store.Team{}, http.StatusInternalServerError, "internal", "Mandate could not do that just now. Try again in a minute."
	}
	team, err := s.Store.CreateTeam(ctx, name, multisig, vaultIndex, wallet, false)
	if err != nil {
		return fail()
	}
	if err := s.Store.SetMembers(ctx, team.ID, members); err != nil {
		return fail()
	}
	if err := s.Store.PutAgentKey(ctx, store.AgentKeyRow{TeamID: team.ID, Pubkey: pub, Sealed: sealed.Bytes, KeyID: sealed.KeyID, Source: "generated"}); err != nil {
		return fail()
	}
	if _, err := s.Store.EnsureTreasury(ctx, team); err != nil {
		return fail()
	}
	_, _ = s.Store.Emit(ctx, team.ID, "team_registered", "team", "The team was added. In Squads, add the agent's key as a member with Proposer only.")
	return team, 0, "", ""
}

// getAgentKey is GET /api/t/{team}/agent-key: the agent's key, and whether
// Solana lists it as a member of the Squads and with which permissions.
// state is waiting (not a member yet, or not allowed to propose), added
// (Proposer only) or toomuch (it can also approve or carry out; Mandate
// still only proposes).
func (s *Server) getAgentKey(w http.ResponseWriter, r *http.Request, c Ctx) {
	if !c.CanWrite() || c.Team.IsDemo {
		problem(w, http.StatusForbidden, "not_member", "Only members of this team's Squads can see this.")
		return
	}
	pub := s.Store.AgentPub(r.Context(), c.Team.ID)
	if pub == "" {
		writeJSON(w, http.StatusOK, map[string]any{"address": nil, "state": "nokey", "perms": []string{}, "can_also": []string{}})
		return
	}
	if !s.limit(w, r, "team:"+itoa(int(c.Team.ID)), "agentkey") {
		return
	}
	t, err := s.Chain.Treasury(r.Context(), c.Team.Multisig, uint8(c.Team.VaultIndex), pub)
	if err != nil {
		problem(w, http.StatusBadGateway, "chain", "Mandate could not ask Solana just now. It tries again in a minute.")
		return
	}
	state := "waiting"
	perms, also := orEmpty(t.AgentPermissions), orEmpty(t.AgentCanAlso)
	switch {
	case t.AgentMember != nil && len(also) > 0:
		state = "toomuch"
	case t.AgentMember != nil && contains(perms, "initiate"):
		state = "added"
	}
	at := t.ReadAt
	if at.IsZero() {
		at = s.now()
	}
	writeJSON(w, http.StatusOK, map[string]any{"address": pub, "member": t.AgentMember != nil, "perms": perms, "can_also": also, "state": state,
		"at": at, "fixed": WatchFixed})
}
