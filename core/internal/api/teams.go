package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/store"
)

func (s *Server) limit(w http.ResponseWriter, r *http.Request, subject, resource string) bool {
	if s.Limits == nil {
		return true
	}
	if err := s.Limits.Take(r.Context(), subject, resource); err != nil {
		var le *fairuse.LimitError
		if errors.As(err, &le) {
			w.Header().Set("Retry-After", itoa(int(le.RetryAfter.Seconds())+1))
			problem(w, http.StatusTooManyRequests, "limit", le.Message)
			return false
		}
		internalError(w, err)
		return false
	}
	return true
}

// registerTeam is POST /api/teams {multisig, name, vault_index}: a signed-in
// wallet registers its multisig. The wallet must be a member on chain.
// Mandate makes the team's agent key and shows its public address, which
// the team adds to the multisig with the Propose permission.
func (s *Server) registerTeam(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := s.Guard.Identify(r)
	if !ok || id.Subject == "" {
		problem(w, http.StatusUnauthorized, "signed_out", "Sign in with a wallet that can sign for your Squads first.")
		return
	}
	var in struct {
		Multisig   string `json:"multisig"`
		Name       string `json:"name"`
		VaultIndex int    `json:"vault_index"`
	}
	if err := readJSON(r, &in); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send your Squads address, a team name and the vault index.")
		return
	}
	in.Multisig, in.Name = strings.TrimSpace(in.Multisig), strings.TrimSpace(in.Name)
	if len(in.Multisig) < 32 || len(in.Multisig) > 44 {
		problem(w, http.StatusBadRequest, "bad_multisig", "That is not a Solana address.")
		return
	}
	if in.Name == "" || len(in.Name) > 80 {
		problem(w, http.StatusBadRequest, "bad_name", "Give the team a name of at most 80 characters.")
		return
	}
	if in.VaultIndex < 0 || in.VaultIndex > 255 {
		problem(w, http.StatusBadRequest, "bad_vault", "The vault index is a number from 0 to 255.")
		return
	}
	if !s.limit(w, r, "user:"+id.Subject, "register") {
		return
	}
	if s.MaxTeamsPerWallet > 0 {
		var n int
		if err := s.Store.Pool.QueryRow(ctx, `select count(*) from mandate.team where created_by = $1 and status <> 'deleted'`, id.Subject).Scan(&n); err != nil {
			internalError(w, err)
			return
		}
		if n >= s.MaxTeamsPerWallet {
			problem(w, http.StatusTooManyRequests, "too_many_teams", "This wallet has registered as many teams as the service allows.")
			return
		}
	}
	if _, err := s.Store.TeamByMultisig(ctx, in.Multisig); err == nil {
		problem(w, http.StatusConflict, "registered", "This Squads is already on Mandate. Sign in with a member's wallet to see it.")
		return
	}
	t, err := s.Chain.Treasury(ctx, in.Multisig, uint8(in.VaultIndex), "")
	if err != nil {
		problem(w, http.StatusBadGateway, "chain", "Could not read your Squads from Solana. Try again in a minute.")
		return
	}
	if t.Status == "not_found" {
		problem(w, http.StatusNotFound, "not_found", "There is no Squads at that address.")
		return
	}
	members := map[string][]string{}
	isMember := false
	for _, m := range t.Members {
		members[m.Address] = m.Permissions
		if m.Address == id.Subject {
			isMember = true
		}
	}
	if !isMember {
		problem(w, http.StatusForbidden, "not_member", "Your wallet is not a member of that Squads, so it cannot connect it.")
		return
	}
	key, err := s.SealKey()
	if err != nil {
		problem(w, http.StatusServiceUnavailable, "no_master_key", "Mandate cannot make the agent's key: the service is not set up for it. Ask the service operator.")
		return
	}
	pub, sealed, err := keystore.Generate(key)
	if err != nil {
		internalError(w, err)
		return
	}
	team, err := s.Store.CreateTeam(ctx, in.Name, in.Multisig, in.VaultIndex, id.Subject, false)
	if err != nil {
		internalError(w, err)
		return
	}
	if err := s.Store.SetMembers(ctx, team.ID, members); err != nil {
		internalError(w, err)
		return
	}
	if err := s.Store.PutAgentKey(ctx, store.AgentKeyRow{TeamID: team.ID, Pubkey: pub, Sealed: sealed.Bytes, KeyID: sealed.KeyID, Source: "generated"}); err != nil {
		internalError(w, err)
		return
	}
	if _, err := s.Store.EnsureTreasury(ctx, team); err != nil {
		internalError(w, err)
		return
	}
	_, _ = s.Store.Emit(ctx, team.ID, "team_registered", "team", "The team was added. In Squads, add the agent's key as a member that can propose and nothing else.")
	s.startCheck(team, "boot")
	writeJSON(w, http.StatusCreated, map[string]any{
		"team":  teamOut{team.ID, team.Name, false, false},
		"agent": map[string]any{"address": pub, "source": "generated"},
		"sentence": "Connected. In Squads, add " + pub + " as a member that can propose and nothing else. " +
			"The agent can never sign or move money.",
	})
}

