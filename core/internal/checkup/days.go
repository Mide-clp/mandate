package checkup

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
)

// MaxDayTokens is how many of the largest holdings are played through
// each market day (one CoinGecko call a token a day, none when the day is
// already stored). Smaller holdings keep their price at the check-up and
// are named.
const MaxDayTokens = 4

// GradeDays is the market days' grade: not good or bad, two numbers.
const GradeDays = "days"

// DaysName is the fourth part's name and section heading.
const DaysName = "On a bad market day"

// namedDay is one of the two market days.
type namedDay struct {
	id, date, name, what string
	at                   time.Time
}

var namedDays = []namedDay{
	{"d1010", "10 October 2025", "The October sell-off", "The largest day of forced selling in crypto on record.",
		time.Date(2025, 10, 10, 0, 0, 0, 0, time.UTC)},
	{"d0311", "11 March 2023", "USDC slips to $0.88", "A bank holding USDC's reserves failed. USDC fell 12.3% before it recovered.",
		time.Date(2023, 3, 11, 0, 0, 0, 0, time.UTC)},
}

// Move is how far one token fell on a market day; Move is nil when
// CoinGecko has no price for it that day.
type Move struct {
	Symbol string  `json:"symbol"`
	Move   *Figure `json:"move"`
}

// dayToken is one holding as a market day moves it.
type dayToken struct {
	h      store.SnapshotHolding
	value  float64
	move   float64 // fraction, -0.27 for a 27% fall
	moved  bool    // played through the day
	noData bool    // asked, and CoinGecko has no price that day
	ids    []int64
}

// marketDays plays the holdings through both named days. onDay is told
// each day as it starts ("10 October 2025").
func (b *builder) marketDays(ctx context.Context, onDay func(date string)) {
	days := MarketDays()
	for i, nd := range namedDays {
		if onDay != nil {
			onDay(nd.date)
		}
		b.oneDay(ctx, nd, &days[i])
	}
	b.r.MarketDays = days
}

func (b *builder) cannot(d *MarketDay, why string) {
	d.Grade, d.GradeWords, d.Sentence = GradeUnknown, GradeWords[GradeUnknown], "Could not check: "+why
}

