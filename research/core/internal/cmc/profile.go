package cmc

// The stored profile, read back for GET /api/subjects/{id}/cmc and the
// regime endpoint. Read only: nothing here calls CoinMarketCap.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LinkKinds are the url kinds kept, in the order they are shown, with
// their names.
var LinkKinds = []struct{ Key, Label string }{
	{"website", "website"}, {"technical_doc", "docs"}, {"source_code", "source code"}, {"explorer", "explorer"},
	{"twitter", "X"}, {"chat", "chat"}, {"announcement", "announcements"}, {"message_board", "forum"}, {"reddit", "Reddit"},
}

// Link is one url of a kind.
type Link struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	URL   string `json:"url"`
}

// FirstLinks is one url per kind, in LinkKinds order.
func FirstLinks(urls map[string][]string) []Link {
	out := []Link{}
	for _, k := range LinkKinds {
		if list := urls[k.Key]; len(list) > 0 {
			out = append(out, Link{Kind: k.Key, Label: k.Label, URL: list[0]})
		}
	}
	return out
}

// StoredProfile is the profile as stored, with its links one per kind.
type StoredProfile struct {
	AssetInfo
	Links     []Link    `json:"links"`
	FetchedAt time.Time `json:"fetched_at"`
	// Claims says which fields are the project's own words.
	Claims string `json:"claims"`
}

// StoredQuote is the newest daily quote row.
type StoredQuote struct {
	QuoteDetail
	Day    string    `json:"day"`
	Source string    `json:"source"`
	At     time.Time `json:"fetched_at"`
}

// Regime is one day of cmc_regime_daily.
type Regime struct {
	Day                  string     `json:"day"`
	FearGreed            *int       `json:"fear_greed"`
	FearGreedLabel       *string    `json:"fear_greed_label"`
	FearGreedAt          *time.Time `json:"fear_greed_at"`
	BTCDominance         *float64   `json:"btc_dominance"`
	ETHDominance         *float64   `json:"eth_dominance"`
	TotalMarketCap       *float64   `json:"total_market_cap"`
	StablecoinMarketCap  *float64   `json:"stablecoin_market_cap"`
	DefiMarketCap        *float64   `json:"defi_market_cap"`
	DerivativesVolume24h *float64   `json:"derivatives_volume_24h"`
	FetchedAt            time.Time  `json:"fetched_at"`
}

// SubjectView is GET /api/subjects/{id}/cmc.
type SubjectView struct {
	SubjectID   string         `json:"subject_id"`
	CMCID       *int           `json:"cmc_id"`
	Slug        *string        `json:"slug"`
	URL         string         `json:"url,omitempty"`
	Note        *string        `json:"note"`
	Source      string         `json:"source,omitempty"`
	Profile     *StoredProfile `json:"profile"`
	Quote       *StoredQuote   `json:"quote"`
	HistoryDays int            `json:"history_days"`
	Regime      *Regime        `json:"regime"`
}

// ErrNoSubject is a subject that does not exist.
var ErrNoSubject = errors.New("no such subject")

// ClaimsNote names the fields that are the project's own claims.
const ClaimsNote = "description, tags and the self reported figures are the project's own words: self reported, not verified"

