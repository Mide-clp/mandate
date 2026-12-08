// Package setup grades a Squads signing setup (how many signatures, spare
// signers, the time lock, who can change the signers, spending limits) against
// the Solana Operational Security Standard's Squads page
// (https://publish.obsidian.md/sos/standard/wiki/squads).
//
// Only what Solana shows is graded. The standard's rules about people (one
// hardware wallet each, signers in different places) read "Not shown on
// Solana", never passed.
package setup

import (
	"fmt"
	"strings"

	"github.com/mide-clp/mandate/internal/reading"
)

// Sources cited by the report.
const (
	SourceName = "Solana Operational Security Standard"
	SourceURL  = "https://publish.obsidian.md/sos/standard/wiki/squads"
	DriftName  = "BlockSec"
	DriftURL   = "https://blocksec.com/blog/drift-protocol-incident-multisig-governance-compromise-via-durable-nonce-exploitation"
)

// Grades, as the page shows them: Good, Needs work, Could not check.
const (
	Good    = "good"
	Work    = "work"
	Unknown = "unknown"
)

// Input is the setup as read from Solana, plus the treasury's dollar value.
type Input struct {
	Threshold       int      // signatures needed
	Signers         int      // members allowed to approve (Vote permission)
	TimeLockSeconds uint32   // Squads time lock
	ConfigAuthority bool     // a settings key of its own can change the signers
	SpendingLimits  *int     // spending-limit accounts on the main treasury; nil: not read
	TreasuryUSD     *float64 // nil: not known
}

// Tier is the standard's row for a treasury of this size.
type Tier struct {
	Name         string `json:"name"`
	MinThreshold int    `json:"min_threshold"`
	MinSigners   int    `json:"min_signers"`
	MinTimeLockH int    `json:"min_time_lock_hours"`
	MaxTimeLockH int    `json:"max_time_lock_hours"`
}

// Row is one graded line: what, this Squads, what the standard asks, grade,
// and the key of the fact that opens where it came from.
type Row struct {
	Key      string `json:"key"` // threshold, spare, timelock, config, limits, people
	What     string `json:"what"`
	Here     string `json:"here"`
	Standard string `json:"standard"`
	Grade    string `json:"grade"`
	Formula  string `json:"formula"` // how the figure was read or worked out
}

// Grade is the whole signing part of a check-up.
type Grade struct {
	Grade      string   `json:"grade"` // good or work
	Line       string   `json:"line"`  // "2 of this team's 3 signers must approve before money moves.", or what needs work first
	Say        string   `json:"say"`   // whether that meets the standard for this size, and the waiting time
	Fails      []string `json:"fails"` // what fails, one sentence per failing row, in row order; Say opens with them
	Drift      string   `json:"drift,omitempty"`
	Rows       []Row    `json:"rows"`
	Change     []string `json:"change"` // what to change in Squads; Mandate never proposes these
	NeedsWork  int      `json:"needs_work"`
	Tier       Tier     `json:"tier"`
	ValueKnown bool     `json:"value_known"`
	Source     string   `json:"source"`
	SourceURL  string   `json:"source_url"`
}

// TierFor picks the standard's treasury row. Under $1 million (or not known)
// the standard's level 1 treasury minimum applies: 2 of 3.
func TierFor(usd *float64) Tier {
	v := -1.0
	if usd != nil {
		v = *usd
	}
	switch {
	case v > 100e6:
		return Tier{Name: "over $100 million", MinThreshold: 5, MinSigners: 9, MinTimeLockH: 24, MaxTimeLockH: 48}
	case v > 10e6:
		return Tier{Name: "$10 million to $100 million", MinThreshold: 4, MinSigners: 7, MinTimeLockH: 24, MaxTimeLockH: 48}
	case v >= 1e6:
		return Tier{Name: "$1 million to $10 million", MinThreshold: 3, MinSigners: 5, MaxTimeLockH: 24}
	case v >= 0:
		return Tier{Name: "under $1 million", MinThreshold: 2, MinSigners: 3, MaxTimeLockH: 24}
	}
	return Tier{Name: "size not known", MinThreshold: 2, MinSigners: 3, MaxTimeLockH: 24}
}

