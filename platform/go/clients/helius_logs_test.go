package clients

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestHeliusLogsOneAddressPerSubscriptionAndBytes checks these rules:
//   - Two wallets give two logsSubscribe requests on one connection.
//   - Each request has exactly one mentions address.
//   - Notifications go to the correct subscription, with err and logs.
//   - The client drops a refused subscription.
//   - The client counts the bytes and meters them as one logsSubscribe row.
//   - Unsubscribe sends logsUnsubscribe.
//
// The test uses only invented addresses and signatures.
// Subscriptions can go out in any order, so the test selects the failed transaction by address.
func TestHeliusLogsOneAddressPerSubscriptionAndBytes(t *testing.T) {
	var mu sync.Mutex
	var mentions [][]string
	var commitments []string
	var unsubs atomic.Int32
	srv := newWSServer(t, func(p *wsPeer) {
		for {
			op, b, err := p.read()
			if err != nil {
				return
			}
			if op == wsPing {
				p.frame(true, wsPong, b)
				continue
			}
			if op != wsText {
				continue
			}
			var req struct {
				ID     int64             `json:"id"`
				Method string            `json:"method"`
				Params []json.RawMessage `json:"params"`
			}
			json.Unmarshal(b, &req)
			switch req.Method {
			case "logsSubscribe":
				var f struct {
					Mentions []string `json:"mentions"`
				}
				var o struct {
					Commitment string `json:"commitment"`
				}
				json.Unmarshal(req.Params[0], &f)
				json.Unmarshal(req.Params[1], &o)
				mu.Lock()
				mentions = append(mentions, f.Mentions)
				commitments = append(commitments, o.Commitment)
				n := len(mentions)
				mu.Unlock()
				if f.Mentions[0] == "WalletRefusedPlaceholder1111111" {
					p.send(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"error":{"code":-32602,"message":"refused"}}`)
					continue
				}
				srvID := int64(900 + n)
				p.send(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":` + itoa(srvID) + `}`)
				errField := "null"
				if f.Mentions[0] == "WalletBPlaceholder11111111111111" {
					errField = `{"InstructionError":[0,{"Custom":6002}]}`
				}
				p.send(`{"jsonrpc":"2.0","method":"logsNotification","params":{"subscription":` + itoa(srvID) +
					`,"result":{"context":{"slot":` + itoa(int64(700+n)) + `},"value":{"signature":"SigPlaceholder` + itoa(int64(n)) +
					`","err":` + errField + `,"logs":["Program 6EF8rrecthR5Dkzon8Nwu78hRvfCKubJ14M5uBEwF6P invoke [1]"]}}}}`)
			case "logsUnsubscribe":
				unsubs.Add(1)
				p.send(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":true}`)
			}
		}
	})
	log := &usageLog{}
	v := testVendors(t, log, nil)
	var nmu sync.Mutex
	var notes []LogsNotification
	var events []StreamEvent
	s := v.HeliusLogs(HeliusLogsConfig{URL: srv.ws() + "/?api-key=hel-key-123", PingEvery: 30 * time.Millisecond,
		MinBackoff: 10 * time.Millisecond, MaxBackoff: 20 * time.Millisecond, MeterEvery: time.Hour,
		OnLogs:  func(n LogsNotification) { nmu.Lock(); notes = append(notes, n); nmu.Unlock() },
		OnEvent: func(e StreamEvent) { nmu.Lock(); events = append(events, e); nmu.Unlock() }})
	if _, err := s.Subscribe(""); err == nil {
		t.Fatal("an empty address must be refused")
	}
	a, _ := s.Subscribe("WalletAPlaceholder11111111111111")
	b, _ := s.Subscribe("WalletBPlaceholder11111111111111")
	refused, _ := s.Subscribe("WalletRefusedPlaceholder1111111")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		nmu.Lock()
		n := len(notes)
		nmu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.Unsubscribe(a); err != nil {
		t.Fatal(err)
	}
	for time.Now().Before(deadline) && unsubs.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if st := s.Stats(); st.Subscriptions != 1 {
		t.Fatalf("after one refusal and one unsubscribe one subscription stays: %+v", st)
	}
	cancel()
	<-done

	mu.Lock()
	defer mu.Unlock()
	if len(mentions) != 3 {
		t.Fatalf("subscribe requests %v", mentions)
	}
	for i, m := range mentions {
		if len(m) != 1 {
			t.Fatalf("subscription %d has %d mentions addresses, want exactly 1", i, len(m))
		}
		if commitments[i] != "confirmed" {
			t.Fatalf("commitment %q", commitments[i])
		}
	}
	if srv.max.Load() != 1 {
		t.Fatalf("every subscription shares one connection: %d at once", srv.max.Load())
	}
	nmu.Lock()
	defer nmu.Unlock()
	if len(notes) != 2 {
		t.Fatalf("notifications %+v", notes)
	}
	byAddr := map[string]LogsNotification{}
	for _, n := range notes {
		byAddr[n.Address] = n
	}
	na, nb := byAddr["WalletAPlaceholder11111111111111"], byAddr["WalletBPlaceholder11111111111111"]
	if na.Sub != a || nb.Sub != b || na.Failed() == nb.Failed() || len(na.Logs) != 1 || na.Bytes == 0 || na.Slot == 0 {
		t.Fatalf("notifications a %+v b %+v", na, nb)
	}
	var sawRefusal bool
	for _, e := range events {
		if e.Kind == "sub_error" && e.Sub == refused {
			sawRefusal = true
		}
	}
	if !sawRefusal {
		t.Fatalf("the refused subscription must be reported: %+v", events)
	}
	st := s.Stats()
	if st.Bytes == 0 || st.Notifications != 2 || st.Connected {
		t.Fatalf("stats %+v", st)
	}
	var row *Usage
	for _, u := range log.all() {
		if u.Endpoint == "logsSubscribe" {
			u := u
			row = &u
		}
	}
	if row == nil || int64(row.Units) != st.Bytes || row.Credits != float64(st.Bytes)*20/1e6 || row.Vendor != VendorHelius {
		t.Fatalf("bytes meter row %+v, bytes %d", row, st.Bytes)
	}
}
