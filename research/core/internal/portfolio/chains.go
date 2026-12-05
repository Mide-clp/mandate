package portfolio

// Where each crypto asset lives and why a price is missing, for the
// watchlist cards and the book (15 Oct 2026; migration 0044). Kept apart
// from the list and book code so the two read one answer.

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/identity"
	"github.com/mide-clp/mandate/research/core/internal/prices"
)

// LivePriceWait bounds a list's live quote: what has not answered by then
// is served from the newest stored mark, with its time, so a slow source
// never leaves a card saying nothing.
const LivePriceWait = 5 * time.Second

// StaleAfter is how old the newest stored mark may be before the book says
// the price is out of date (the scheduler marks every 30 minutes).
const StaleAfter = 2 * time.Hour

// tokenRow is what subject_tokens holds for one subject.
type tokenRow struct {
	CoinGeckoID, HomeChain, HomeAddress, HomeSource string
	Native                                          *bool
	// CMCID and CMCMain: the CoinMarketCap id and whether it is asked
	// first (migration 0048).
	CMCID   int
	CMCMain bool
}

// subjectRow is the part of subjects and subject_tokens the places read.
type subjectRow struct {
	Kind, Chain, Identifier, Symbol, MetaCG string
	Token                                   *tokenRow
}

func loadSubjectRows(ctx context.Context, pool *pgxpool.Pool, ids []string) (map[string]subjectRow, error) {
	out := map[string]subjectRow{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `select s.id::text, s.kind, coalesce(s.chain, ''), coalesce(s.identifier, ''), coalesce(s.symbol, ''),
			coalesce(s.meta->>'coingecko_id', ''), t.subject_id is not null,
			coalesce(t.coingecko_id, ''), coalesce(t.home_chain, ''), coalesce(t.home_address, ''), coalesce(t.home_source, ''), t.native,
			coalesce(t.cmc_id, 0), coalesce(t.cmc_main_since is not null, false)
		from subjects s left join subject_tokens t on t.subject_id = s.id where s.id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var r subjectRow
		var has bool
		var t tokenRow
		if err := rows.Scan(&id, &r.Kind, &r.Chain, &r.Identifier, &r.Symbol, &r.MetaCG, &has,
			&t.CoinGeckoID, &t.HomeChain, &t.HomeAddress, &t.HomeSource, &t.Native, &t.CMCID, &t.CMCMain); err != nil {
			return nil, err
		}
		if has {
			r.Token = &t
		}
		out[id] = r
	}
	return out, rows.Err()
}

// coinID is the CoinGecko id the price sources use for a subject: the
// resolver's, else one written on the subject's meta.
func (r subjectRow) coinID() string {
	if r.Token != nil && r.Token.CoinGeckoID != "" {
		return r.Token.CoinGeckoID
	}
	return strings.TrimSpace(r.MetaCG)
}

func (r subjectRow) place() *identity.Place {
	in := identity.PlaceInput{Kind: r.Kind, Chain: r.Chain, Identifier: r.Identifier, CoinGeckoID: r.coinID()}
	if t := r.Token; t != nil {
		in.HomeChain, in.HomeAddress, in.HomeSource, in.Native = t.HomeChain, t.HomeAddress, t.HomeSource, t.Native
	}
	return identity.PlaceOf(in)
}

func (r subjectRow) target(id string) prices.Target {
	t := prices.Target{SubjectID: id, Kind: r.Kind, Chain: r.Chain, Identifier: r.Identifier, Symbol: r.Symbol, CoinGeckoID: r.coinID()}
	if r.Token != nil {
		t.CMCID, t.CMCMain = r.Token.CMCID, r.Token.CMCMain
	}
	return t
}

// WithChains fills each item's place (chain, native coin or not known, and
// a token's address with its explorer).
func WithChains(ctx context.Context, pool *pgxpool.Pool, items []WatchItem) []WatchItem {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.SubjectID)
	}
	rows, err := loadSubjectRows(ctx, pool, ids)
	if err != nil {
		return items
	}
	for i := range items {
		if r, ok := rows[items[i].SubjectID]; ok {
			items[i].Place = r.place()
		}
	}
	return items
}

// withBookPlaces fills each holding's place and, when its price is missing
// or out of date, why in words.
func withBookPlaces(ctx context.Context, pool *pgxpool.Pool, hs []Holding, marks map[string]Mark, now time.Time) []Holding {
	ids := make([]string, 0, len(hs))
	for _, h := range hs {
		ids = append(ids, h.SubjectID)
	}
	rows, err := loadSubjectRows(ctx, pool, ids)
	if err != nil {
		return hs
	}
	ref := prices.Shared(pool)
	for i := range hs {
		r, ok := rows[hs[i].SubjectID]
		if !ok {
			continue
		}
		hs[i].Place = r.place()
		if r.Kind == "cash" {
			continue
		}
		m, priced := marks[hs[i].SubjectID]
		if priced && now.Sub(m.TS) < StaleAfter {
			continue
		}
		why := ref.Why(hs[i].SubjectID)
		if why == "" {
			why = prices.Why(r.target(hs[i].SubjectID))
		}
		if why == "" {
			why = "the last price check did not reach it; the next one tries again"
		}
		hs[i].PriceWhy = why
	}
	return hs
}

// quoteItems is ItemPrices' quote: live within LivePriceWait, then the
// newest stored mark for what did not answer, then the reason.
func quoteItems(ctx context.Context, pool *pgxpool.Pool, src *prices.Sources, items []WatchItem, now time.Time) map[string]map[string]any {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.SubjectID)
	}
	rows, _ := loadSubjectRows(ctx, pool, ids)
	targets := make([]prices.Target, 0, len(items))
	for _, it := range items {
		r, ok := rows[it.SubjectID]
		if !ok {
			r = subjectRow{Kind: it.Kind, Chain: it.Chain, Identifier: it.Identifier, Symbol: it.Symbol}
		}
		targets = append(targets, r.target(it.SubjectID))
	}
	qctx, cancel := context.WithTimeout(ctx, LivePriceWait)
	marks, _, why := prices.QuoteWhy(qctx, src, targets, now)
	cancel()
	prices.Explain(ctx, pool, targets, why)
	by := map[string]prices.Mark{}
	for _, m := range marks {
		by[m.SubjectID] = m
	}
	var missing []string
	for _, it := range items {
		if _, ok := by[it.SubjectID]; !ok {
			missing = append(missing, it.SubjectID)
		}
	}
	stored, _ := LatestMarks(ctx, pool, missing)

	out := map[string]map[string]any{}
	for _, it := range items {
		row := map[string]any{"price": nil, "asset_type": it.AssetType, "subject_id": it.SubjectID}
		var p float64
		if m, ok := by[it.SubjectID]; ok {
			p = m.Price
			row["price"], row["source"] = m.Price, m.Source
			if m.Liquidity != nil {
				row["liquidity_usd"] = *m.Liquidity
			}
		} else if s, ok := stored[it.SubjectID]; ok && s.Price > 0 {
			p = s.Price
			row["price"], row["source"], row["as_of"], row["stored"] = s.Price, "stored", s.TS, true
			if now.Sub(s.TS) >= StaleAfter {
				row["stale"] = true
				row["why"] = whyOr(why[it.SubjectID], "the live sources did not answer")
			}
		} else {
			row["why"] = whyOr(why[it.SubjectID], "the price sources did not answer in time; the next check tries again")
		}
		if p > 0 && it.EntryPrice != nil && *it.EntryPrice > 0 {
			row["change_pct"] = (p - *it.EntryPrice) / *it.EntryPrice * 100
		}
		out[it.ID] = row
	}
	return out
}

func whyOr(why, fallback string) string {
	if why != "" {
		return why
	}
	return fallback
}
