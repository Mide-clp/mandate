package memo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"
)

// node is the fake cluster with a balance and a genesis hash.
type fakeNode struct {
	*cluster
	genesis  string
	balance  uint64
	balances int
}

func (n *fakeNode) GetBalance(context.Context, wallet.PublicKey) (uint64, error) {
	n.balances++
	return n.balance, nil
}
func (n *fakeNode) Call(_ context.Context, method string, _ any, out any) error {
	if method != "getGenesisHash" {
		return errors.New("unexpected " + method)
	}
	*(out.(*string)) = n.genesis
	return nil
}

// sender makes a Sender on the fake node with a fresh key in a temp folder.
func sender(t *testing.T, mut func(*Config)) (*Sender, *fakeNode, Config) {
	t.Helper()
	dir := t.TempDir()
	cfg := Config{KeyFile: filepath.Join(dir, "memo-key.json"), Create: true, RPC: func() string { return "http://127.0.0.1:8899" },
		Cluster: Localnet, CapFile: filepath.Join(dir, "cap.json"), MaxPerDay: 3, Poll: time.Millisecond}
	if mut != nil {
		mut(&cfg)
	}
	s, err := NewSender(cfg)
	if err != nil {
		t.Fatal(err)
	}
	n := &fakeNode{cluster: newCluster(), genesis: "local-genesis", balance: 1_000_000}
	s.dial = func(string) node { return n }
	return s, n, cfg
}

const noteMemo = "mandate:v1:note:9f2c4b7a1e0d3c5b8a6f4e2d1c0b9a8f7e6d5c4b3a291807f6e5d4c3b2a19080"

func TestSenderSendsOneMemoWithALink(t *testing.T) {
	s, n, cfg := sender(t, nil)
	var early string
	out, err := s.Send(context.Background(), noteMemo, func(sig string, _ uint64) { early = sig })
	if err != nil {
		t.Fatal(err)
	}
	if out.Signature != early || out.Memo != noteMemo || out.Cluster != Localnet || len(n.sent) != 1 {
		t.Fatalf("%+v (early %s, %d sent)", out, early, len(n.sent))
	}
	if !strings.HasPrefix(out.Explorer, "https://explorer.solana.com/tx/"+out.Signature+"?cluster=custom&customUrl=http%3A%2F%2F127.0.0.1%3A8899") {
		t.Errorf("explorer %s", out.Explorer)
	}
	st, err := os.Stat(cfg.KeyFile)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key file made with mode %v: %v", st.Mode(), err)
	}
	if n.balances != 1 {
		t.Errorf("balance read %d times before one send; want once", n.balances)
	}
}