func (s *Server) getAgent(w http.ResponseWriter, r *http.Request, c Ctx) {
	k, err := s.Store.AgentKey(r.Context(), c.Team.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"address": nil, "source": nil})
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"address": k.Pubkey, "source": k.Source})
}

// putAgent is PUT /api/team/agent: {generate: true} makes a new key, or
// {secret: [64 numbers]} brings the team's own (sealed at once, never
// shown again). The old key stops being used.
func (s *Server) putAgent(w http.ResponseWriter, r *http.Request, c Ctx) {
	if c.Team.IsDemo {
		problem(w, http.StatusConflict, "demo", "The demo team's agent key cannot be changed.")
		return
	}
	var in struct {
		Generate bool  `json:"generate"`
		Raw      []int `json:"secret"`
	}
	if err := readJSON(r, &in); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send {generate: true} or {secret: [64 numbers]}.")
		return
	}
	if !s.limit(w, r, "team:"+itoa(int(c.Team.ID)), "key") {
		return
	}
	key, err := s.SealKey()
	if err != nil {
		problem(w, http.StatusServiceUnavailable, "no_master_key", "Mandate cannot store the agent's key: the service is not set up for it. Ask the service operator.")
		return
	}
	var pub, source string
	var sealed keystore.Sealed
	switch {
	case in.Generate && in.Raw == nil:
		pub, sealed, err = keystore.Generate(key)
		source = "generated"
	case !in.Generate && len(in.Raw) > 0:
		secret := make([]byte, len(in.Raw))
		for i, n := range in.Raw {
			if n < 0 || n > 255 {
				problem(w, http.StatusBadRequest, "bad_key", keystore.ErrImport.Error())
				return
			}
			secret[i] = byte(n)
		}
		pub, sealed, err = keystore.Import(key, secret)
		clear(secret)
		clear(in.Raw)
		source = "uploaded"
		if err != nil {
			problem(w, http.StatusBadRequest, "bad_key", err.Error())
			return
		}
	default:
		problem(w, http.StatusBadRequest, "bad_body", "Send {generate: true} or {secret: [64 numbers]}, not both.")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if err := s.Store.PutAgentKey(r.Context(), store.AgentKeyRow{TeamID: c.Team.ID, Pubkey: pub, Sealed: sealed.Bytes, KeyID: sealed.KeyID, Source: source}); err != nil {
		internalError(w, err)
		return
	}
	_, _ = s.Store.Emit(r.Context(), c.Team.ID, "agent_key_changed", "team", "The agent's key changed. In Squads, add the new key as a member that can propose and nothing else.")
	writeJSON(w, http.StatusOK, map[string]any{"address": pub, "source": source})
}

// deleteTeam is DELETE /api/team: the team and everything it owns are
// deleted (PRODUCT-PRINCIPLES: a user can delete their data).
func (s *Server) deleteTeam(w http.ResponseWriter, r *http.Request, c Ctx) {
	if c.Team.IsDemo {
		problem(w, http.StatusConflict, "demo", "The demo team cannot be deleted.")
		return
	}
	if err := s.Store.DeleteTeam(r.Context(), c.Team.ID); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sentence": "The team and all its data are deleted. In Squads, remove the agent's key from your members."})
}

// startCheck runs a check in the background unless one is running for the
// team, and reports whether it started.
func (s *Server) startCheck(team store.Team, trigger string) bool {
	if s.Runner == nil {
		return false
	}
	if _, busy := s.running.LoadOrStore(team.ID, struct{}{}); busy {
		return false
	}
	go func() {
		defer s.running.Delete(team.ID)
		ctx, cancel := context.WithTimeout(context.Background(), maxCheck)
		defer cancel()
		_, _ = s.Runner.Run(ctx, team, trigger)
	}()
	return true
}
