package checkup

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// Reword gives a stored report today's words when it is read: a check-up
// stays the reading it was, but its sentences follow the wording rules of
// now. Anyone may check any address, so no "your"; when who must sign needs
// work for a reason other than the signatures needed, that reason leads; a
// share that rounds to 100 reads 100%; the read time has no year. A report
// that cannot be read is given back as it is.
func Reword(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return raw
	}
	var r struct {
		AsOf      time.Time `json:"as_of"`
		AsOfWords string    `json:"as_of_words"`
		Money     struct {
			Say      string `json:"say"`
			Holdings []struct {
				Symbol string `json:"symbol"`
				Flag   string `json:"flag"`
			} `json:"holdings"`
		} `json:"money"`
		Signing *struct {
			Line  string   `json:"line"`
			Say   string   `json:"say"`
			Fails []string `json:"fails"`
			Rows  []struct {
				Key   string `json:"key"`
				Grade string `json:"grade"`
			} `json:"rows"`
		} `json:"signing"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return raw
	}
	s := string(raw)
	swap := func(old, new string) {
		if old == "" || old == new {
			return
		}
		o, _ := json.Marshal(old)
		n, _ := json.Marshal(new)
		s = strings.ReplaceAll(s, string(o), string(n))
	}
	if r.AsOfWords != "" && !r.AsOf.IsZero() {
		swap(r.AsOfWords, r.AsOf.UTC().Format("2 Jan, 15:04")+" UTC")
	}
	if g := r.Signing; g != nil && len(g.Fails) > 0 {
		thrWork := false
		for _, row := range g.Rows {
			if row.Key == "threshold" && row.Grade == "work" {
				thrWork = true
			}
		}
		fails := strings.Join(g.Fails, " ")
		if !thrWork && g.Line != g.Fails[0] && strings.HasPrefix(g.Say, fails) {
			wait := strings.TrimSpace(strings.TrimPrefix(g.Say, fails))
			say := strings.TrimSpace(strings.Join(g.Fails[1:], " ") + " " + oldWords.Replace(g.Line) + " " + wait)
			swap(g.Say, say)
			swap(g.Line, g.Fails[0])
		}
	}
	// "CoinGecko gives ORCA two prices" when ORCA's prices agree and one
	// other coin's do not: name that coin
	if m := pricesDiffer.FindStringSubmatch(r.Money.Say); m != nil {
		named, differ := "", []string{}
		for _, h := range r.Money.Holdings {
			if h.Symbol == m[1] && h.Flag != "prices_disagree" {
				named = h.Symbol
			}
			if h.Flag == "prices_disagree" {
				differ = append(differ, h.Symbol)
			}
		}
		switch {
		case named == "" || len(differ) == 0, len(differ) > 1 && m[2] == "":
		case len(differ) == 1:
			swap(r.Money.Say, strings.Replace(r.Money.Say, "CoinGecko gives "+named+" two prices", "CoinGecko gives "+differ[0]+" two prices", 1))
		default:
			swap(r.Money.Say, strings.Replace(r.Money.Say, m[0], "CoinGecko gives "+joinAnd(differ)+" two prices each, up to "+m[2]+" apart", 1))
		}
	}
	s = yourSigners.ReplaceAllString(s, "of this team's $1 signers")
	s = oldWords.Replace(s)
	return json.RawMessage(s)
}

var (
	yourSigners  = regexp.MustCompile(`of your (\d+) signers`)
	pricesDiffer = regexp.MustCompile(`CoinGecko gives (\S+) two prices(?: that differ by ([0-9.]+%))?`)
)

// oldWords are the phrases stored reports said before the wording rules
// changed, and what they say now.
var oldWords = strings.NewReplacer(
	"Your treasury", "This treasury",
	"your treasury", "this treasury",
	"Your stablecoins", "This treasury's stablecoins",
	"your stablecoins", "this treasury's stablecoins",
	"your runway", "this treasury's runway",
	"You would have lost", "This treasury would have lost",
	"With the fix, you would have lost", "With the fix, it would have lost",
	"your members approve", "its members approve",
	"Your Squads", "This Squads",
	"100.0%", "100%",
	"Ask your signers", "Ask the signers",
	"You could lose only", "This team could lose only",
	"Signers you could lose", "Signers it could lose",
	"signer you could lose", "signer it could lose",
)