// Hours prints a time lock: "None", "45 minutes", "24 hours", "2 days".
func Hours(sec uint32) string {
	switch {
	case sec == 0:
		return "None"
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

// tierWords names the standard's treasury row in a sentence: "a treasury under $1 million".
func tierWords(t Tier) string {
	if t.Name == "size not known" {
		return "a treasury of unknown size"
	}
	if strings.HasPrefix(t.Name, "$") {
		return "a treasury of " + t.Name
	}
	return "a treasury " + t.Name
}

// LikeDrift: exactly 2 signatures and no time lock, as Drift's Squads was
// (2 of 5, no time lock) when it lost about $285 million on 1 April 2026.
func LikeDrift(in Input) bool { return in.Threshold == 2 && in.TimeLockSeconds == 0 }

// Check grades in.
func Check(in Input) Grade {
	t := TierFor(in.TreasuryUSD)
	g := Grade{Tier: t, ValueKnown: in.TreasuryUSD != nil, Source: SourceName, SourceURL: SourceURL, Change: []string{}}
	setup := fmt.Sprintf("%d of %d", in.Threshold, in.Signers)
	// A sentence about the team first; the waiting time (the Squads time lock) goes on the next line.
	g.Line = fmt.Sprintf("%d of this team's %d signers must approve before money moves.", in.Threshold, in.Signers)
	wait := "There is no waiting time before money moves."
	if in.TimeLockSeconds > 0 {
		wait = fmt.Sprintf("There is a waiting time of %s before money moves.", Hours(in.TimeLockSeconds))
	}
	size := tierWords(t)
	if in.TreasuryUSD != nil {
		size = "a treasury of " + reading.Money(*in.TreasuryUSD)
	}
	want := fmt.Sprintf("%d of %d", t.MinThreshold, t.MinSigners)
	std := fmt.Sprintf("the Solana security standard, which asks for at least %s for %s", want, size)

	add := func(r Row) {
		g.Rows = append(g.Rows, r)
		if r.Grade == Work {
			g.NeedsWork++
		}
	}

	// Signatures needed: never 1 of N, and the minimum for the size.
	thr := Row{Key: "threshold", What: "Signers who must approve", Here: setup,
		Standard: fmt.Sprintf("At least %s for %s. Never one signer alone.", want, tierWords(t)), Grade: Good,
		Formula: fmt.Sprintf("From the Squads account: %d signatures needed, %d members who can approve.", in.Threshold, in.Signers)}
	// fails holds what fails, one sentence per row, in row order: when the
	// part needs work its sentence opens with these, and "That meets the
	// standard" is said only when nothing fails.
	var fails []string
	if in.Threshold <= 1 {
		thr.Grade = Work
		fails = append(fails, "One signature moves everything here. The Solana security standard says money that matters should never depend on one signer.")
	} else if in.Threshold < t.MinThreshold || in.Signers < t.MinSigners {
		thr.Grade = Work
		fails = append(fails, "That is below "+std+".")
	}
	add(thr)

	// Spare signers: one lost key must not lock the treasury.
	spare := in.Signers - in.Threshold
	sp := Row{Key: "spare", What: "Signers it could lose", Here: fmt.Sprintf("%d", spare),
		Standard: "More than 1, so one lost key cannot lock the treasury", Grade: Good,
		Formula: fmt.Sprintf("Members who can approve, less signatures needed = %d - %d.", in.Signers, in.Threshold)}
	if spare < 2 {
		sp.Grade = Work
		if spare <= 0 {
			fails = append(fails, "If any one signer loses a key, the treasury cannot move money. The standard asks for more than 1 signer it could lose.")
		} else {
			fails = append(fails, fmt.Sprintf("This team could lose only %s before the treasury cannot move money. The standard asks for more than 1.", plural(spare, "signer")))
		}
	}
	add(sp)

	// Time lock.
	tl := Row{Key: "timelock", What: "Waiting time before money moves", Here: Hours(in.TimeLockSeconds),
		Standard: "Up to 24 hours for a treasury under $10 million. 24 to 48 hours above that.", Grade: Good,
		Formula: fmt.Sprintf("From the Squads account: a waiting time of %d seconds.", in.TimeLockSeconds)}
	if t.MinTimeLockH > 0 && in.TimeLockSeconds < uint32(t.MinTimeLockH)*3600 {
		tl.Grade = Work
		fails = append(fails, fmt.Sprintf("The standard asks for a waiting time of %d to %d hours before money moves for %s.", t.MinTimeLockH, t.MaxTimeLockH, size))
	}
	add(tl)

	// Who can change the signers.
	cf := Row{Key: "config", What: "Who can change the signers", Here: "The signers together",
		Standard: "The same signatures as any payment", Grade: Good,
		Formula: fmt.Sprintf("The Squads account has no settings key of its own, so a change needs %s signatures like any payment.", setup)}
	if in.ConfigAuthority {
		cf.Here, cf.Grade = "One settings key", Work
		cf.Formula = "The Squads account names a settings key of its own, which can add or remove members and change the signatures needed without the signers."
		fails = append(fails, "One settings key can change the signers without their signatures.")
	}
	add(cf)

	// Spending limits on the main treasury.
	lm := Row{Key: "limits", What: "Amounts a member can spend alone", Standard: "None on the main treasury"}
	switch {
	case in.SpendingLimits == nil:
		lm.Here, lm.Grade, lm.Formula = "Not known", Unknown, "Mandate could not check this treasury's spending limits on Solana."
	case *in.SpendingLimits == 0:
		lm.Here, lm.Grade, lm.Formula = "None", Good, "No spending-limit accounts point at this treasury."
	default:
		lm.Here, lm.Grade = fmt.Sprintf("%d", *in.SpendingLimits), Work
		lm.Formula = fmt.Sprintf("%d spending-limit accounts point at this treasury. Each lets a member move money up to its amount without other signatures.", *in.SpendingLimits)
		lim := fmt.Sprintf("%d spending limits on the main treasury let", *in.SpendingLimits)
		if *in.SpendingLimits == 1 {
			lim = "A spending limit on the main treasury lets"
		}
		fails = append(fails, lim+" a member move money alone.")
	}
	add(lm)
	g.Say = "That meets " + std + ". " + wait
	g.Fails = append([]string{}, fails...)
	if len(fails) > 0 {
		g.Say = strings.Join(fails, " ") + " " + wait
		// the reason leads when it is not the signatures needed: the
		// signatures go after it
		if thr.Grade != Work {
			g.Say = strings.TrimSpace(strings.Join(fails[1:], " ") + " " + g.Line + " " + wait)
			g.Line = fails[0]
		}
	}

	add(Row{Key: "people", What: "Each signer a different person, with a hardware wallet", Here: "Not shown on Solana",
		Standard: "Ask your signers", Grade: Unknown})

	// What to change in Squads, in the order to do it.
	if thr.Grade == Work || sp.Grade == Work {
		needSigners := t.MinSigners
		if in.Threshold+2 > needSigners {
			needSigners = in.Threshold + 2
		}
		needThr := t.MinThreshold
		if in.Threshold > needThr {
			needThr = in.Threshold
		}
		if in.Signers < needSigners {
			n := needSigners - in.Signers
			g.Change = append(g.Change, fmt.Sprintf("Add %s in Squads, so there are %d.", plural(n, "signer"), needSigners))
		}
		if in.Threshold < needThr {
			g.Change = append(g.Change, fmt.Sprintf("Then, as a separate change, require %d signatures.", needThr))
		}
	}
	if cf.Grade == Work {
		g.Change = append(g.Change, "Remove the settings key, so changing the signers needs their signatures.")
	}
	if lm.Grade == Work {
		g.Change = append(g.Change, "Remove the spending limits from the main treasury; keep them on a separate one for day-to-day costs.")
	}
	switch {
	case tl.Grade == Work:
		g.Change = append(g.Change, fmt.Sprintf("Add a wait of %d to %d hours before money moves, with a way to cancel during it.", t.MinTimeLockH, t.MaxTimeLockH))
	case in.TimeLockSeconds == 0:
		g.Change = append(g.Change, "Not needed for a treasury this size, but worth having. Add a wait of up to 24 hours before money moves, with a way to cancel during it.")
	}

	// Drift's Squads needed exactly 2 signatures with no time lock; a
	// Squads that needs 1 is not "like Drift" (its sentence says so above).
	if LikeDrift(in) {
		g.Drift = "Two signatures and no time lock is how Drift was set up when it lost about $285 million on 1 April 2026."
	}
	g.Grade = Good
	if g.NeedsWork > 0 {
		g.Grade = Work
	}
	return g
}
