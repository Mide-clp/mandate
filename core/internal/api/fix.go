package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/store"
)

// fixView is a proposal's "fix" object (F10 swap proposals): what the fix
// does, the swap price check's figures and the route ladder's rung. nil
// (JSON null) for a proposal stored before fixes were recorded.
//
//	kind          "swap" or "transfer"
//	sell_mint, sell_symbol, sell_amount (whole tokens)
//	buy_mint, buy_symbol
//	min_received  the route's minimum, whole tokens of the buy token; null
//	              for a transfer or when no route was asked for
//	expected_out  the plan's estimate from pool depth, whole tokens
//	sentence      "Sell 3,790,000 ORBT for at least 153,960 USDC."
//	price_check   {ok, sentence, figures: {sell_price_usd, buy_price_usd,
//	              buy_price_assumed, value_usd, implied_out_tokens,
//	              min_received_tokens, shortfall_pct, max_gap_pct, ...}};
//	              null when the check did not run on a swap
//	ladder        {rung, reason, steps: [{rung, used, why, bytes, hops,
//	              min_received}]}; rung "" when no route was asked for
//	route         {hops, amms, price_impact_pct, slippage_bps, bytes,
//	              split, lookup_tables, ...}; null for a transfer
func fixView(f *store.ProposalFix) map[string]any {
	if f == nil {
		return nil
	}
	steps := json.RawMessage(f.Ladder)
	if len(steps) == 0 {
		steps = json.RawMessage("[]")
	}
	return map[string]any{
		"kind": f.Kind, "sell_mint": f.SellMint, "sell_symbol": f.SellSymbol, "sell_amount": f.SellAmount,
		"buy_mint": f.BuyMint, "buy_symbol": f.BuySymbol, "min_received": f.MinReceived, "expected_out": f.ExpectedOut,
		"sentence":    fixSentence(f),
		"price_check": rawOrNil(f.Price),
		"ladder":      map[string]any{"rung": f.Rung, "reason": f.RungReason, "steps": steps},
		"route":       rawOrNil(f.Route),
	}
}

func rawOrNil(b json.RawMessage) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return b
}

func fewWords(v float64) string {
	if v >= 1000 {
		return guard.FormatAmount(uint64(math.Floor(v)), 0)
	}
	return guard.FormatAmount(uint64(math.Floor(v*100)), 2)
}

func fixSentence(f *store.ProposalFix) string {
	sym := f.SellSymbol
	if sym == "" {
		sym = "tokens"
	}
	amt := "the planned amount of"
	if f.SellAmount != nil {
		amt = fewWords(*f.SellAmount)
	}
	if f.Kind == "transfer" {
		return fmt.Sprintf("Move %s %s from the treasury to the trading account, for the signers to sell.", amt, sym)
	}
	if f.MinReceived != nil {
		return fmt.Sprintf("Sell %s %s for at least %s %s.", amt, sym, fewWords(*f.MinReceived), f.BuySymbol)
	}
	return fmt.Sprintf("Sell %s %s for %s.", amt, sym, f.BuySymbol)
}

// withFixes adds "fix" to each listed proposal row (same order as ps).
func withFixes(ctx context.Context, st *store.Store, teamID int64, ps []store.ProposalRow, rows []map[string]any) error {
	ids := make([]int64, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	fixes, err := st.ProposalFixes(ctx, teamID, ids)
	if err != nil {
		return err
	}
	for i, p := range ps {
		var v map[string]any
		if f, ok := fixes[p.ID]; ok {
			v = fixView(&f)
		}
		rows[i]["fix"] = v
	}
	return nil
}

// fixOf is one proposal's "fix".
func fixOf(ctx context.Context, st *store.Store, teamID, id int64) (map[string]any, error) {
	f, err := st.ProposalFixOf(ctx, teamID, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return fixView(&f), nil
}
