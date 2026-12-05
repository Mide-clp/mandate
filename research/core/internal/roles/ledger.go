package roles

import "github.com/mide-clp/mandate/research/platform/go/ledger"

// The platform ledger bills a run under its role's kind from this registry
// (a stock's devil's advocate as contrarian); registered at start because
// the ledger lives in the platform.
func init() { ledger.RoleKind = LedgerKind }