func TestSenderNoKey(t *testing.T) {
	s, n, cfg := sender(t, func(c *Config) { c.Create = false })
	if _, err := s.Send(context.Background(), noteMemo, nil); !errors.Is(err, ErrNoKey) {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.WriteFile(cfg.KeyFile, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Send(context.Background(), noteMemo, nil); !errors.Is(err, ErrNoKey) {
		t.Fatalf("empty file: %v", err)
	}
	if n.sends != 0 {
		t.Fatal("sent without a key")
	}
}

func TestSenderChecksTheCluster(t *testing.T) {
	s, n, _ := sender(t, nil)
	n.genesis = "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG" // devnet
	if _, err := s.Send(context.Background(), noteMemo, nil); !errors.Is(err, ErrCluster) {
		t.Fatalf("devnet RPC for a localnet key: %v", err)
	}
	s2, n2, _ := sender(t, func(c *Config) {
		c.RPC = func() string { return "https://rpc.example/?api-key=SECRET" }
		c.Cluster = Devnet
	})
	n2.genesis = "unknown"
	_, err := s2.Send(context.Background(), noteMemo, nil)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("an unknown remote cluster: %v", err)
	}
	if n.sends+n2.sends != 0 {
		t.Fatal("sent on the wrong cluster")
	}
}

func TestSenderBalance(t *testing.T) {
	s, n, cfg := sender(t, func(c *Config) { c.ReserveLamports = 1000 })
	n.balance = FeeLamports + 999
	if _, err := s.Send(context.Background(), noteMemo, nil); !errors.Is(err, ErrLowBalance) || n.sends != 0 {
		t.Fatalf("low balance: %v, %d sends", err, n.sends)
	}
	if _, err := os.Stat(cfg.CapFile); err == nil {
		t.Fatal("a refused send was counted")
	}
	n.balance = FeeLamports + 1000
	if _, err := s.Send(context.Background(), noteMemo, nil); err != nil {
		t.Fatalf("enough for the fee and the reserve: %v", err)
	}
	st, err := s.Status(context.Background())
	if err != nil || st.SentToday != 1 || st.MaxPerDay != 3 || st.MemosLeft != 1 {
		t.Fatalf("status %+v %v", st, err)
	}
}

func TestSenderDailyCapSurvivesARestart(t *testing.T) {
	s, n, cfg := sender(t, func(c *Config) { c.MaxPerDay = 2 })
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := s.Send(ctx, noteMemo+string(rune('a'+i)), nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Send(ctx, noteMemo+"c", nil); !errors.Is(err, ErrDailyCap) {
		t.Fatalf("third: %v", err)
	}
	again, err := NewSender(cfg)
	if err != nil {
		t.Fatal(err)
	}
	again.dial = func(string) node { return n }
	if _, err := again.Send(ctx, noteMemo+"d", nil); !errors.Is(err, ErrDailyCap) {
		t.Fatalf("after a restart: %v", err)
	}
	if len(n.sent) != 2 {
		t.Fatalf("%d memos sent, want 2", len(n.sent))
	}
	// Yesterday's count does not hold today back.
	if err := os.WriteFile(cfg.CapFile, []byte(`{"day":"2000-01-01","sent":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := again.Send(ctx, noteMemo+"e", nil); err != nil {
		t.Fatalf("a new day: %v", err)
	}
	// A damaged count stops sending rather than starting from zero.
	if err := os.WriteFile(cfg.CapFile, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := again.Send(ctx, noteMemo+"f", nil); err == nil {
		t.Fatal("a damaged cap file must stop sending")
	}
}

// Nothing loops: a failed simulation, an expired blockhash and a cancelled wait each end the call after at
// most one transaction, and each counts against the day.
func TestSenderNeverLoops(t *testing.T) {
	s, n, _ := sender(t, func(c *Config) { c.MaxPerDay = 10 })
	ctx := context.Background()
	n.simErr = `{"InstructionError":[0,"InvalidInstructionData"]}`
	if _, err := s.Send(ctx, noteMemo, nil); err == nil || n.sends != 0 {
		t.Fatalf("failed simulation: %v, %d sends", err, n.sends)
	}
	n.simErr, n.landAfter, n.height = "", 1<<30, 101
	if _, err := s.Send(ctx, noteMemo, nil); !errors.Is(err, ErrExpired) || len(n.sent) != 1 {
		t.Fatalf("expired: %v, %d transactions", err, len(n.sent))
	}
	n.height = 0
	cctx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if _, err := s.Send(cctx, noteMemo+"x", nil); !errors.Is(err, context.DeadlineExceeded) || len(n.sent) != 2 {
		t.Fatalf("cancelled: %v, %d transactions", err, len(n.sent))
	}
	st, _ := s.Status(ctx)
	if st.SentToday != 3 {
		t.Fatalf("counted %d, want 3", st.SentToday)
	}
}

func TestSenderReloadsAChangedKey(t *testing.T) {
	s, _, cfg := sender(t, nil)
	ctx := context.Background()
	a, err := s.Address(ctx)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "k.json")
	k2, _, err := hotkey.Ensure(other, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(other)
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(cfg.KeyFile, b, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.Address(ctx)
	if err != nil || got == a || got != k2.PublicKey().String() {
		t.Fatalf("address after the file changed: %s (was %s): %v", got, a, err)
	}
}

func TestMemoText(t *testing.T) {
	s, n, _ := sender(t, nil)
	for _, bad := range []string{"", strings.Repeat("x", MaxMemoBytes+1), "line\nbreak", "\xff"} {
		if _, err := s.Send(context.Background(), bad, nil); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	if n.sends != 0 {
		t.Fatal("a refused memo was sent")
	}
}

func TestExplorer(t *testing.T) {
	if got := Explorer("abc", Mainnet, ""); got != "https://solscan.io/tx/abc" {
		t.Error(got)
	}
	if got := Explorer("abc", Devnet, ""); got != "https://solscan.io/tx/abc?cluster=devnet" {
		t.Error(got)
	}
	if got := Explorer("", Devnet, ""); got != "" {
		t.Error(got)
	}
}
