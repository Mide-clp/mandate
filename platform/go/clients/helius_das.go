package clients

import (
	"context"
	"encoding/json"
	"fmt"
)

// HeliusDAS is the Helius Digital Asset Standard API.
// getTokenAccounts by mint gives the holder sets. getAsset gives the metadata of a candidate.
// Each call costs 10 credits. Developer allows 10 calls a second, shared by the apps.
type HeliusDAS struct {
	url string // keyed
	vx  *vendorCaller
}

// DASPageMax is the maximum number of token accounts on one getTokenAccounts page.
const DASPageMax = 1000

// DASTokenAccount is one token account of a mint. Amount is in base units.
type DASTokenAccount struct {
	Address         string `json:"address"`
	Mint            string `json:"mint"`
	Owner           string `json:"owner"`
	Amount          uint64 `json:"amount"`
	DelegatedAmount uint64 `json:"delegated_amount"`
	Frozen          bool   `json:"frozen"`
}

// DASTokenAccountsPage is one getTokenAccounts page.
// Cursor gives the next page. An empty page or an empty cursor is the end.
type DASTokenAccountsPage struct {
	Total           int               `json:"total"`
	Limit           int               `json:"limit"`
	Cursor          string            `json:"cursor"`
	LastIndexedSlot uint64            `json:"last_indexed_slot"`
	Accounts        []DASTokenAccount `json:"token_accounts"`
}

// TokenAccounts reads one page of the token accounts of a mint (10 credits).
// It starts at cursor. "" gives the first page.
func (d *HeliusDAS) TokenAccounts(ctx context.Context, mint, cursor string, limit int) (*DASTokenAccountsPage, *Resp, error) {
	if limit <= 0 || limit > DASPageMax {
		limit = DASPageMax
	}
	params := map[string]any{"mint": mint, "limit": limit}
	if cursor != "" {
		params["cursor"] = cursor
	}
	var page DASTokenAccountsPage
	r, err := heliusCall(ctx, d.vx, d.url, "getTokenAccounts", 10, params, &page)
	if err != nil {
		return nil, r, err
	}
	return &page, r, nil
}

// HolderSet holds the holders of a mint from all read pages.
// It maps each owner to the sum of the amounts in its accounts.
// It leaves out owners with a zero balance.
type HolderSet struct {
	Mint            string
	Owners          map[string]uint64
	Accounts        int    // token accounts read, including zero balances
	Pages           int    // pages read (each 10 credits)
	Complete        bool   // false when maxPages stopped the read
	LastIndexedSlot uint64 // the highest value on the pages
}

// HolderSet reads the token accounts of a mint, page by page with the cursor.
// It reads maxPages pages or fewer. 0 means no limit.
// It adds the accounts together for each owner.
// For a token over the limit, Complete is false. The desk reads such a set less often.
func (d *HeliusDAS) HolderSet(ctx context.Context, mint string, maxPages int) (*HolderSet, error) {
	set := &HolderSet{Mint: mint, Owners: map[string]uint64{}}
	cursor := ""
	for {
		if maxPages > 0 && set.Pages >= maxPages {
			return set, nil
		}
		page, _, err := d.TokenAccounts(ctx, mint, cursor, DASPageMax)
		if err != nil {
			return set, err
		}
		set.Pages++
		if page.LastIndexedSlot > set.LastIndexedSlot {
			set.LastIndexedSlot = page.LastIndexedSlot
		}
		for _, a := range page.Accounts {
			set.Accounts++
			if a.Amount == 0 {
				continue
			}
			set.Owners[a.Owner] += a.Amount
		}
		if len(page.Accounts) == 0 || page.Cursor == "" || page.Cursor == cursor || len(page.Accounts) < DASPageMax {
			set.Complete = true
			return set, nil
		}
		cursor = page.Cursor
	}
}

// DASAsset is the part of getAsset that the desk keeps for meme_mints.
// It holds the name, symbol, metadata URI, token program, supply and decimals.
type DASAsset struct {
	ID            string
	Interface     string
	Name          string
	Symbol        string
	Description   string
	TokenStandard string
	JSONURI       string
	Mutable       bool
	Burnt         bool
	Authorities   []string
	TokenProgram  string
	Decimals      int
	Supply        uint64
	Raw           json.RawMessage
}

// Asset reads the metadata of one asset (10 credits).
// For a missing asset, the vendor returns an RPCError.
func (d *HeliusDAS) Asset(ctx context.Context, id string) (*DASAsset, *Resp, error) {
	var raw json.RawMessage
	r, err := heliusCall(ctx, d.vx, d.url, "getAsset", 10, map[string]any{"id": id}, &raw)
	if err != nil {
		return nil, r, err
	}
	if len(raw) == 0 {
		return nil, r, fmt.Errorf("getAsset %s: empty result", id)
	}
	var a struct {
		ID        string `json:"id"`
		Interface string `json:"interface"`
		Mutable   bool   `json:"mutable"`
		Burnt     bool   `json:"burnt"`
		Content   struct {
			JSONURI  string `json:"json_uri"`
			Metadata struct {
				Name          string `json:"name"`
				Symbol        string `json:"symbol"`
				Description   string `json:"description"`
				TokenStandard string `json:"token_standard"`
			} `json:"metadata"`
		} `json:"content"`
		Authorities []struct {
			Address string `json:"address"`
		} `json:"authorities"`
		TokenInfo struct {
			Decimals     int    `json:"decimals"`
			Supply       uint64 `json:"supply"`
			TokenProgram string `json:"token_program"`
		} `json:"token_info"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, r, fmt.Errorf("decode getAsset: %w", err)
	}
	out := &DASAsset{ID: a.ID, Interface: a.Interface, Name: a.Content.Metadata.Name, Symbol: a.Content.Metadata.Symbol,
		Description: a.Content.Metadata.Description, TokenStandard: a.Content.Metadata.TokenStandard, JSONURI: a.Content.JSONURI,
		Mutable: a.Mutable, Burnt: a.Burnt, TokenProgram: a.TokenInfo.TokenProgram, Decimals: a.TokenInfo.Decimals,
		Supply: a.TokenInfo.Supply, Raw: raw}
	for _, au := range a.Authorities {
		out.Authorities = append(out.Authorities, au.Address)
	}
	return out, r, nil
}
