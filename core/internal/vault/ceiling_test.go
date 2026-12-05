package vault

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mide-clp/longtail-platform/go/fairuse"
)

func TestRPCCeiling(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"x"}`))
	}))
	defer srv.Close()
	LimitRPC(fairuse.NewMemCounter(), fairuse.Limit{PerDay: 2})
	defer LimitRPC(nil, fairuse.Limit{})
	c := NewClient(srv.URL, nil)
	var out string
	for i := 0; i < 2; i++ {
		if err := c.Call(context.Background(), "getGenesisHash", []any{}, &out); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	err := c.Call(context.Background(), "getGenesisHash", []any{}, &out)
	if err == nil || calls != 2 {
		t.Fatalf("third call went out: %v, %d calls", err, calls)
	}
	if !errors.Is(err, ErrRPCCeiling) && err.Error() == "" {
		t.Fatalf("err %v", err)
	}
}
