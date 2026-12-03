package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// AgentKeyRow is a team's sealed agent key. Only Pubkey is ever shown.
type AgentKeyRow struct {
	TeamID int64
	Pubkey string
	Sealed []byte
	KeyID  string
	Source string
}

// PutAgentKey stores (or replaces) a team's agent key.
func (s *Store) PutAgentKey(ctx context.Context, k AgentKeyRow) error {
	if k.Sealed == nil {
		k.Sealed = []byte{}
	}
	_, err := s.Pool.Exec(ctx, `insert into mandate.agent_key (team_id, pubkey, sealed, key_id, source) values ($1, $2, $3, $4, $5)
		on conflict (team_id) do update set pubkey = excluded.pubkey, sealed = excluded.sealed, key_id = excluded.key_id,
		source = excluded.source, created_at = now()`, k.TeamID, k.Pubkey, k.Sealed, k.KeyID, k.Source)
	return err
}

// AgentKey returns a team's agent key row.
func (s *Store) AgentKey(ctx context.Context, teamID int64) (AgentKeyRow, error) {
	var k AgentKeyRow
	err := s.Pool.QueryRow(ctx, `select team_id, pubkey, sealed, key_id, source from mandate.agent_key where team_id = $1`, teamID).
		Scan(&k.TeamID, &k.Pubkey, &k.Sealed, &k.KeyID, &k.Source)
	if errors.Is(err, pgx.ErrNoRows) {
		return k, ErrNotFound
	}
	return k, err
}

// AgentPub returns a team's agent public address, "" when none.
func (s *Store) AgentPub(ctx context.Context, teamID int64) string {
	k, err := s.AgentKey(ctx, teamID)
	if err != nil {
		return ""
	}
	return k.Pubkey
}
