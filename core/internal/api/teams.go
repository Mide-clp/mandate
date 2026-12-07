package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/store"
)

func (s *Server) limit(w http.ResponseWriter, r *http.Request, subject, resource string) bool {
	if s.Limits == nil {
		return true
	}
	if err := s.Limits.Take(r.Context(), subject, resource); err != nil {
		var le *fairuse.LimitError
		if errors.As(err, &le) {
			writeLimit(w, le)
			return false
		}
		internalError(w, err)
		return false
	}
	return true
}

// registerTeam is POST /api/teams {multisig, name, vault_index}: a signed-in
// wallet registers its multisig. The wallet must be a member on chain.
// Mandate holds no key: it reads the Squads from Solana and suggests
// changes, which a member proposes and approves in Squads.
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
	if _, err := s.Store.TeamByMultisig(ctx, in.Multisig); err == nil {
		problem(w, http.StatusConflict, "registered", "This Squads is already on Mandate. Sign in with a member's wallet to see it.")
		return
	}
	t, err := s.Chain.Treasury(ctx, in.Multisig, uint8(in.VaultIndex))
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
	team, code, key, sentence := s.makeTeam(ctx, id.Subject, in.Name, in.Multisig, in.VaultIndex, members)
	if code != 0 {
		problem(w, code, key, sentence)
		return
	}
	s.startCheck(team, "boot")
	writeJSON(w, http.StatusCreated, map[string]any{
		"team":     teamOut{team.ID, team.Name, team.Multisig},
		"sentence": "Connected. " + WatchFixed,
	})
}

// deleteTeam is DELETE /api/team: the team and everything it owns are
// deleted (a user can delete their data).
func (s *Server) deleteTeam(w http.ResponseWriter, r *http.Request, c Ctx) {
	if err := s.Store.DeleteTeam(r.Context(), c.Team.ID); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sentence": "The team and all its data are deleted."})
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
