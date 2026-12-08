package checkup

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/squads"
)

// key makes a synthetic address from a name, at run time, so no address is
// written in the source.
func key(name string) wallet.PublicKey {
	return wallet.PublicKey(sha256.Sum256([]byte("mandate checkup test " + name)))
}

// fakeRPC answers the JSON-RPC methods the check-up uses from maps, as
// Solana would; anything else is an error. No network.
type fakeRPC struct {
	accounts map[string]fakeAccount      // getAccountInfo
	sigs     map[string][]sigInfo        // getSignaturesForAddress
	txs      map[string]any              // getTransaction (marshalled as is)
	lamports map[string]uint64           // getBalance
	tokens   map[string][]fakeTokenAc    // getTokenAccountsByOwner (token program only)
	limits   map[string]int              // getProgramAccounts: spending limits by multisig
	noLimits bool                        // getProgramAccounts fails
	vaultTxs map[string]wallet.PublicKey // getProgramAccounts: an open vault transaction's multisig, by its first key
	sigsFail bool                        // getSignaturesForAddress fails
	calls    map[string]int
	mu       sync.Mutex
}

type fakeAccount struct {
	owner wallet.PublicKey
	data  []byte
}

type fakeTokenAc struct {
	mint     string
	amount   uint64
	decimals int
}

func newFake() *fakeRPC {
	return &fakeRPC{accounts: map[string]fakeAccount{}, sigs: map[string][]sigInfo{}, txs: map[string]any{},
		lamports: map[string]uint64{}, tokens: map[string][]fakeTokenAc{}, limits: map[string]int{}, calls: map[string]int{}, vaultTxs: map[string]wallet.PublicKey{}}
}

func (f *fakeRPC) Call(_ context.Context, method string, params any, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[method]++
	ps, _ := params.([]any)
	first, _ := ps[0].(string)
	var res any
	switch method {
	case "getAccountInfo":
		a, ok := f.accounts[first]
		if !ok {
			res = map[string]any{"context": map[string]any{"slot": 100}, "value": nil}
			break
		}
		res = map[string]any{"context": map[string]any{"slot": 100}, "value": map[string]any{"owner": a.owner.String(), "lamports": 1,
			"data": []string{base64.StdEncoding.EncodeToString(a.data), "base64"}}}
	case "getSignaturesForAddress":
		if f.sigsFail {
			return fmt.Errorf("fake RPC: long-term storage did not answer")
		}
		all := f.sigs[first]
		opts, _ := ps[1].(map[string]any)
		limit, _ := opts["limit"].(int)
		before, _ := opts["before"].(string)
		start := 0
		if before != "" {
			for i, s := range all {
				if s.Signature == before {
					start = i + 1
				}
			}
		}
		end := min(len(all), start+limit)
		res = all[start:end]
	case "getTransaction":
		res = f.txs[first]
	case "getMultipleAccounts":
		keys, _ := ps[0].([]string)
		vals := []any{}
		for _, k := range keys {
			if l := f.lamports[k]; l > 0 {
				vals = append(vals, map[string]any{"lamports": l})
			} else {
				vals = append(vals, nil)
			}
		}
		res = map[string]any{"context": map[string]any{"slot": 100}, "value": vals}
	case "getBalance":
		res = map[string]any{"context": map[string]any{"slot": 100}, "value": f.lamports[first]}
	case "getTokenAccountsByOwner":
		prog, _ := ps[1].(map[string]any)
		var vals []any
		if prog["programId"] == wallet.TokenProgram.String() {
			for i, t := range f.tokens[first] {
				vals = append(vals, map[string]any{"pubkey": key(first + strconv.Itoa(i)).String(), "account": map[string]any{"data": map[string]any{
					"parsed": map[string]any{"info": map[string]any{"mint": t.mint, "owner": first,
						"tokenAmount": map[string]any{"amount": strconv.FormatUint(t.amount, 10), "decimals": t.decimals}}}}}})
			}
		}
		if vals == nil {
			vals = []any{}
		}
		res = map[string]any{"context": map[string]any{"slot": 100}, "value": vals}
	case "getProgramAccounts":
		if f.noLimits {
			return fmt.Errorf("fake RPC: getProgramAccounts timed out")
		}
		opts, _ := ps[1].(map[string]any)
		filters, _ := opts["filters"].([]any)
		ms := ""
		for _, x := range filters {
			mc := x.(map[string]any)["memcmp"].(map[string]any)
			if mc["offset"] == 8 {
				ms, _ = mc["bytes"].(string)
			}
			if off, _ := mc["offset"].(int); off >= 94 && off <= 97 {
				v, _ := mc["bytes"].(string)
				accs := []any{}
				if m, ok := f.vaultTxs[v]; ok && off == 94 {
					accs = append(accs, map[string]any{"account": map[string]any{"data": []string{base64.StdEncoding.EncodeToString(m[:]), "base64"}}})
				}
				res = accs
			}
		}
		if res != nil {
			break
		}
		accs := []any{}
		for i := range f.limits[ms] {
			accs = append(accs, map[string]any{"pubkey": key(ms + " limit " + strconv.Itoa(i)).String()})
		}
		res = accs
	default:
		return fmt.Errorf("fake RPC: no answer for %s", method)
	}
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// multisig adds a Squads multisig account and returns its address.
func (f *fakeRPC) multisig(name string, threshold uint16, timeLock uint32, config wallet.PublicKey, members ...squads.Member) wallet.PublicKey {
	ms := key(name)
	f.accounts[ms.String()] = fakeAccount{owner: squads.ProgramID, data: squads.EncodeMultisig(&squads.Multisig{
		CreateKey: key(name + " create"), ConfigAuthority: config, Threshold: threshold, TimeLock: timeLock, Members: members})}
	return ms
}

func signers(n int, prefix string) []squads.Member {
	var out []squads.Member
	for i := range n {
		out = append(out, squads.Member{Key: key(fmt.Sprintf("%s %d", prefix, i)), Permissions: squads.PermInitiate | squads.PermVote | squads.PermExecute})
	}
	return out
}

// tx is a "json" getTransaction answer.
type tx struct {
	Slot      uint64         `json:"slot"`
	BlockTime int64          `json:"blockTime"`
	Meta      map[string]any `json:"meta"`
	Tx        map[string]any `json:"transaction"`
}

func makeTx(at int64, keys []string, ixs []map[string]any, pre, post []map[string]any) tx {
	return tx{Slot: 200, BlockTime: at, Meta: map[string]any{"err": nil, "preTokenBalances": pre, "postTokenBalances": post,
		"loadedAddresses": map[string]any{"writable": []string{}, "readonly": []string{}}, "innerInstructions": []any{}},
		Tx: map[string]any{"message": map[string]any{"accountKeys": keys, "instructions": ixs}}}
}

func tokenBal(idx int, mint, owner string, amount uint64, decimals int) map[string]any {
	return map[string]any{"accountIndex": idx, "mint": mint, "owner": owner,
		"uiTokenAmount": map[string]any{"amount": strconv.FormatUint(amount, 10), "decimals": decimals}}
}