func (b *builder) oneDay(ctx context.Context, nd namedDay, d *MarketDay) {
	g, r := b.g, b.r
	if !r.Money.PricesKnown || r.Money.Total == nil || r.Money.Total.Value == nil || *r.Money.Total.Value <= 0 {
		b.cannot(d, "Mandate needs today's prices first, and could not get them.")
		return
	}
	var toks []*dayToken
	for _, h := range b.pr.Holdings {
		if h.ValueUSD != nil && *h.ValueUSD > 0 {
			toks = append(toks, &dayToken{h: h, value: *h.ValueUSD})
		}
	}
	sort.SliceStable(toks, func(i, j int) bool { return toks[i].value > toks[j].value })
	total := 0.0
	for _, t := range toks {
		total += t.value
	}
	var cache cg.Cache
	if b.s.Store != nil {
		cache = b.s.Store
	}
	var kept []string
	for i, t := range toks {
		if i >= MaxDayTokens {
			kept = append(kept, t.h.Symbol)
			continue
		}
		mint := t.h.Mint
		if mint == "" {
			mint = check.WSOL
		}
		day, err := g.cg.DayPrices(ctx, cache, mint, t.h.Symbol, nd.at)
		if err != nil {
			log.Printf("check-up of %s: %s on %s could not be read: %s", Short(g.found.Address), t.h.Symbol, nd.date, clients.RedactText(err.Error()))
			if errors.Is(err, cg.ErrAllowanceUsed) {
				b.cannot(d, "Mandate has no prices for this day yet. Try again after 00:00 UTC.")
			} else {
				b.cannot(d, "Mandate has no prices for this day yet.")
			}
			return
		}
		if day.Open == nil || day.Low == nil || *day.Open.Value <= 0 {
			t.noData = true
			continue
		}
		openID, err := b.s.Store.AddDraft(ctx, b.sc, *day.Open)
		if err != nil {
			b.cannot(d, "Mandate could not store CoinGecko's answer.")
			return
		}
		lowID, err := b.s.Store.AddDraft(ctx, b.sc, *day.Low)
		if err != nil {
			b.cannot(d, "Mandate could not store CoinGecko's answer.")
			return
		}
		t.moved = true
		t.move = *day.Low.Value / *day.Open.Value - 1
		pct := t.move * 100
		id, err := b.s.Store.AddDerived(ctx, b.sc, store.Derived{Name: "day_move", Label: fmt.Sprintf("How far %s fell on %s", t.h.Symbol, nd.date),
			Subject: mint, SubjectLabel: t.h.Symbol, Unit: "percent", Value: &pct,
			Formula: "its lowest hourly price that day ÷ its price at 00:00 UTC − 1",
			Worked:  fmt.Sprintf("%s ÷ %s − 1 = %s", reading.Money(*day.Low.Value), reading.Money(*day.Open.Value), reading.Percent(pct)),
			Parents: []int64{openID, lowID}, At: nd.at})
		if err != nil {
			b.cannot(d, "Mandate could not store CoinGecko's answer.")
			return
		}
		t.ids = []int64{id, openID, lowID}
	}

	var missing []string
	missingValue := 0.0
	for _, t := range toks {
		if t.noData {
			missing = append(missing, t.h.Symbol)
			missingValue += t.value
		}
	}
	if len(missing) > 0 && missingValue > total/2 {
		b.cannot(d, fmt.Sprintf("CoinGecko has no price for %s on that day.", joinAnd(missing)))
		return
	}

	// The day, the treasury after it, and the token that fell most.
	after, parents := 0.0, []int64{}
	var worst *dayToken
	for _, t := range toks {
		after += t.value * (1 + t.move)
		parents = append(parents, t.ids...)
		parents = append(parents, t.h.ValueFact)
		if t.moved && t.move < 0 && (worst == nil || t.move < worst.move) {
			worst = t
		}
	}
	lost := total - after
	fall := 0.0
	if total > 0 {
		fall = lost / total * 100
	}
	where := holder(g.found.Kind)
	your := yours(g.found.Kind)
	afterID, err := b.s.Store.AddDerived(ctx, b.sc, store.Derived{Name: "day_after", Label: fmt.Sprintf("The %s after %s", strings.TrimPrefix(where, "the "), nd.date),
		Subject: g.found.Vault, SubjectLabel: capFirst(strings.TrimPrefix(where, "the ")), Unit: "usd", Value: &after,
		Formula: "each coin's value at the check-up × (1 + how far it fell that day); coins with no price that day keep their value",
		Worked:  fmt.Sprintf("%s before, %s after", reading.Exact(total), reading.Exact(after)), Parents: nonZero(parents), At: g.now})
	if err != nil {
		b.cannot(d, "Mandate could not store the working.")
		return
	}
	lostID, _ := b.s.Store.AddDerived(ctx, b.sc, store.Derived{Name: "day_lost", Label: fmt.Sprintf("What %s would have lost on %s", where, nd.date),
		Subject: g.found.Vault, SubjectLabel: capFirst(strings.TrimPrefix(where, "the ")), Unit: "usd", Value: &lost,
		Formula: "value at the check-up − value after the day", Worked: fmt.Sprintf("%s − %s = %s", reading.Exact(total), reading.Exact(after), reading.Exact(lost)),
		Parents: []int64{afterID}, At: g.now})
	fallFig := fig(fall, "percent", afterID)
	afterFig := fig(after, "usd", afterID)
	afterFig.Display = reading.Money(about(after))
	d.Fall, d.After = fallFig, afterFig
	d.Lost = fig(lost, "usd", lostID, afterID)
	d.Lost.Display = aboutWords(reading.Money(about(lost)))
	// one answer to one question: "nothing" only for exactly nothing; a loss
	// under $1 or under 0.01% is "almost nothing" in the sentence and the number
	switch {
	case lost <= 0:
		d.Lost.Display = "nothing"
	case fall < 0.01:
		d.Lost.Display = "almost nothing"
	case lost < 1:
		d.Lost.Display = "under $1" // a small holding that fell a real share: the figures beside it say so too
	}
	d.Grade, d.GradeWords = GradeDays, GradeWords[GradeDays]
	if lost <= 0 || worst == nil {
		d.Says = fmt.Sprintf("%s would not have fallen. None of its tokens dropped that day.", capFirst(your))
	} else {
		d.Says = fmt.Sprintf("%s would have fallen %s, to %s. %s fell most.", capFirst(your), reading.Percent(fall), afterFig.Display, worst.h.Symbol)
		d.Worst = worst.h.Symbol
	}
	d.Sentence = nd.date + ": " + lowerFirst(d.Says)
	d.NoPrice = missing

	for _, t := range toks[:min(len(toks), MaxDayTokens)] {
		mv := Move{Symbol: t.h.Symbol}
		if t.moved {
			mv.Move = fig(t.move*100, "percent", t.ids...)
		}
		d.Moves = append(d.Moves, mv)
	}

	// Runway before and after, when it is known.
	if rw := r.Runway; rw.Known && rw.Months != nil && rw.MonthlySpend != nil && rw.MonthlySpend.Value != nil && *rw.MonthlySpend.Value > 0 {
		stable, ids := 0.0, []int64{}
		for _, t := range toks {
			if t.h.Stable {
				stable += t.value * (1 + t.move)
				ids = append(ids, t.ids...)
			}
		}
		months := stable / *rw.MonthlySpend.Value
		id, err := b.s.Store.AddDerived(ctx, b.sc, store.Derived{Name: "day_runway", Label: "Runway after " + nd.date, Subject: g.found.Vault,
			SubjectLabel: capFirst(strings.TrimPrefix(where, "the ")), Unit: "months", Value: &months,
			Formula: "stablecoins after the day ÷ monthly spending", Worked: fmt.Sprintf("%s ÷ %s", reading.Exact(stable), reading.Money(*rw.MonthlySpend.Value)),
			Parents: nonZero(append(ids, rw.MonthlySpend.FactIDs...)), At: g.now})
		if err == nil {
			d.RunwayBefore = rw.Months
			d.RunwayAfter = fig(months, "months", id)
			if math.Round(months*10) == math.Round(*rw.Months.Value*10) {
				d.RunwayAfter = rw.Months
			}
		}
	}

	// What the fix would change: the sale moved into the token it buys.
	if fx := r.Fix; (fx.Status == "ready" || fx.Status == "yourself") && fx.Worth != nil && fx.Worth.Value != nil {
		sold := *fx.Worth.Value
		var sell, buy *dayToken
		for _, t := range toks {
			if t.h.Symbol == fx.SellSymbol && sell == nil {
				sell = t
			}
			if t.h.Symbol == fx.BuySymbol && buy == nil {
				buy = t
			}
		}
		if sell != nil && sell.moved {
			buyMove := 0.0
			if buy != nil {
				buyMove = buy.move
			}
			saves := sold*(-sell.move) - sold*(-buyMove)
			id, err := b.s.Store.AddDerived(ctx, b.sc, store.Derived{Name: "day_fix_saves", Label: "What the fix would change on " + nd.date, Subject: g.found.Vault,
				SubjectLabel: capFirst(strings.TrimPrefix(where, "the ")), Unit: "usd", Value: &saves,
				Formula: "the fix's sale × (how far the token it sells fell − how far the token it buys fell)",
				Worked:  fmt.Sprintf("%s × (%s − %s)", reading.Money(sold), reading.Percent(-sell.move*100), reading.Percent(-buyMove*100)),
				Parents: nonZero(append(append([]int64{}, fx.Worth.FactIDs...), append(sell.ids, idsOf(buy)...)...)), At: g.now})
			if err == nil {
				d.FixSaves = fig(saves, "usd", id)
				d.FixSaves.Display = aboutWords(reading.Money(about(math.Abs(saves))))
				switch {
				case saves >= 1:
					d.FixLine = fmt.Sprintf("With the fix, it would have lost %s less.", d.FixSaves.Display)
				case saves <= -1:
					d.FixLine = fmt.Sprintf("The fix would not help on this day: it moves money into %s, which fell more than %s.", fx.BuySymbol, fx.SellSymbol)
				}
			}
		}
	}

	var notes []string
	if len(missing) > 0 {
		pron := "it stays"
		if len(missing) > 1 {
			pron = "they stay"
		}
		notes = append(notes, fmt.Sprintf("CoinGecko has no price for %s on that day, so %s at the price at the check-up.", joinAnd(missing), pron))
	}
	if len(kept) > 0 {
		notes = append(notes, fmt.Sprintf("Mandate played the %d largest holdings through the day; %s keep%s the price at the check-up.", MaxDayTokens, joinAnd(kept),
			map[bool]string{true: "s", false: ""}[len(kept) == 1]))
	}
	d.Note = strings.Join(notes, " ")
}

