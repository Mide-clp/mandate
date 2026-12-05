package themes

// The trend radar (operator, 20 Oct 2026: "if there's a shift towards new
// trend, can Mandate identify current trend and future trend and build
// themes around"). After the nightly scan, with no AI and no new data
// source, it reads what Mandate already stores and sorts what moves
// into two columns:
//
//   Now   a trend already running: the basket strong over 30 days against
//         BTC (10% or more) or SPY (5%), and either breadth above 50% or the
//         category's share of the market rising (a stock ETF: its breakout
//         signal).
//   Next  early and unconfirmed, two or more of: 7 day strength picking up
//         while the 30 day is still modest; breadth widening by 15 points or
//         more in 7 days; the smaller half of the members leading the
//         larger over 7 days; volume up 1.2 times its month before the price
//         moves; TVL up 15% while the price is flat; exchange listings
//         clustering (2 or more members newly listed in 14 days); cluster
//         pairs among its members; for stocks, an earnings cluster.
//
// The floors: category volume at least $50M (an ETF's 20 day dollar volume),
// at least 3 members of $20M or more, not already a live theme, not
// dismissed in the last 30 days, and seen on 3 of the last 5 days. An entry
// below persistence is shown with its days seen; only persistent ones may
// become themes on their own (radar_pass.go), and nothing is ever adopted
// without the operator.

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// The radar's thresholds.
const (
	RadarStrongCrypto  = 10.0 // basket 30 day move against BTC, percent
	RadarStrongStocks  = 5.0  // against SPY
	RadarBreadth       = 50.0 // percent of members up
	RadarShareRise     = 5.0  // category share change, percent
	RadarAccelCrypto   = 5.0  // 7 day move picking up, percent
	RadarAccelStocks   = 2.0
	RadarWiden         = 15.0 // breadth points in 7 days
	RadarSmallCrypto   = 5.0  // small half ahead of the large half over 7 days, points
	RadarSmallStocks   = 2.0
	RadarVolumeFirst   = 1.2  // volume against its month, before price
	RadarVolumeTop     = 1.5  // the volume line the leader breakout reads; above it the move is no longer early
	RadarTVLRise       = 15.0 // TVL change, percent, with the price flat
	RadarFlat          = 5.0  // a 30 day move within this is flat
	RadarListings      = 2    // members newly listed on an exchange in 14 days
	RadarNextSignals   = 2    // early signals a Next entry needs
	RadarDays          = 5    // the persistence window
	RadarPersistent    = 3    // days seen in it
	RadarMinVolume     = MinCategoryVolume
	RadarMinMembers    = 3
	RadarMemberFloor   = MinMemberMcap
	RadarReadsPerDay   = 8 // extra category member reads a night, cached a day
	RadarThemesPerDay  = 3 // radar entries that become candidate themes a day
	RadarDismissedDays = 30
)

