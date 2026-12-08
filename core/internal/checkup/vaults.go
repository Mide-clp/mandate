package checkup

import (
	"context"
	"math"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/vault"
)

// maxVaultIndex is the highest vault index a check-up looks at (0 to 7, as
// the Squads pages do).
const maxVaultIndex = 7

// teamVaults is every vault of a multisig that holds money: the vault the
// check-up found first, then each of vaults 0 to 7 holding SOL (a vault
// holding tokens always holds SOL for their accounts). When Solana cannot
// say, the vault found alone.
func teamVaults(ctx context.Context, c vault.Caller, multisig, found string) []string {
	out := []string{found}
	ms, err := wallet.ParsePublicKey(multisig)
	if err != nil {
		return out
	}
	var keys []string
	for i := uint8(0); i <= maxVaultIndex; i++ {
		v, _, err := squads.VaultAddress(ms, i)
		if err != nil {
			return out
		}
		keys = append(keys, v.String())
	}
	var got struct {
		Value []*struct {
			Lamports uint64 `json:"lamports"`
		} `json:"value"`
	}
	if c.Call(ctx, "getMultipleAccounts", []any{keys, map[string]any{"encoding": "base64", "commitment": wallet.Confirmed,
		"dataSlice": map[string]any{"offset": 0, "length": 0}}}, &got) != nil {
		return out
	}
	for i, v := range got.Value {
		if i < len(keys) && v != nil && v.Lamports > 0 && keys[i] != found {
			out = append(out, keys[i])
		}
	}
	return out
}

// mergeBalances adds several vaults' balances into one, as one treasury:
// the same coin's amounts are added (SOL with SOL), the slot and read time
// are the earliest, and the owner is the first vault's.
func mergeBalances(all []*chainread.Balances) *chainread.Balances {
	if len(all) == 0 {
		return &chainread.Balances{}
	}
	out := &chainread.Balances{Owner: all[0].Owner, Slot: all[0].Slot, ReadAt: all[0].ReadAt}
	at := map[string]int{}
	for _, b := range all {
		if b.Slot != 0 && (out.Slot == 0 || b.Slot < out.Slot) {
			out.Slot = b.Slot
		}
		if !b.ReadAt.IsZero() && (out.ReadAt.IsZero() || b.ReadAt.Before(out.ReadAt)) {
			out.ReadAt = b.ReadAt
		}
		out.Raw = append(out.Raw, b.Raw...)
		for _, it := range b.Items {
			k := it.Mint
			if it.Native {
				k = "native:" + k
			}
			i, ok := at[k]
			if !ok {
				at[k] = len(out.Items)
				out.Items = append(out.Items, it)
				continue
			}
			sum := out.Items[i].Raw + it.Raw
			if sum < out.Items[i].Raw {
				sum = math.MaxUint64
			}
			out.Items[i].Raw = sum
		}
	}
	return out
}

func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// allVaults is every vault address a multisig can have (indexes 0 to 255):
// money moved to any of them stays with the team.
func allVaults(multisig string) []string {
	ms, err := wallet.ParsePublicKey(multisig)
	if err != nil {
		return nil
	}
	out := make([]string, 0, 256)
	for i := 0; i <= 255; i++ {
		if v, _, err := squads.VaultAddress(ms, uint8(i)); err == nil {
			out = append(out, v.String())
		}
	}
	return out
}
