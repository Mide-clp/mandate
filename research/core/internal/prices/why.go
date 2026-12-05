package prices

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/cmc"
)

// The reasons below finish the console's "Price unavailable: ..." line, so
// each is a plain clause with no source jargon beyond the source's name.

var (
	base58Addr = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{32,44}$`)
	evmAddr    = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
)

// addressLike says whether an identifier is a contract or mint address.
func addressLike(s string) bool { return base58Addr.MatchString(s) || evmAddr.MatchString(s) }

// Why is the reason a target has no price path at all; "" when Route
// finds one.
func Why(t Target) string {
	if Route(t) != "" {
		return ""
	}
	kind := strings.ToLower(t.Kind)
	switch kind {
	case "coin":
		return "no CoinGecko id is stored for it"
	case "stock":
		return "no ticker is stored for it"
	case "token", "memecoin":
		return "no contract address is stored for it"
	case "protocol", "project":
		return "it is priced by its token, and no token for it is known yet (neither DefiLlama nor CoinGecko names one)"
	case "":
		return "its kind is not recorded"
	}
	return "Mandate has no price source for a " + kind
}

// late swaps a reason for "did not answer in time" when the deadline is
// what cut the quote short.
func late(ctx context.Context, reason string) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "the price sources did not answer in time; the next check tries again"
	}
	return reason
}

// coinWhy is why CoinGecko gave a coin no price.
func coinWhy(ctx context.Context, t Target, err error) string {
	if err != nil {
		return late(ctx, "CoinGecko did not answer ("+shortErr(err)+"); the next check tries again")
	}
	id := t.CoinID()
	if id != strings.ToLower(id) {
		return fmt.Sprintf("CoinGecko has no coin with the id %q; it was recorded by its ticker, not its CoinGecko id", id)
	}
	return fmt.Sprintf("CoinGecko has no price for the id %q", id)
}

// dexWhy is why DexScreener gave a token no price.
func dexWhy(ctx context.Context, err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "no pairs"):
		return "no exchange lists a pool for this address on DexScreener or CoinGecko"
	case strings.Contains(msg, "no price on the deepest pair"):
		return "its deepest pool on DexScreener has no price"
	}
	return late(ctx, "DexScreener did not answer ("+shortErr(err)+"); the next check tries again")
}

// withCMC adds what CoinMarketCap said to a reason a target got no price.
func withCMC(ctx context.Context, reason string, err error) string {
	var add string
	var b *cmc.BudgetError
	switch {
	case err == nil:
		add = "CoinMarketCap has no price for it either"
	case errors.As(err, &b):
		add = "CoinMarketCap was not asked (" + strings.TrimPrefix(b.Why, "coinmarketcap: ") + ")"
	default:
		add = "CoinMarketCap did not answer (" + shortErr(err) + ")"
	}
	reason = strings.TrimSuffix(strings.TrimSpace(reason), ".")
	if reason == "" {
		return late(ctx, add)
	}
	return reason + "; " + add
}

// shortErr keeps an error to a status or a few words, with no URL (and so
// no key) in it.
func shortErr(err error) string {
	msg := stripURL(err).Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 && len(msg)-i < 40 {
		msg = msg[i+2:]
	}
	if len(msg) > 60 {
		msg = msg[:60]
	}
	return strings.TrimSpace(msg)
}

// Explain adds what the database knows to a coin's reason: when a coin
// was recorded by a ticker that several CoinGecko coins share, it names
// how many, so the operator knows why Mandate will not pick one.
func Explain(ctx context.Context, pool *pgxpool.Pool, targets []Target, why map[string]string) {
	if pool == nil {
		return
	}
	for _, t := range targets {
		r, ok := why[t.SubjectID]
		if !ok || !strings.Contains(r, "recorded by its ticker") {
			continue
		}
		sym := strings.TrimSpace(t.Symbol)
		if sym == "" {
			sym = t.Identifier
		}
		var n int
		var names []string
		if err := pool.QueryRow(ctx, `select count(*), coalesce((array_agg(name order by name))[1:3], '{}') from cg_coins where lower(symbol) = lower($1)`, sym).
			Scan(&n, &names); err != nil || n == 0 {
			continue
		}
		if n == 1 {
			why[t.SubjectID] = r + fmt.Sprintf(". One CoinGecko coin uses the ticker %s (%s), but a ticker alone is not proof it is that coin", strings.ToUpper(sym), names[0])
			continue
		}
		why[t.SubjectID] = r + fmt.Sprintf(". %d CoinGecko coins use the ticker %s (%s among them), so Mandate will not guess which one it is",
			n, strings.ToUpper(sym), strings.Join(names, ", "))
	}
}
