package scheduler

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mide-clp/mandate/research/core/internal/scoring"
)

// claimRow is one evidence row the scorer reads, with its claim's words.
type claimRow struct {
	scoring.Row
	text string
}

// factFigure is a figure a claim states: a percentage, or an amount with a
// scale or of 1,000 and more ("$23.80M", "64.68%"). The coin page
// (core/internal/coinresearch factKeys) reads figures the same way.
var factFigure = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)\s?(%|million\b|billion\b|m\b|b\b|k\b)?`)

// factDate is a date or a year in a claim.
var factDate = regexp.MustCompile(`\b(19|20)\d\d(-\d\d){0,2}\b`)

// factAuthority names the on-chain rights a claim can state.
var factAuthority = regexp.MustCompile(`(?i)\b(mint|freeze)\s+authorit`)

// factKeys are the facts a claim states, each figure to two significant
// digits so "$23.80M" and "$23.8 million" are one fact.
func factKeys(text string) map[string]bool {
	keys := map[string]bool{}
	text = factDate.ReplaceAllString(text, " ") // "2026-12-07", "in 2025": a date, not a figure
	for _, m := range factFigure.FindAllStringSubmatch(text, -1) {
		v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
		if err != nil || v == 0 {
			continue
		}
		unit := strings.ToLower(m[2])
		switch unit {
		case "million", "m":
			v, unit = v*1e6, ""
		case "billion", "b":
			v, unit = v*1e9, ""
		case "k":
			v, unit = v*1e3, ""
		}
		if unit != "%" && v < 1000 {
			continue // "top 10", "30 days": too common to be the fact
		}
		mag := math.Pow(10, math.Floor(math.Log10(v))-1)
		keys[unit+strconv.FormatFloat(math.Round(v/mag)*mag, 'g', -1, 64)] = true
	}
	for _, m := range factAuthority.FindAllStringSubmatch(text, -1) {
		keys["authority:"+strings.ToLower(m[1])] = true
	}
	return keys
}

var reliabilityRank = map[string]int{"primary": 0, "secondary": 1}

// oneFactOnce is the rows to score with each fact counted once: a claim
// whose every figure or authority a more reliable (or earlier) claim on the
// same side already states is left out, so two researchers reporting the
// same fees add one claim's weight, not two. A claim with no figure always
// counts.
func oneFactOnce(rows []claimRow) []scoring.Row {
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	rank := func(r string) int {
		if n, ok := reliabilityRank[r]; ok {
			return n
		}
		return 2
	}
	sort.SliceStable(order, func(a, b int) bool { return rank(rows[order[a]].Reliability) < rank(rows[order[b]].Reliability) })
	seen := map[bool]map[string]bool{true: {}, false: {}}
	keep := make([]bool, len(rows))
	for _, i := range order {
		keys := factKeys(rows[i].text)
		side := seen[rows[i].Supports]
		covered := len(keys) > 0
		for k := range keys {
			covered = covered && side[k]
		}
		if covered {
			continue
		}
		keep[i] = true
		for k := range keys {
			side[k] = true
		}
	}
	out := make([]scoring.Row, 0, len(rows))
	for i, r := range rows {
		if keep[i] {
			out = append(out, r.Row)
		}
	}
	return out
}
