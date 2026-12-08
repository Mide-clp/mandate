package clients

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestHeliusSignaturesAndTransactionBatch(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	var usage []Usage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
		if strings.HasPrefix(strings.TrimSpace(string(b)), "[") {
			// one available, one not available yet, in a different order
			w.Write([]byte(`[{"jsonrpc":"2.0","id":1,"result":null},{"jsonrpc":"2.0","id":0,"result":{"slot":9,"transaction":["AA==","base64"],"meta":{}}}]`))
			return
		}
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":[{"signature":"S2","slot":9,"blockTime":1762600000,"err":null},{"signature":"S1","slot":8,"blockTime":null,"err":{"InstructionError":[0,"x"]}}]}`))
	}))
	defer srv.Close()
	meter := MeterFunc(func(_ context.Context, u Usage) { mu.Lock(); usage = append(usage, u); mu.Unlock() })
	v, err := NewVendors(VendorKeys{}, VendorOptions{App: AppMeme, NoWait: true, Meter: meter, Bases: map[string]string{"helius": srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	sigs, _, err := v.HeliusRPC.SignaturesForAddress(ctx, "Curve", SignaturesOptions{Until: "S0", Limit: 5000})
	if err != nil || len(sigs) != 2 || sigs[0].Failed() || !sigs[1].Failed() || sigs[0].BlockTime == nil {
		t.Fatalf("sigs %+v %v", sigs, err)
	}
	txs, _, err := v.HeliusRPC.Transactions(ctx, []string{"S2", "S3"})
	if err != nil || len(txs) != 2 || txs[0] == nil || txs[1] != nil {
		t.Fatalf("txs %v %v", txs, err)
	}
	if _, _, err := v.HeliusRPC.Transactions(ctx, make([]string, TxBatchMax+1)); err == nil {
		t.Fatal("an oversized batch must be refused")
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(bodies[0], `"until":"S0"`) || !strings.Contains(bodies[0], `"limit":1000`) {
		t.Fatalf("signatures request %s", bodies[0])
	}
	if !strings.Contains(bodies[1], `"maxSupportedTransactionVersion":1`) || !strings.Contains(bodies[1], `"encoding":"base64"`) {
		t.Fatalf("batch request %s", bodies[1])
	}
	if len(usage) != 2 || usage[0].Credits != 1 || usage[1].Credits != 2 || usage[1].Endpoint != "getTransaction" {
		t.Fatalf("metering %+v", usage)
	}
}

func TestHeliusTransactionBatchErrorItemFailsTheCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"jsonrpc":"2.0","id":0,"error":{"code":-32005,"message":"busy"}}]`))
	}))
	defer srv.Close()
	v, _ := NewVendors(VendorKeys{}, VendorOptions{App: AppMeme, NoWait: true, Bases: map[string]string{"helius": srv.URL}})
	_, _, err := v.HeliusRPC.Transactions(context.Background(), []string{"S"})
	var re *RPCError
	if !errors.As(err, &re) || re.Code != -32005 {
		t.Fatalf("want an RPCError, got %v", err)
	}
}
