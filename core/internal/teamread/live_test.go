package teamread

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/vault"
)

// TestLive reads a real Squads when TEAMREAD_LIVE names a file holding an
// RPC URL and TEAMREAD_SQUADS its address; skipped otherwise.
func TestLive(t *testing.T) {
	f, a := os.Getenv("TEAMREAD_LIVE"), os.Getenv("TEAMREAD_SQUADS")
	if f == "" || a == "" {
		t.Skip("no live RPC")
	}
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	u := strings.TrimSpace(string(b))
	r := &Reader{RPC: func() vault.Caller { return vault.NewClient(u, &http.Client{Timeout: 20 * time.Second}) }}
	ctx := context.Background()
	pk, _ := wallet.ParsePublicKey(a)
	tm, err := r.Team(ctx, pk)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("threshold %d members %d tx %d stale %d", tm.Multisig.Threshold, len(tm.Multisig.Members), tm.Multisig.TransactionIndex, tm.Multisig.StaleTransactionIndex)
	ps, err := r.Proposals(ctx, pk)
	t.Logf("proposals %d err %v", len(ps), err)
	for _, p := range ps {
		t.Logf("  %+v", p)
	}
	h, err := r.History(ctx, pk, time.Now().AddDate(0, 0, -90))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("history %d complete %v last %v", len(h.Txs), h.Complete, h.LastSigned())
	for _, x := range h.Txs {
		for _, s := range x.Steps {
			t.Logf("  %s %s %v", x.At.Format(time.RFC3339), s.Name, s.Signed)
		}
	}
	vs, err := r.Vaults(ctx, pk, nil)
	t.Logf("vaults %v %v", vs, err)
	v0, _, _ := VaultAddressFor(pk, 0)
	pg, err := r.Vault(ctx, v0, "", time.Now().AddDate(0, 0, -90), 40)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("vault page %d next %q complete %v missed %d", len(pg.Items), pg.Next, pg.Complete, pg.Missed)
	for _, it := range pg.Items {
		t.Logf("  %s %s %v exec %s by %s", it.At.Format(time.RFC3339), Kind(it.Moves), it.Moves, it.Executed, it.Executor)
	}
}
