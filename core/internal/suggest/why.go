package suggest

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
)

// WhyHeading is the card's heading over the investigation's reasons.
const WhyHeading = "Why Mandate suggests this"

// Source is where the investigation's figures came from and when.
type Source struct {
	Name  string    `json:"name"`
	At    time.Time `json:"at"`
	Words string    `json:"words"`
}

// Why is the investigation's reasoning in plain words, with its sources
// and the date it was written.
type Why struct {
	Text     string    `json:"text"`
	Sources  []Source  `json:"sources"`
	At       time.Time `json:"at"`
	AtWords  string    `json:"at_words"`
	Decision string    `json:"decision"`
	// From names the investigation: "review:1" or "run:4".
	From string `json:"from"`
}

var tokenRe = regexp.MustCompile(`\{fact:(\d+)\}`)

// Plain writes each {fact:N} as the fact's figure; a fact not found is
// dropped with the token.
func Plain(text string, facts map[int64]store.FactSource) string {
	out := tokenRe.ReplaceAllStringFunc(text, func(tok string) string {
		id, _ := strconv.ParseInt(tokenRe.FindStringSubmatch(tok)[1], 10, 64)
		if f, ok := facts[id]; ok && f.Display != "" {
			return f.Display
		}
		return ""
	})
	return strings.Join(strings.Fields(out), " ")
}

// sourceName is a fact's source as a person reads it.
func sourceName(src string) string {
	switch src {
	case "coingecko":
		return "CoinGecko"
	case "solana_rpc":
		return "Solana"
	case "declared":
		return "The team's own settings"
	}
	return "Worked out by Mandate from the figures it read"
}

// SourcesOf lists each source once with its newest reading, Solana and
// CoinGecko first.
func SourcesOf(facts map[int64]store.FactSource) []Source {
	by := map[string]time.Time{}
	for _, f := range facts {
		n := sourceName(f.Source)
		if f.AsOf.After(by[n]) {
			by[n] = f.AsOf.UTC()
		}
	}
	out := []Source{}
	for n, at := range by {
		out = append(out, Source{Name: n, At: at, Words: n + ", read " + reading.When(at) + " UTC"})
	}
	rank := func(n string) int {
		switch n {
		case "Solana":
			return 0
		case "CoinGecko":
			return 1
		}
		return 2
	}
	sort.Slice(out, func(i, j int) bool {
		if rank(out[i].Name) != rank(out[j].Name) {
			return rank(out[i].Name) < rank(out[j].Name)
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// WhyOf builds the reasons an investigation gave: its text with figures
// written out, the sources of the facts it cited, and when.
func (s *Suggester) WhyOf(ctx context.Context, teamID int64, text string, ids []int64, at time.Time, decision, from string) (*Why, error) {
	for _, m := range tokenRe.FindAllStringSubmatch(text, -1) {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	facts, err := s.Store.FactSources(ctx, teamID, ids)
	if err != nil {
		return nil, err
	}
	at = at.UTC()
	return &Why{Text: Plain(text, facts), Sources: SourcesOf(facts), At: at, AtWords: reading.When(at) + " UTC", Decision: decision, From: from}, nil
}

// memoText is a stored memo's headline and paragraphs as one text.
func memoText(raw []byte) (string, string) {
	var m struct {
		Headline   string `json:"headline"`
		Paragraphs []struct {
			Text string `json:"text"`
		} `json:"paragraphs"`
	}
	_ = json.Unmarshal(raw, &m)
	parts := []string{}
	for _, p := range m.Paragraphs {
		if t := strings.TrimSpace(p.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.TrimSpace(m.Headline), strings.Join(parts, " ")
}

// ByMandate marks a suggestion Mandate withdrew after looking into it.
const ByMandate = "mandate"

// FollowSigners acts on the latest closer look's answer on the signers: a
// propose writes the threshold suggestion with its reasons; a watch or a
// decline withdraws an open threshold suggestion written before Mandate
// looked into it (from the rule alone).
func (s *Suggester) FollowSigners(ctx context.Context, teamID int64) error {
	if _, err := s.Threshold(ctx, teamID); err != nil {
		return err
	}
	v, err := s.Store.LatestSignersVerdict(ctx, teamID)
	if err != nil || v.Decision == "propose" {
		return nil
	}
	open, err := s.Store.OpenSuggestions(ctx, teamID)
	if err != nil {
		return err
	}
	for _, g := range open {
		if g.Kind != "threshold" {
			continue
		}
		var c Card
		_ = json.Unmarshal(g.Card, &c)
		if c.Why != nil {
			continue
		}
		if err := s.Store.EndSuggestion(ctx, teamID, g.ID, "dismissed", ByMandate, s.now()); err != nil {
			continue
		}
		_, _ = s.Store.Emit(ctx, teamID, "suggestion", "suggestion:"+strconv.FormatInt(g.ID, 10),
			"Mandate looked into the signers and withdrew its suggestion: "+g.Title+".")
	}
	return nil
}