func idsOf(t *dayToken) []int64 {
	if t == nil {
		return nil
	}
	return t.ids
}

// daysPart is the fourth line from the two days: "This treasury would have lost
// about $9,100 on 10 October 2025." and "And about $2,530 on 11 March 2023."
// The grade (2 market days, or Could not check) never repeats the line.
func daysPart(kind string, days []MarketDay) (grade, line, say string) {
	who := "This treasury" // anyone may check any address
	if kind == KindWallet {
		who = "This wallet"
	}
	var done, failed []MarketDay
	for _, d := range days {
		switch d.Grade {
		case GradeDays:
			done = append(done, d)
		case GradeUnknown:
			failed = append(failed, d)
		}
	}
	why := func(d MarketDay) string { return strings.TrimPrefix(d.Sentence, "Could not check: ") }
	switch {
	case len(done) == 0 && len(failed) == 0:
		return GradeNotChecked, "Mandate has not put these holdings through the two days.", ""
	case len(done) == 0:
		line = why(failed[0])
		if len(failed) > 1 && why(failed[1]) != line {
			say = why(failed[1])
		}
		return GradeUnknown, line, say
	}
	lostOn := func(d MarketDay, first bool) string {
		s := ""
		switch {
		case d.Lost == nil || d.Lost.Value == nil || *d.Lost.Value <= 0:
			s = fmt.Sprintf("%s would have lost nothing on %s", who, d.Date)
			if !first {
				s = fmt.Sprintf("And nothing on %s", d.Date)
			}
		case first:
			s = fmt.Sprintf("%s would have lost %s on %s", who, d.Lost.Display, d.Date)
		default:
			s = fmt.Sprintf("And %s on %s", d.Lost.Display, d.Date)
		}
		if len(d.NoPrice) > 0 {
			s += fmt.Sprintf(", not counting %s, which had no price that day", joinAnd(d.NoPrice))
		}
		return s + "."
	}
	line = lostOn(done[0], true)
	var more []string
	switch {
	case len(done) > 1:
		more = append(more, lostOn(done[1], false))
	case len(failed) > 0:
		more = append(more, failed[0].Date+" could not be checked: "+why(failed[0]))
	}
	if f := done[0].FixSaves; f != nil && f.Value != nil && *f.Value >= 1 {
		more = append(more, fmt.Sprintf("The fix would cut the first loss by %s.", f.Display))
	}
	return GradeDays, line, strings.Join(more, " ")
}

// daysLine is the fourth line as parts writes it.
func daysLine(kind string, part func(id, name, grade, line, say string, retry bool) Part, days []MarketDay) Part {
	grade, line, say := daysPart(kind, days)
	return part("days", DaysName, grade, line, say, false)
}
