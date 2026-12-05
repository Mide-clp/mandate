// Package safety judges whether a held token can still be minted or frozen,
// and how much its ten largest holders own, from two sources compared: the
// mint account read from the chain, and CoinGecko's token info. Reading the
// chain and calling CoinGecko is another slice; this package takes their
// parsed answers and never touches the network.
//
// Ported from the harness's core/internal/safety/safety.go (commit 6053522e,
// pick H40): the four levels, Worst and the mint authority checks. Changes:
// DexScreener and Helius are replaced by CoinGecko's info; a disagreement
// between the chain and CoinGecko about an authority is Unknown ("Could not
// check: sources disagree"), a check the harness did not have; a token
// CoinGecko has no record of is Unknown, never safe; and Worst ranks
// Unknown above Watch and OK, where the harness ignored unknown checks once
// one check had run, so an unknown can never be shown as safe.
package safety

import (
	"fmt"
	"strings"

	"github.com/mide-clp/mandate/internal/reading"
)

// Levels, mildest first.
const (
	OK      = "ok"
	Watch   = "watch"
	Risk    = "risk"
	Unknown = "unknown"
)

// Authority states.
const (
	None         = "none"
	Live         = "live"
	NotKnown     = "unknown"
	DefaultTop10 = 0.6
)

// Chain is the parsed mint account. OK is false when the read failed (RPC
// error, no account); Err is the redacted reason.
type Chain struct {
	MintAuthority   *string
	FreezeAuthority *string
	OK              bool
	Err             string
}

// CoinGecko is the parsed token info. Found is false when CoinGecko has no
// record of the token. An authority is nil when CoinGecko reports none.
type CoinGecko struct {
	MintAuthority   *string
	FreezeAuthority *string
	Top10Share      *float64 // fraction of supply
	Found           bool
	FactIDs         []int64
}

// Check is one judged fact.
type Check struct {
	Key   string  `json:"key"`
	Level string  `json:"level"`
	Value any     `json:"value"`
	Limit float64 `json:"limit,omitempty"`
}

// Result is one token's safety, as the Vault page and two measures read it.
type Result struct {
	Mint            string   `json:"mint"`
	Symbol          string   `json:"symbol"`
	MintAuthority   string   `json:"mint_authority"`   // none, live, unknown
	FreezeAuthority string   `json:"freeze_authority"` // none, live, unknown
	Top10Share      *float64 `json:"top10_share"`
	Level           string   `json:"level"`
	Checks          []Check  `json:"checks"`
	// Reason is why the authorities could not be checked ("" when they were).
	Reason   string  `json:"reason,omitempty"`
	Sentence string  `json:"sentence"`
	FactIDs  []int64 `json:"fact_ids"`
}

var rank = map[string]int{OK: 0, Watch: 1, Unknown: 2, Risk: 3}

// Worst is the overall level: any risk, else any unknown, else any watch,
// else ok; unknown when there are no checks.
func Worst(cs []Check) string {
	if len(cs) == 0 {
		return Unknown
	}
	out := OK
	for _, c := range cs {
		if rank[c.Level] > rank[out] {
			out = c.Level
		}
	}
	return out
}

func state(p *string) string {
	if p == nil || strings.TrimSpace(*p) == "" {
		return None
	}
	return Live
}

func levelOf(auth string) string {
	switch auth {
	case None:
		return OK
	case Live:
		return Risk
	}
	return Unknown
}

// Assess compares the two sources for one token. maxTop10 is the share of
// supply above which the ten largest holders are a Watch (DefaultTop10 when
// zero or less).
func Assess(mint, symbol string, chain Chain, cg CoinGecko, maxTop10 float64) Result {
	if maxTop10 <= 0 {
		maxTop10 = DefaultTop10
	}
	if symbol == "" {
		symbol = mint
	}
	r := Result{Mint: mint, Symbol: symbol, MintAuthority: NotKnown, FreezeAuthority: NotKnown,
		Checks: []Check{}, FactIDs: append([]int64{}, cg.FactIDs...)}
	switch {
	case !chain.OK:
		r.Reason = "Mandate could not read the mint account on Solana"
	case !cg.Found:
		r.Reason = "CoinGecko has no record of this token"
	default:
		cm, cf := state(chain.MintAuthority), state(chain.FreezeAuthority)
		gm, gf := state(cg.MintAuthority), state(cg.FreezeAuthority)
		if cm != gm || cf != gf {
			r.Reason = "sources disagree"
		} else {
			r.MintAuthority, r.FreezeAuthority = cm, cf
		}
	}
	r.Checks = append(r.Checks,
		Check{Key: "mint_authority", Level: levelOf(r.MintAuthority), Value: r.MintAuthority},
		Check{Key: "freeze_authority", Level: levelOf(r.FreezeAuthority), Value: r.FreezeAuthority})
	if cg.Found && cg.Top10Share != nil {
		s := *cg.Top10Share
		r.Top10Share = &s
		lvl := OK
		if s > maxTop10 {
			lvl = Watch
		}
		r.Checks = append(r.Checks, Check{Key: "top10_share", Level: lvl, Value: s, Limit: maxTop10})
	} else {
		r.Checks = append(r.Checks, Check{Key: "top10_share", Level: Unknown, Limit: maxTop10})
	}
	r.Level = Worst(r.Checks)
	r.Sentence = sentence(r)
	return r
}

// Live reports whether anyone can still mint or freeze the token.
func (r Result) Live() bool { return r.MintAuthority == Live || r.FreezeAuthority == Live }

// Known reports whether both authorities were read and agree.
func (r Result) Known() bool { return r.MintAuthority != NotKnown && r.FreezeAuthority != NotKnown }

func sentence(r Result) string {
	var s string
	switch {
	case !r.Known():
		s = fmt.Sprintf("%s: %s", r.Symbol, reading.CouldNotCheck(r.Reason))
	case r.MintAuthority == Live && r.FreezeAuthority == Live:
		s = r.Symbol + ": someone can still mint more and freeze accounts."
	case r.MintAuthority == Live:
		s = r.Symbol + ": someone can still mint more."
	case r.FreezeAuthority == Live:
		s = r.Symbol + ": someone can still freeze accounts."
	default:
		s = r.Symbol + ": no one can mint more or freeze accounts."
	}
	if r.Top10Share != nil {
		s += " The ten largest holders own " + reading.Display(*r.Top10Share, "share") + "."
	} else {
		s += " The share of the ten largest holders is not known."
	}
	return s
}
