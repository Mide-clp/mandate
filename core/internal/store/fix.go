package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ProposalFix is what a proposal's fix does (F10): a swap through a
// Jupiter route, or a transfer to the trading account when no route fits.
// Amounts are whole tokens. It lives beside the proposal row, one per
// proposal.
type ProposalFix struct {
	ProposalID  int64    `json:"-"`
	Kind        string   `json:"kind"` // "swap" or "transfer"
	SellMint    string   `json:"sell_mint"`
	SellSymbol  string   `json:"sell_symbol"`
	SellAmount  *float64 `json:"sell_amount"`
	BuyMint     string   `json:"buy_mint"`
	BuySymbol   string   `json:"buy_symbol"`
	MinReceived *float64 `json:"min_received"` // the route's minimum; nil when no route was used
	ExpectedOut *float64 `json:"expected_out"` // the plan's estimate from pool depth
	// Rung is the route ladder's step that was used: max_accounts_40,
	// max_accounts_30, direct_routes, two_transactions or transfer; "" when
	// no route was asked for (filing off, no key).
	Rung       string          `json:"rung"`
	RungReason string          `json:"rung_reason"`
	Ladder     json.RawMessage `json:"ladder"` // every step tried: [{rung, used, why, bytes, hops, min_received}]
	Price      json.RawMessage `json:"price"`  // the swap price check's figures; null for a transfer
	Route      json.RawMessage `json:"route"`  // hops, AMM labels, price impact, slippage; null for a transfer
	CreatedAt  time.Time       `json:"-"`
}

func rawOr(b json.RawMessage, def string) []byte {
	if len(b) == 0 {
		return []byte(def)
	}
	return b
}

func rawNull(b json.RawMessage) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return []byte(b)
}

// SetProposalFix stores or replaces a proposal's fix.
func (s *Store) SetProposalFix(ctx context.Context, teamID, proposalID int64, f ProposalFix) error {
	_, err := s.Pool.Exec(ctx, `insert into mandate.proposal_fix (proposal_id, team_id, kind, sell_mint, sell_symbol, sell_amount,
		buy_mint, buy_symbol, min_received, expected_out, rung, rung_reason, ladder, price, route)
		select $2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
		where exists (select 1 from mandate.proposal where id = $2 and team_id = $1)
		on conflict (proposal_id) do update set kind = excluded.kind, sell_mint = excluded.sell_mint, sell_symbol = excluded.sell_symbol,
		sell_amount = excluded.sell_amount, buy_mint = excluded.buy_mint, buy_symbol = excluded.buy_symbol, min_received = excluded.min_received,
		expected_out = excluded.expected_out, rung = excluded.rung, rung_reason = excluded.rung_reason, ladder = excluded.ladder,
		price = excluded.price, route = excluded.route`,
		teamID, proposalID, f.Kind, f.SellMint, f.SellSymbol, f.SellAmount, f.BuyMint, f.BuySymbol, f.MinReceived, f.ExpectedOut,
		f.Rung, f.RungReason, rawOr(f.Ladder, "[]"), rawNull(f.Price), rawNull(f.Route))
	return err
}

const fixCols = `proposal_id, kind, sell_mint, sell_symbol, sell_amount::float8, buy_mint, buy_symbol, min_received::float8,
	expected_out::float8, rung, rung_reason, ladder, price, route, created_at`

func scanFix(row pgx.Row) (ProposalFix, error) {
	var f ProposalFix
	err := row.Scan(&f.ProposalID, &f.Kind, &f.SellMint, &f.SellSymbol, &f.SellAmount, &f.BuyMint, &f.BuySymbol, &f.MinReceived,
		&f.ExpectedOut, &f.Rung, &f.RungReason, &f.Ladder, &f.Price, &f.Route, &f.CreatedAt)
	return f, err
}

// ProposalFixOf returns a proposal's fix; ErrNotFound when none was stored
// (proposals written before swap proposals).
func (s *Store) ProposalFixOf(ctx context.Context, teamID, proposalID int64) (ProposalFix, error) {
	f, err := scanFix(s.Pool.QueryRow(ctx, `select `+fixCols+` from mandate.proposal_fix where team_id = $1 and proposal_id = $2`, teamID, proposalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ProposalFix{}, ErrNotFound
	}
	return f, err
}

// ProposalFixes returns the fixes of a team's proposals by proposal id.
func (s *Store) ProposalFixes(ctx context.Context, teamID int64, ids []int64) (map[int64]ProposalFix, error) {
	out := map[int64]ProposalFix{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `select `+fixCols+` from mandate.proposal_fix where team_id = $1 and proposal_id = any($2)`, teamID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		f, err := scanFix(rows)
		if err != nil {
			return nil, err
		}
		out[f.ProposalID] = f
	}
	return out, rows.Err()
}