// RadarReading is one candidate (a category or an ETF) on one day.
type RadarReading struct {
	Market   string `json:"market"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	Day      string `json:"day"`
	Members  int    `json:"members"`
	Big      int    `json:"big_members"` // members of $20M or more
	Volume   float64
	HasVol24 bool
	BasketReading
	BreadthAgo    float64 `json:"breadth_7d_ago"`
	HasBreadthAgo bool    `json:"-"`
	ShareChange   float64 `json:"share_change"`
	ShareDays     int     `json:"share_days"`
	HasShare      bool    `json:"-"`
	TVLChange     float64 `json:"tvl_change"`
	TVLCategory   string  `json:"tvl_category,omitempty"`
	HasTVL        bool    `json:"-"`
	Listings      []string
	Clusters      []string
	Earnings      int  // beats in an earnings cluster in 14 days (stocks)
	Breakout      bool // an ETF breakout signal in 7 days (stocks)
	Top           []MemberRef
}

// RadarSignal is one reason an entry is on the radar.
type RadarSignal struct {
	Key   string  `json:"key"`
	Side  string  `json:"side"` // now or next
	Label string  `json:"label"`
	Line  string  `json:"line"`
	Value float64 `json:"value"`
}

// RadarScore is a reading scored.
type RadarScore struct {
	Kind      string        `json:"kind"` // now, next or "" (not on the radar)
	NowScore  float64       `json:"now_score"`
	NextScore float64       `json:"next_score"`
	Signals   []RadarSignal `json:"signals"`
}

func radarBars(market string) (strong, accel, small float64) {
	if market == "stocks" {
		return RadarStrongStocks, RadarAccelStocks, RadarSmallStocks
	}
	return RadarStrongCrypto, RadarAccelCrypto, RadarSmallCrypto
}

// ScoreRadar sorts one reading into now, next or neither.
func ScoreRadar(r RadarReading) RadarScore {
	strong, accel, small := radarBars(r.Market)
	bench := BenchLabel(r.Market)
	var sig []RadarSignal
	add := func(key, side, label, line string, v float64) {
		sig = append(sig, RadarSignal{key, side, label, line, round(v, 2)})
	}
	// now
	isStrong := r.Has30 && r.Basket30 >= strong
	if isStrong {
		add("strong_30d", "now", "Strong over 30 days", fmt.Sprintf("The median member is %s against %s over 30 days.", pct(r.Basket30), bench), r.Basket30)
	}
	broad := r.Has30 && r.Breadth > RadarBreadth
	if broad {
		add("breadth", "now", "Broad", fmt.Sprintf("%s%% of members are up more than %s%% against %s.", trim(r.Breadth, 0), trim(UpBar(r.Market), 0), bench), r.Breadth)
	}
	rising := r.HasShare && r.ShareChange >= RadarShareRise
	if rising {
		add("share", "now", "Share rising", fmt.Sprintf("Its share of the crypto market is %s over %s.", pct(r.ShareChange), plural(r.ShareDays, "day", "days")), r.ShareChange)
	}
	if r.Breakout {
		add("etf_breakout", "now", "ETF breakout", "The ETF broke out against SPY this week on rising volume.", 1)
	}
	isNow := isStrong && (broad || rising || r.Breakout)

	// next: early, unconfirmed
	next := 0
	if r.Has7 && r.Has30 && r.Basket7 >= accel && r.Basket30 < strong {
		next++
		add("accelerating", "next", "Picking up", fmt.Sprintf("%s against %s over 7 days while the 30 day move is still %s.", pct(r.Basket7), bench, pct(r.Basket30)), r.Basket7)
	}
	if r.Has30 && r.HasBreadthAgo && r.Breadth-r.BreadthAgo >= RadarWiden {
		next++
		add("widening", "next", "Breadth widening", fmt.Sprintf("Breadth went from %s%% to %s%% in 7 days.", trim(r.BreadthAgo, 0), trim(r.Breadth, 0)), r.Breadth-r.BreadthAgo)
	}
	if r.HasSmall && r.SmallLead >= small {
		next++
		add("small_caps", "next", "Small caps leading", fmt.Sprintf("The smaller half of the members is %s points ahead of the larger half over 7 days.", trim(r.SmallLead, 1)), r.SmallLead)
	}
	flat := !r.Has7 || math.Abs(r.Basket7) < accel
	if r.HasVol && r.VolRatio >= RadarVolumeFirst && r.VolRatio < RadarVolumeTop && flat {
		next++
		add("volume_first", "next", "Volume before price", fmt.Sprintf("Volume is %sx its month while the price has barely moved.", trim(r.VolRatio, 2)), r.VolRatio)
	}
	if r.HasTVL && r.TVLChange >= RadarTVLRise && (!r.Has30 || math.Abs(r.Basket30) < RadarFlat) {
		next++
		add("tvl", "next", "TVL before price", fmt.Sprintf("TVL in DefiLlama's %s protocols is %s while the price is flat.", r.TVLCategory, pct(r.TVLChange)), r.TVLChange)
	}
	if len(r.Listings) >= RadarListings {
		next++
		add("listings", "next", "Listings clustering", fmt.Sprintf("%s newly listed on an exchange in 14 days: %s.", plural(len(r.Listings), "member", "members"), strings.Join(firstN(r.Listings, 4), ", ")), float64(len(r.Listings)))
	}
	if len(r.Clusters) > 0 {
		next++
		add("clusters", "next", "Moving together", fmt.Sprintf("%s of its members moved together this week: %s.", plural(len(r.Clusters), "pair", "pairs"), strings.Join(firstN(r.Clusters, 3), "; ")), float64(len(r.Clusters)))
	}
	if r.Earnings >= 3 {
		next++
		add("earnings", "next", "Earnings cluster", fmt.Sprintf("%d holdings beat and rose against SPY within 14 days.", r.Earnings), float64(r.Earnings))
	}
	s := RadarScore{Signals: sig}
	if s.Signals == nil {
		s.Signals = []RadarSignal{}
	}
	if r.Has30 {
		s.NowScore = round(math.Max(0, r.Basket30)/(2*strong)+math.Max(0, r.Breadth-RadarBreadth)/50+math.Max(0, r.ShareChange)/25, 2)
	}
	s.NextScore = float64(next)
	switch {
	case isNow:
		s.Kind = "now"
	case next >= RadarNextSignals:
		s.Kind = "next"
	}
	return s
}

// RadarFloor says why a reading is below the liquidity floor, or "".
func RadarFloor(r RadarReading) string {
	switch {
	case r.Volume < RadarMinVolume:
		return fmt.Sprintf("volume %s, under %s", usd(r.Volume), usd(RadarMinVolume))
	case r.Big < RadarMinMembers:
		return fmt.Sprintf("%s of %s or more, it needs %d", plural(r.Big, "member", "members"), usd(RadarMemberFloor), RadarMinMembers)
	}
	return ""
}

// DaysSeen counts the days a key qualified in the window (oldest first),
// and whether that is persistent.
func DaysSeen(qualified []bool) (int, bool) {
	if len(qualified) > RadarDays {
		qualified = qualified[len(qualified)-RadarDays:]
	}
	n := 0
	for _, q := range qualified {
		if q {
			n++
		}
	}
	return n, n >= RadarPersistent
}

// RadarEntry is one row of the radar as stored and shown.
type RadarEntry struct {
	Day        string         `json:"day"`
	Market     string         `json:"market"`
	Key        string         `json:"key"`
	Kind       string         `json:"kind"`
	Name       string         `json:"name"`
	NowScore   float64        `json:"now_score"`
	NextScore  float64        `json:"next_score"`
	Evidence   map[string]any `json:"evidence"`
	DaysSeen   int            `json:"days_seen"`
	Persistent bool           `json:"persistent"`
	ThemeID    *string        `json:"theme_id"`
	ThemeSlug  *string        `json:"theme_slug,omitempty"`
	Label      string         `json:"label"`
}

// RadarLabel is what an entry's column says of it.
func RadarLabel(kind string, days int, persistent bool) string {
	seen := fmt.Sprintf("seen %d of the last %d days", days, RadarDays)
	if !persistent {
		seen += fmt.Sprintf(", needs %d", RadarPersistent)
	}
	if kind == "next" {
		return "Early, unconfirmed: " + seen
	}
	return "Running: " + seen
}

// rankRadar orders entries for the page and for drafting: persistent
// first, then now before next, then by score.
func rankRadar(es []RadarEntry) {
	sort.SliceStable(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if a.Persistent != b.Persistent {
			return a.Persistent
		}
		if a.Kind != b.Kind {
			return a.Kind == "now"
		}
		if sa, sb := a.NowScore+a.NextScore, b.NowScore+b.NextScore; sa != sb {
			return sa > sb
		}
		return a.Key < b.Key
	})
}

// radarEvidence is what an entry keeps: its signals and its figures.
func radarEvidence(r RadarReading, s RadarScore, floor string) map[string]any {
	ev := map[string]any{"signals": s.Signals, "members": r.Members, "big_members": r.Big, "volume_usd": round(r.Volume, 0)}
	if r.Has30 {
		ev["basket_30d"], ev["breadth_30d"] = round(r.Basket30, 1), round(r.Breadth, 0)
	}
	if r.Has7 {
		ev["basket_7d"] = round(r.Basket7, 1)
	}
	if r.HasBreadthAgo {
		ev["breadth_7d_ago"] = round(r.BreadthAgo, 0)
	}
	if r.HasShare {
		ev["share_change"], ev["share_days"] = round(r.ShareChange, 1), r.ShareDays
	}
	if r.HasVol {
		ev["volume_ratio"] = round(r.VolRatio, 2)
	}
	if r.HasSmall {
		ev["small_lead_7d"] = round(r.SmallLead, 1)
	}
	if r.HasTVL {
		ev["tvl_change"], ev["tvl_category"] = round(r.TVLChange, 1), r.TVLCategory
	}
	if len(r.Top) > 0 {
		ev["top"] = r.Top
	}
	ev["benchmark"] = BenchLabel(r.Market)
	if floor != "" {
		ev["below_floor"] = floor
	}
	return ev
}
