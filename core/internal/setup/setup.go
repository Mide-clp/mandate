// Package setup grades a Squads signing setup (how many signatures, how many
// signers, the time lock and who can change the setup) against the Solana
// Operational Security Standard's Squads page
// (https://publish.obsidian.md/sos/standard/wiki/squads, read 4 Dec 2026).
//
// Only what Solana shows is graded. The standard's rules about people
// (one hardware wallet each, signers in different places, member audits) are
// listed as not checkable, never passed.
package setup

import (
	"fmt"
	"strings"

	"github.com/mide-clp/mandate/internal/reading"
)

// Source names the standard on every finding.
const (
	SourceName = "Solana Operational Security Standard"
	SourceURL  = "https://publish.obsidian.md/sos/standard/wiki/squads"
)

// Input is the setup as read from Solana, plus the treasury's dollar value
// (nil when not known).
type Input struct {
	Threshold       int      // signatures needed
	Signers         int      // members allowed to sign (Vote permission)
	Members         int      // all members
	TimeLockSeconds uint32   // Squads time lock
	ConfigAuthority bool     // a single key can change the setup without signatures
	TreasuryUSD     *float64 // nil: not known
}

// Tier is the standard's row for a treasury of this size.
type Tier struct {
	Name         string `json:"name"`                // "$1 million to $10 million"
	MinThreshold int    `json:"min_threshold"`       // 3
	MinSigners   int    `json:"min_signers"`         // 5
	MinTimeLockH int    `json:"min_time_lock_hours"` // 0 under $10 million
	RecTimeLockH int    `json:"rec_time_lock_hours"` // upper end of the standard's range
}

// Finding is one graded point.
type Finding struct {
	Key      string `json:"key"`      // never_one, threshold, time_lock, setup_change, spare_signers
	Result   string `json:"result"`   // meets, below, note
	Title    string `json:"title"`    // short, for a row
	Sentence string `json:"sentence"` // what is true and what the standard asks
}

// Grade is the whole result.
type Grade struct {
	Result     string    `json:"result"`    // meets, below
	Headline   string    `json:"headline"`  // "2 of 5 signatures, no time lock."
	Setup      string    `json:"setup"`     // "2 of 5"
	TimeLock   string    `json:"time_lock"` // "none", "24 hours"
	Tier       Tier      `json:"tier"`
	ValueKnown bool      `json:"value_known"`
	Findings   []Finding `json:"findings"`
	Below      int       `json:"below"` // findings below the standard
	Drift      bool      `json:"drift"` // same setup as Drift on 1 April 2026
	DriftNote  string    `json:"drift_note,omitempty"`
	NotChecked []string  `json:"not_checked"`
	Source     string    `json:"source"`
	SourceURL  string    `json:"source_url"`
}

// TierFor picks the standard's treasury row. Under $1 million (or not known)
// the standard's lowest treasury minimum applies: 2 of 3 (level 1).
func TierFor(usd *float64) Tier {
	v := -1.0
	if usd != nil {
		v = *usd
	}
	switch {
	case v > 100e6:
		return Tier{Name: "over $100 million", MinThreshold: 5, MinSigners: 9, MinTimeLockH: 24, RecTimeLockH: 48}
	case v > 10e6:
		return Tier{Name: "$10 million to $100 million", MinThreshold: 4, MinSigners: 7, MinTimeLockH: 24, RecTimeLockH: 48}
	case v >= 1e6:
		return Tier{Name: "$1 million to $10 million", MinThreshold: 3, MinSigners: 5, MinTimeLockH: 0, RecTimeLockH: 24}
	case v >= 0:
		return Tier{Name: "under $1 million", MinThreshold: 2, MinSigners: 3, MinTimeLockH: 0, RecTimeLockH: 24}
	}
	return Tier{Name: "size not known", MinThreshold: 2, MinSigners: 3, MinTimeLockH: 0, RecTimeLockH: 24}
}