// ReadProfileByID reads the stored profile of a CoinMarketCap id; nil when
// none is stored.
func ReadProfileByID(ctx context.Context, pool *pgxpool.Pool, id int) (*StoredProfile, error) {
	var p StoredProfile
	var tags, urls, contracts, srTags []byte
	var desc, cat, notice, slug, name, sym *string
	err := pool.QueryRow(ctx, `select cmc_id, slug, name, symbol, description, tags, category, urls, contracts, date_added, date_launched, notice,
			self_reported_circulating_supply::float8, self_reported_market_cap::float8, self_reported_tags, infinite_supply, fetched_at
		from cmc_asset_info where cmc_id = $1`, id).Scan(&p.ID, &slug, &name, &sym, &desc, &tags, &cat, &urls, &contracts, &p.DateAdded,
		&p.DateLaunched, &notice, &p.SelfReportedCirculatingSupply, &p.SelfReportedMarketCap, &srTags, &p.InfiniteSupply, &p.FetchedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	str := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	p.Slug, p.Name, p.Symbol, p.Description, p.Category, p.Notice = str(slug), str(name), str(sym), str(desc), str(cat), str(notice)
	_ = json.Unmarshal(tags, &p.Tags)
	_ = json.Unmarshal(urls, &p.URLs)
	_ = json.Unmarshal(contracts, &p.Contracts)
	_ = json.Unmarshal(srTags, &p.SelfReportedTags)
	if p.Tags == nil {
		p.Tags = []Tag{}
	}
	if p.Contracts == nil {
		p.Contracts = []Contract{}
	}
	if p.URLs == nil {
		p.URLs = map[string][]string{}
	}
	if p.SelfReportedTags == nil {
		p.SelfReportedTags = []string{}
	}
	sort.SliceStable(p.Contracts, func(i, j int) bool { return p.Contracts[i].Chain < p.Contracts[j].Chain })
	p.Links = FirstLinks(p.URLs)
	p.Claims = ClaimsNote
	return &p, nil
}

// ReadLatestQuote is the newest daily row of an id; nil when none.
func ReadLatestQuote(ctx context.Context, pool *pgxpool.Pool, id int) (*StoredQuote, int, error) {
	var q StoredQuote
	var note *string
	var day time.Time
	err := pool.QueryRow(ctx, `select cmc_id, day, source, price::float8, market_cap::float8, circulating_supply::float8, total_supply::float8,
			max_supply::float8, supply_note, unlocked_circulating_supply::float8, unlocked_market_cap::float8, fully_diluted_market_cap::float8,
			market_cap_dominance::float8, percent_change_1h::float8, percent_change_24h::float8, percent_change_7d::float8,
			percent_change_30d::float8, percent_change_60d::float8, percent_change_90d::float8, volume_24h::float8, volume_7d::float8,
			volume_30d::float8, cex_volume_24h::float8, dex_volume_24h::float8, tvl_ratio::float8, num_market_pairs, cmc_rank, quoted_at, fetched_at
		from cmc_quote_daily where cmc_id = $1 order by day desc limit 1`, id).Scan(&q.ID, &day, &q.Source, &q.Price, &q.MarketCap,
		&q.CirculatingSupply, &q.TotalSupply, &q.MaxSupply, &note, &q.UnlockedCirculatingSupply, &q.UnlockedMarketCap, &q.FullyDilutedMarketCap,
		&q.MarketCapDominance, &q.PercentChange1h, &q.PercentChange24h, &q.PercentChange7d, &q.PercentChange30d, &q.PercentChange60d,
		&q.PercentChange90d, &q.Volume24h, &q.Volume7d, &q.Volume30d, &q.CexVolume24h, &q.DexVolume24h, &q.TVLRatio, &q.NumMarketPairs,
		&q.CMCRank, &q.QuotedAt, &q.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if note != nil {
		q.SupplyNote = *note
	}
	q.Day = day.Format("2006-01-02")
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from cmc_quote_daily where cmc_id = $1`, id).Scan(&n); err != nil {
		return &q, 0, err
	}
	return &q, n, nil
}

// ReadRegimes is the newest days of the regime, newest first.
func ReadRegimes(ctx context.Context, pool *pgxpool.Pool, days int) ([]Regime, error) {
	rows, err := pool.Query(ctx, `select day, fear_greed, fear_greed_label, fear_greed_at, btc_dominance::float8, eth_dominance::float8,
			total_market_cap::float8, stablecoin_market_cap::float8, defi_market_cap::float8, derivatives_volume_24h::float8, fetched_at
		from cmc_regime_daily order by day desc limit $1`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Regime{}
	for rows.Next() {
		var r Regime
		var day time.Time
		if err := rows.Scan(&day, &r.FearGreed, &r.FearGreedLabel, &r.FearGreedAt, &r.BTCDominance, &r.ETHDominance, &r.TotalMarketCap,
			&r.StablecoinMarketCap, &r.DefiMarketCap, &r.DerivativesVolume24h, &r.FetchedAt); err != nil {
			return nil, err
		}
		r.Day = day.Format("2006-01-02")
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReadSubject is a subject's CoinMarketCap view: its match, the stored
// profile, the newest daily quote and the newest regime day.
func ReadSubject(ctx context.Context, pool *pgxpool.Pool, subjectID string) (*SubjectView, error) {
	v := &SubjectView{SubjectID: subjectID}
	var exists bool
	if err := pool.QueryRow(ctx, `select exists (select 1 from subjects where id::text = $1)`, subjectID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNoSubject
	}
	err := pool.QueryRow(ctx, `select cmc_id, cmc_slug, cmc_note from subject_tokens where subject_id::text = $1`, subjectID).Scan(&v.CMCID, &v.Slug, &v.Note)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if v.Slug != nil {
		v.URL = CurrencyURL(*v.Slug)
		if ValidSlug(*v.Slug) {
			v.Source = "coinmarketcap.com/currencies/" + *v.Slug
		}
	}
	if v.CMCID != nil && *v.CMCID > 0 {
		if v.Profile, err = ReadProfileByID(ctx, pool, *v.CMCID); err != nil {
			return nil, err
		}
		if v.Quote, v.HistoryDays, err = ReadLatestQuote(ctx, pool, *v.CMCID); err != nil {
			return nil, err
		}
	}
	rs, err := ReadRegimes(ctx, pool, 1)
	if err != nil {
		return nil, err
	}
	if len(rs) > 0 {
		v.Regime = &rs[0]
	}
	return v, nil
}
