package squads

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Caller makes one Solana JSON-RPC call.
type Caller interface {
	Call(ctx context.Context, method string, params any, out any) error
}

// MemberPlaces is how many member places are looked at: a wallet is found
// in a multisig when it is one of its first MemberPlaces members.
const MemberPlaces = 10

// membersAt is where the first member's key sits in a Multisig account: the
// discriminator, create_key, config_authority, threshold, time_lock, the
// two transaction indexes, then rent_collector (an option: 1 byte with no
// key, 33 with one), bump and the members' length (state/multisig.rs).
var membersAt = []int{8 + 32 + 32 + 2 + 4 + 8 + 8 + 1 + 1 + 4, 8 + 32 + 32 + 2 + 4 + 8 + 8 + 33 + 1 + 4}

// ErrMembersRead is said when none of the reads came back.
var ErrMembersRead = errors.New("Mandate could not read your Squads teams from Solana just now. Try again in a minute.")

// MultisigsOf lists the Squads v4 multisigs that have member among their
// first MemberPlaces members, read from Solana by place (each member is a
// key and a permissions byte), and confirmed by decoding each account.
// complete is false when some of the reads were not answered.
func MultisigsOf(ctx context.Context, c Caller, member wallet.PublicKey) (out []wallet.PublicKey, complete bool, err error) {
	type q struct{ off int }
	var qs []q
	for _, at := range membersAt {
		for i := range MemberPlaces {
			qs = append(qs, q{at + 33*i})
		}
	}
	var (
		mu     sync.Mutex
		found  = map[wallet.PublicKey]bool{}
		failed int
		wg     sync.WaitGroup
		gate   = make(chan struct{}, 4)
	)
	for _, x := range qs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate <- struct{}{}
			defer func() { <-gate }()
			var accs []struct {
				Pubkey  string `json:"pubkey"`
				Account struct {
					Data []string `json:"data"`
				} `json:"account"`
			}
			disc := MultisigDiscriminator
			var raw json.RawMessage
			err := c.Call(ctx, "getProgramAccounts", []any{ProgramID.String(), map[string]any{
				"encoding": "base64", "commitment": wallet.Confirmed,
				"filters": []any{
					map[string]any{"memcmp": map[string]any{"offset": 0, "bytes": wallet.Base58Encode(disc[:])}},
					map[string]any{"memcmp": map[string]any{"offset": x.off, "bytes": member.String()}},
				}}}, &raw)
			if err == nil {
				err = json.Unmarshal(raw, &accs)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed++
				return
			}
			for _, a := range accs {
				k, err := wallet.ParsePublicKey(a.Pubkey)
				if err != nil || len(a.Account.Data) == 0 {
					continue
				}
				b, err := base64.StdEncoding.DecodeString(a.Account.Data[0])
				if err != nil {
					continue
				}
				if m, err := DecodeMultisig(b); err == nil {
					if _, ok := m.Member(member); ok {
						found[k] = true
					}
				}
			}
		}()
	}
	wg.Wait()
	if failed == len(qs) {
		return nil, false, ErrMembersRead
	}
	out = make([]wallet.PublicKey, 0, len(found))
	for k := range found {
		out = append(out, k)
	}
	return out, failed == 0, nil
}
