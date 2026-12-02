package clients

import (
	"context"
	"encoding/json"
	"fmt"
)

// HeliusDAS is Helius's Digital Asset Standard API: getTokenAccounts by mint
// for the holder sets (brief 6.6) and getAsset for a candidate's metadata.
// 10 credits a call; 10 calls a second on Developer, shared by app.
type HeliusDAS struct {
	url string // keyed
	vx  *vendorCaller
}

// DASPageMax is the most token accounts one getTokenAccounts page returns.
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

// DASTokenAccountsPage is one getTokenAccounts page. Cursor continues the
// listing; an empty page or an empty cursor ends it.
type DASTokenAccountsPage struct {
	Total           int               `json:"total"`
	Limit           int               `json:"limit"`
	Cursor          string            `json:"cursor"`
	LastIndexedSlot uint64            `json:"last_indexed_slot"`
	Accounts        []DASTokenAccount `json:"token_accounts"`
}

// TokenAccounts reads one page of a mint's token accounts (10 credits),
// starting at cursor ("" for the first page).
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

// HolderSet is a mint's holders from every page read: owner to the sum of
// its accounts' amounts, owners with a zero balance left out.
type HolderSet struct {
	Mint            string
	Owners          map[string]uint64
	Accounts        int    // token accounts seen, zero balances included
	Pages           int    // pages read (each 10 credits)
	Complete        bool   // false when maxPages stopped the read
	LastIndexedSlot uint64 // the highest the pages reported
}

// HolderSet reads a mint's token accounts page by page by cursor, at most
// maxPages pages (0 means no limit), and folds them into owners. A token
// over the limit returns Complete false; the desk reads such a set less
// often (brief 5.1).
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

// DASAsset is the part of getAsset the desk keeps for meme_mints: name,
// symbol, the metadata URI, the token program, supply and decimals.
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

// Asset reads one asset's metadata (10 credits). A missing asset is an
// RPCError from the vendor.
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
