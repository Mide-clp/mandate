package vault

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/mide-clp/longtail-platform/go/fairuse"
)

// ErrRPCCeiling is what a call returns once the Solana RPC's ceiling is
// reached: its steady rate just now, or its calls for the UTC day.
var ErrRPCCeiling = errors.New("the Solana RPC's calls are at their ceiling")

// rpcSubject and rpcResource name the one count every reader shares.
const (
	rpcSubject  = "solana"
	rpcResource = "rpc"
)

var rpcLimits atomic.Pointer[fairuse.Limiter]

// LimitRPC bounds every RPC call made through NewClient, by every part of
// this process, with one platform limit (fair use: a steady rate per
// process and a daily count in the counter, shared by every process on
// the same database). A zero lim leaves calls unbounded.
func LimitRPC(counter fairuse.Counter, lim fairuse.Limit) {
	if lim.PerMinute <= 0 && lim.PerDay <= 0 {
		rpcLimits.Store(nil)
		return
	}
	rpcLimits.Store(fairuse.New(counter, map[string]fairuse.Limit{rpcResource: lim}))
}

func allowRPC(ctx context.Context) error {
	l := rpcLimits.Load()
	if l == nil {
		return nil
	}
	if err := l.Wait(ctx, rpcSubject, rpcResource); err != nil {
		if fairuse.IsLimit(err) {
			return ErrRPCCeiling
		}
		return err
	}
	return nil
}
