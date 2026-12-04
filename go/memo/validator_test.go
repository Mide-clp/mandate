package memo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// TestOnLocalValidator sends real memos through a local test validator (the Memo program is built in):
//
//	docker run -d --name lp-test-solana --platform linux/amd64 -p 127.0.0.1:58899:8899 \
//	  --entrypoint solana-test-validator anzaxyz/agave:v2.3.13 --ledger /tmp/ledger --reset --quiet
//	LONGTAIL_TEST_SOLANA_RPC=http://127.0.0.1:58899 go test -run LocalValidator ./go/memo
//
// It refuses any RPC that is not on this machine: the key is made for the test and funded by airdrop.
func TestOnLocalValidator(t *testing.T) {
	url := os.Getenv("LONGTAIL_TEST_SOLANA_RPC")
	if url == "" {
		t.Skip("LONGTAIL_TEST_SOLANA_RPC is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	dir := t.TempDir()
	s, err := NewSender(Config{KeyFile: filepath.Join(dir, "memo-key.json"), Create: true, RPC: func() string { return url },
		Cluster: Localnet, CapFile: filepath.Join(dir, "cap.json"), MaxPerDay: 1, Poll: 500 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	addr, err := s.Address(ctx) // checks the genesis: a local validator only
	if err != nil {
		t.Fatal(err)
	}

	// Unfunded: refused before signing, nothing counted.
	if _, err := s.Send(ctx, "longtail:v1:test:unfunded", nil); !errors.Is(err, ErrLowBalance) {
		t.Fatalf("unfunded: %v", err)
	}

	rpc := wallet.NewClient(url, nil)
	var air string
	if err := rpc.Call(ctx, "requestAirdrop", []any{addr, 10_000_000}, &air); err != nil {
		t.Fatalf("airdrop: %v", err)
	}
	me, _ := wallet.ParsePublicKey(addr)
	for {
		if bal, err := rpc.GetBalance(ctx, me); err == nil && bal > 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("not funded in time")
		case <-time.After(time.Second):
		}
	}

	memo := "longtail:v1:test:" + time.Now().UTC().Format("20060102T150405.000000000")
	var sig string
	var last uint64
	out, err := s.Send(ctx, memo, func(sg string, lv uint64) { sig, last = sg, lv })
	if err != nil {
		t.Fatal(err)
	}
	if out.Signature != sig || out.Signer != addr || out.Explorer == "" {
		t.Fatalf("%+v", out)
	}
	t.Logf("landed in slot %d: %s", out.Slot, out.Explorer)

	var r *Read
	for i := 0; i < 20; i++ {
		if r, err = ReadMemo(ctx, rpc, out.Signature); err == nil && r.Found {
			break
		}
		time.Sleep(time.Second)
	}
	if err := Check(r, memo, addr); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if o, _, err := Recheck(ctx, rpc, sig, last); err != nil || o != OnChain {
		t.Fatalf("recheck: %v %v", o, err)
	}

	// The day's one memo is used: the next is refused without touching the chain.
	if _, err := s.Send(ctx, memo+"-again", nil); !errors.Is(err, ErrDailyCap) {
		t.Fatalf("over the cap: %v", err)
	}
	st, err := s.Status(ctx)
	if err != nil || st.SentToday != 1 || st.BalanceSOL >= 0.01 {
		t.Fatalf("status %+v %v", st, err)
	}
}