// Hours prints a time lock in words: "none", "45 minutes", "24 hours", "2 days".
func Hours(sec uint32) string {
	switch {
	case sec == 0:
		return "none"
	case sec < 3600:
		return plural(int((sec+59)/60), "minute")
	case sec%86400 == 0 && sec >= 2*86400:
		return plural(int(sec/86400), "day")
	case sec%3600 == 0:
		return plural(int(sec/3600), "hour")
	}
	return fmt.Sprintf("%.1f hours", float64(sec)/3600)
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// IsDrift is the setup Drift's Squads had when it lost about $285 million on
// 1 April 2026: 2 of 5 signatures and no time lock.
func IsDrift(in Input) bool { return in.Threshold == 2 && in.Signers == 5 && in.TimeLockSeconds == 0 }

// Check grades in.
func Check(in Input) Grade {
	t := TierFor(in.TreasuryUSD)
	g := Grade{
		Setup:      fmt.Sprintf("%d of %d", in.Threshold, in.Signers),
		TimeLock:   Hours(in.TimeLockSeconds),
		Tier:       t,
		ValueKnown: in.TreasuryUSD != nil,
		Source:     SourceName,
		SourceURL:  SourceURL,
		NotChecked: []string{
			"Each signer is a different person with their own hardware wallet.",
			"Signers do not live or work in the same place.",
			"The member list is reviewed every quarter.",
		},
	}
	lock := "no time lock"
	if in.TimeLockSeconds > 0 {
		lock = "a time lock of " + g.TimeLock
	}
	g.Headline = fmt.Sprintf("%d of %d signatures, %s.", in.Threshold, in.Signers, lock)
	size := "a treasury of " + t.Name
	if in.TreasuryUSD != nil {
		size = "a treasury of " + reading.Money(*in.TreasuryUSD)
	}

	add := func(f Finding) {
		g.Findings = append(g.Findings, f)
		if f.Result == "below" {
			g.Below++
		}
	}

	// 1. Never 1 of N.
	if in.Threshold <= 1 {
		add(Finding{Key: "never_one", Result: "below", Title: "One signature moves everything",
			Sentence: "Any one signer can move the whole treasury alone. The standard says never to use 1 of N for anything that holds real value."})
	} else {
		add(Finding{Key: "never_one", Result: "meets", Title: "More than one signature",
			Sentence: fmt.Sprintf("No single signer can move money alone: %d signatures are needed.", in.Threshold)})
	}

	// 2. Signatures for the treasury's size.
	want := fmt.Sprintf("%d of %d", t.MinThreshold, t.MinSigners)
	if in.Threshold >= t.MinThreshold && in.Signers >= t.MinSigners {
		add(Finding{Key: "threshold", Result: "meets", Title: "Enough signatures for its size",
			Sentence: fmt.Sprintf("For %s the standard asks for at least %s. This Squads has %s.", size, want, g.Setup)})
	} else if in.Threshold > 1 {
		add(Finding{Key: "threshold", Result: "below", Title: "Too few signatures for its size",
			Sentence: fmt.Sprintf("For %s the standard asks for at least %s. This Squads has %s.", size, want, g.Setup)})
	}

	// 3. Time lock.
	h := float64(in.TimeLockSeconds) / 3600
	switch {
	case t.MinTimeLockH > 0 && h < float64(t.MinTimeLockH):
		add(Finding{Key: "time_lock", Result: "below", Title: "No time to stop a bad approval",
			Sentence: fmt.Sprintf("For a treasury over $10 million the standard asks for a time lock of %d to %d hours, so a wrongly approved transaction can be stopped before it runs. This Squads has %s.", t.MinTimeLockH, t.RecTimeLockH, lock)})
	case in.TimeLockSeconds == 0:
		add(Finding{Key: "time_lock", Result: "note", Title: "No time lock",
			Sentence: "An approved transaction runs at once. The standard allows this under $10 million (0 to 24 hours); a time lock gives signers time to stop a wrong approval."})
	default:
		add(Finding{Key: "time_lock", Result: "meets", Title: "Time lock set",
			Sentence: fmt.Sprintf("An approved transaction waits %s before it can run, so a wrong approval can be stopped.", g.TimeLock)})
	}

	// 4. Who can change the setup.
	if in.ConfigAuthority {
		add(Finding{Key: "setup_change", Result: "below", Title: "One key can change the signers",
			Sentence: "A single key can add or remove members and change how many signatures are needed, without the signers. The standard asks for these changes to need the same signatures as any other."})
	} else {
		add(Finding{Key: "setup_change", Result: "meets", Title: "Changes need signatures",
			Sentence: "Adding members or changing the signatures needed takes the same signatures as moving money."})
	}

	// 5. A lost key does not lock the treasury.
	if in.Signers > 1 && in.Threshold >= in.Signers {
		add(Finding{Key: "spare_signers", Result: "note", Title: "No spare signer",
			Sentence: fmt.Sprintf("Every signer must sign, so one lost key locks the treasury. %s leaves no spare.", g.Setup)})
	}

	if IsDrift(in) {
		g.Drift = true
		g.DriftNote = "This is how Drift's Squads was set up when it lost about $285 million on 1 April 2026: 2 of 5 signatures and no time lock."
	}
	g.Result = "meets"
	if g.Below > 0 {
		g.Result = "below"
	}
	return g
}

// Summary is one line for the report's opening: what is below the standard,
// or that it meets it.
func (g Grade) Summary() string {
	if g.Below == 0 {
		return g.Headline + " Meets the security standard for its size."
	}
	var titles []string
	for _, f := range g.Findings {
		if f.Result == "below" {
			titles = append(titles, strings.ToLower(f.Title[:1])+f.Title[1:])
		}
	}
	return g.Headline + " Below the security standard: " + strings.Join(titles, "; ") + "."
}
