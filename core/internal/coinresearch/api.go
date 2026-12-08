package coinresearch

import "time"

// The answer of GET /api/coin/{q}/research. Every
// field is always present: empty is null, [] or "".

// Out is the whole read.
type Out struct {
	// AllConditions is one state for every condition on the coin, the
	// note\'s and the longer view\'s together.
	AllConditions ConditionsSum   `json:"conditions"`
	Coin          CoinRef         `json:"coin"`
	State         string          `json:"state"` // ready, partial, gathering, none, dead
	Line          string          `json:"line"`
	BuiltAt       *time.Time      `json:"built_at"`
	NextRefreshAt *time.Time      `json:"next_refresh_at"`
	Sections      map[string]Part `json:"sections"`
	Overview      Overview        `json:"overview"`
	Price         Price           `json:"price"`
	Thesis        Thesis          `json:"thesis"`
	Research      Research        `json:"research"`
	Valuation     Valuation       `json:"valuation"`
	Questions     Questions       `json:"questions"`
	Onchain       Onchain         `json:"onchain"`
	Recent        []Recent        `json:"recent"`
	Record        Record          `json:"record"`
}

// CoinRef names the coin.
type CoinRef struct {
	Mint   string  `json:"mint"`
	Symbol string  `json:"symbol"`
	Name   string  `json:"name"`
	Image  *string `json:"image"`
}

// Part states.
const (
	Ready     = "ready"
	Gathering = "gathering"
	Coming    = "coming"
	Stopped   = "stopped"
	None      = "none"
)

// Part is one section's state.
type Part struct {
	State string     `json:"state"`
	At    *time.Time `json:"at"`
	DueAt *time.Time `json:"due_at"`
	Line  string     `json:"line"`
}

// Figure is one number with its source and time.
type Figure struct {
	Key       string       `json:"key"`
	Label     string       `json:"label"`
	Value     *float64     `json:"value"`
	Display   string       `json:"display"`
	Sub       string       `json:"sub"`
	Level     *string      `json:"level"`
	Source    string       `json:"source"`
	SourceURL *string      `json:"source_url"`
	At        *time.Time   `json:"at"`
	Trend     []TrendPoint `json:"trend"`
}

// TrendPoint is one dated reading.
type TrendPoint struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

// Source is where a statement comes from.
type Source struct {
	Name     string     `json:"name"`
	URL      *string    `json:"url"`
	Kind     string     `json:"kind"` // data, project, news, social, chain
	Opened   bool       `json:"opened"`
	OpenedAt *time.Time `json:"opened_at"`
}

// Link is a page a person can open.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
	Kind  string `json:"kind"`
	From  string `json:"from"`
}

// Overview is section 1.
type Overview struct {
	Profile         Profile    `json:"profile"`
	Categories      []string   `json:"categories"`
	Kind            string     `json:"kind"`
	Figures         []Figure   `json:"figures"`
	ResearchedSince *time.Time `json:"researched_since"`
	Line            string     `json:"line"`
}

// Profile is what the coin is.
type Profile struct {
	Text   string  `json:"text"`
	Source *Source `json:"source"`
}

// Price is section 2.
type Price struct {
	// First is the oldest price in the history Mandate holds.
	First *FirstPrice `json:"first"`
	// The lowest and highest price of the last 365 days, and the price at
	// which a price condition breaks (null: no condition is on the price).
	Low52     *float64                 `json:"low_52w_usd"`
	High52    *float64                 `json:"high_52w_usd"`
	Floor     *PriceFloor              `json:"floor"`
	USD       *float64                 `json:"usd"`
	At        *time.Time               `json:"at"`
	Source    string                   `json:"source"`
	Sources   []string                 `json:"sources"`
	ChangePct map[string]*float64      `json:"change_pct"`
	VsSOLPct  map[string]*float64      `json:"vs_sol_pct"`
	Ranges    []string                 `json:"ranges"`
	Series    map[string][]SeriesPoint `json:"series"`
	Volume    map[string][]SeriesPoint `json:"volume"`
}

// PriceFloor is the price at which a condition on the price breaks.
type PriceFloor struct {
	USD     float64 `json:"usd"`
	Display string  `json:"display"`
	Of      string  `json:"of"`           // "thesis" or "view": whose condition it is
	ID      string  `json:"condition_id"` // the condition's id there
	Line    string  `json:"line"`
}

// FirstPrice is the oldest price on record.
type FirstPrice struct {
	USD float64   `json:"usd"`
	At  time.Time `json:"at"`
}

// SeriesPoint is one point of a chart: t in milliseconds.
type SeriesPoint struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

// Thesis is section 3: the page's one call.
type Thesis struct {
	// State is the stamp: holds, close (a condition is outside its limit) or
	// broken; null before a call exists. Confidence is how sure the call is,
	// 0 to 100.
	State       *string         `json:"state"`
	Confidence  *int            `json:"confidence"`
	Claim       string          `json:"claim"`
	Stance      *string         `json:"stance"`
	Benchmark   string          `json:"benchmark"`
	HorizonDays *int            `json:"horizon_days"`
	WrittenAt   *time.Time      `json:"written_at"`
	Version     *int            `json:"version"`
	Conditions  []Condition     `json:"conditions"`
	NextCheckAt *time.Time      `json:"next_check_at"`
	ForHolders  ForHolders      `json:"for_holders"`
	Changes     []string        `json:"changes"`  // what changed since the last version
	Versions    []ThesisVersion `json:"versions"` // newest first
	Measures    []string        `json:"measures"` // the Figure keys the conditions read
}

// ThesisVersion is one version of the call.
type ThesisVersion struct {
	Version   int        `json:"version"`
	WrittenAt *time.Time `json:"written_at"`
	Claim     string     `json:"claim"`
	State     string     `json:"state"` // current, right, wrong, open
}

// Condition is one thing that would prove the claim wrong.
type Condition struct {
	Weight             string       `json:"weight"`    // must_hold, structural, watch, or ""
	Kind               string       `json:"kind"`      // number or news
	Direction          string       `json:"direction"` // above: must stay above its limit; below; "" for news
	Why                string       `json:"why"`       // what a break would mean
	WhenWritten        *float64     `json:"value_when_written"`
	WhenWrittenDisplay string       `json:"value_when_written_display"`
	GapDisplay         string       `json:"gap_display"` // "25% above its limit"
	Streak             int          `json:"streak"`      // checks in a row outside the limit
	Needed             int          `json:"needed"`      // checks in a row that break it
	Readings           []TrendPoint `json:"readings"`    // each daily check, oldest first

	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Measure string   `json:"measure"`
	Limit   *float64 `json:"limit"`
	// LimitDisplay is the limit as a person reads it, in the same unit as
	// NowDisplay ("70%", "$2.0 million").
	LimitDisplay string     `json:"limit_display"`
	Now          *float64   `json:"now"`
	NowDisplay   string     `json:"now_display"`
	Status       string     `json:"status"` // holds, close, broken, unknown
	CheckedAt    *time.Time `json:"checked_at"`
	BrokenAt     *time.Time `json:"broken_at"`
	// BackAt is the first check back inside the limit after BrokenAt; null
	// while broken or never broken.
	BackAt *time.Time `json:"back_at"`
	Line   string     `json:"line"`
}

// ForHolders is the plain conclusion a holder can act on.
type ForHolders struct {
	Status string   `json:"status"` // steady, look, act
	Line   string   `json:"line"`
	Steps  []string `json:"steps"`
}

// Research is section 4.
type Research struct {
	WrittenAt     *time.Time `json:"written_at"`
	Summary       string     `json:"summary"`
	Analysts      int        `json:"analysts"`
	View          View       `json:"view"`
	Parts         []RPart    `json:"parts"`
	Against       string     `json:"against"`
	Dives         []Dive     `json:"dives"`
	Ways          []Way      `json:"ways"`
	Invalidation  []string   `json:"invalidation"`
	Balance       Balance    `json:"balance"`
	Claims        []Claim    `json:"claims"`
	Risks         []Risk     `json:"risks"`
	OpenQuestions []string   `json:"open_questions"`
	Strength      Strength   `json:"strength"`
	Conclusions   []string   `json:"conclusions"`
}

// View is the longer view behind the call.
type View struct {
	// Chances is how likely each outcome is, from the ways: they add to 100.
	Chances *Chances `json:"chances"`
	// BandPoints is how far from the benchmark still counts as level, in
	// percentage points either way.
	BandPoints *float64 `json:"band_points"`
	Confidence *int     `json:"confidence"` // how sure, 0 to 100
	// Conditions are what would prove the longer view wrong, and
	// ConditionsState is the whole set in one word: holds, close, broken,
	// or unchecked while none has been checked yet.
	Conditions      []Condition `json:"conditions"`
	ConditionsState *string     `json:"conditions_state"`
	NextCheckAt     *time.Time  `json:"next_check_at"`
	Direction       *string     `json:"direction"`
	Benchmark       string      `json:"benchmark"`
	HorizonDays     *int        `json:"horizon_days"`
	Line            string      `json:"line"`
}

// RPart is one researcher's part of the newest deep dive.
type RPart struct {
	Researcher string `json:"researcher"`
	Label      string `json:"label"`
	State      string `json:"state"`
	Summary    string `json:"summary"`
	Claims     int    `json:"claims"`
	Kept       int    `json:"kept"`
}

// Dive is one deep dive.
type Dive struct {
	ID         string     `json:"id"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	State      string     `json:"state"`     // writing, ready, stopped
	Strength   *float64   `json:"strength"`  // evidence strength of the dive's research, 0 to 100
	Direction  *string    `json:"direction"` // ahead, level, behind
}

// Way is bull, base or bear.
type Way struct {
	Name string `json:"name"`
	// Outcome is where this way ends against the benchmark: ahead, level
	// (inside the band) or behind. Draw the bar from it, not from Name.
	Outcome     string   `json:"outcome"`
	Chance      int      `json:"chance"`
	MovePct     *float64 `json:"move_pct"`
	HorizonDays *int     `json:"horizon_days"`
	Line        string   `json:"line"`
	Why         string   `json:"why"`
}

// Balance counts the counted claims: for, against, and about risks (each
// claim in one of the three; for + against + risks = counted).
type Balance struct {
	Supporting       int       `json:"supporting"`
	Contradicting    int       `json:"contradicting"`
	Risks            int       `json:"risks"`
	StrongestFor     *ClaimRef `json:"strongest_for"`
	StrongestAgainst *ClaimRef `json:"strongest_against"`
}

// ClaimRef points at a claim.
type ClaimRef struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Claim is one claim with its source.
type Claim struct {
	// Effect is what the claim does to evidence strength: adds (counted,
	// for the coin), against (counted, against it), takes_off (a claim
	// about a risk: it takes points off whether or not its source was
	// opened) or none.
	Effect     string     `json:"effect"`
	ID         string     `json:"id"`
	Researcher string     `json:"researcher"`
	Text       string     `json:"text"`
	Topic      string     `json:"topic"`
	Supports   bool       `json:"supports"`
	Source     Source     `json:"source"`
	Fact       *string    `json:"fact"`
	Counted    bool       `json:"counted"`
	Basis      string     `json:"basis"` // fact, opened, reported, unopened
	Quote      string     `json:"quote"`
	Challenge  *Challenge `json:"challenge"`
}

// Challenge is the case argued against a claim.
type Challenge struct {
	Text    string `json:"text"`
	Outcome string `json:"outcome"` // held, less_weight, taken_out, unchecked
	Settle  string `json:"settle"`
}

// Risk is one key risk.
type Risk struct {
	// Severity is how well the risk is backed: high (two or more counted
	// claims, or one that Mandate's own on-chain rules also flag), medium
	// (one counted claim), low (no counted claim behind it).
	Severity string   `json:"severity"`
	Text     string   `json:"text"`
	ClaimIDs []string `json:"claim_ids"`
}

// Strength is how strong the evidence is.
type Strength struct {
	Score *float64 `json:"score"`
	// Evidence is the points the claims earned, and Penalty what the risks
	// found took off; Score is Evidence less Penalty, never below 0.
	Evidence float64        `json:"evidence"`
	Penalty  float64        `json:"penalty"`
	RiskRows int            `json:"risk_claims"`
	Of       int            `json:"of"`
	Word     *string        `json:"word"`
	Line     string         `json:"line"`
	Parts    []StrengthPart `json:"parts"`
}

// StrengthPart is one topic's share of the score.
type StrengthPart struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Points float64 `json:"points"`
	Max    float64 `json:"max"`
	Claims int     `json:"claims"`
	Line   string  `json:"line"`
}

// Valuation is section 5.
type Valuation struct {
	Score        *float64   `json:"score"`
	Word         *string    `json:"word"`
	FairValueUSD *float64   `json:"fair_value_usd"`
	LowUSD       *float64   `json:"low_usd"`
	HighUSD      *float64   `json:"high_usd"`
	GapPct       *float64   `json:"gap_pct"`
	Confidence   *string    `json:"confidence"`
	Line         string     `json:"line"`
	Method       []string   `json:"method"`
	ComparedWith []Compared `json:"compared_with"`
	WrittenAt    *time.Time `json:"written_at"`
	// Valued says whether Mandate put a fair value on the coin: only when
	// each case's price rests on a basis computed from the facts. When not,
	// Line says "Mandate can't put a fair value on X yet: ..." and the
	// bases and peers it has are still shown.
	Valued bool `json:"valued"`
	// BasisLine says what the fair value was worked from and against which
	// peers, in one sentence.
	BasisLine string `json:"basis_line,omitempty"`
	// Cases are the bear, base and bull cases' prices, chances and what
	// each price was worked from.
	Cases []ValueCase `json:"cases"`
	// Bases are the multiples Mandate computed from the facts: the coin's
	// own, its peers' median, and the price at the peers' median.
	Bases []ValueBasis `json:"bases"`
	// Peers is the peer set: the CoinGecko category and its largest coins.
	Peers *PeerSet `json:"peers"`
}

// ValueCase is one case's price.
type ValueCase struct {
	Name        string   `json:"name"` // bear, base, bull
	Label       string   `json:"label"`
	Probability *float64 `json:"probability"`
	TargetUSD   *float64 `json:"target_usd"`
	Display     string   `json:"display"`
	Basis       string   `json:"basis"`
}

// ValueBasis is one multiple computed in code from the facts.
type ValueBasis struct {
	Key          string  `json:"key"` // fees, fdv_fees, volume
	Label        string  `json:"label"`
	Multiple     float64 `json:"multiple"`
	PeerMedian   float64 `json:"peer_median"`
	PeersUsed    int     `json:"peers_used"`
	ImpliedUSD   float64 `json:"implied_usd"`
	Display      string  `json:"display"`
	UsedForValue bool    `json:"used"`
}

// PeerSet is the coins a coin is valued against.
type PeerSet struct {
	Category string `json:"category"`
	Line     string `json:"line"`
	Coins    []Peer `json:"coins"`
}

// Peer is one coin of the peer set, with its multiples.
type Peer struct {
	Symbol         string   `json:"symbol"`
	Name           string   `json:"name"`
	MarketCapUSD   *float64 `json:"market_cap_usd"`
	Fees30dUSD     *float64 `json:"fees_30d_usd"`
	Volume24hUSD   *float64 `json:"volume_24h_usd"`
	FeesMultiple   *float64 `json:"fees_multiple"`
	VolumeMultiple *float64 `json:"volume_multiple"`
}

// Compared is one coin the valuation was set against.
type Compared struct {
	Name    string   `json:"name"`
	Symbol  string   `json:"symbol"`
	Figure  string   `json:"figure"`
	Value   *float64 `json:"value"`
	Display string   `json:"display"`
	Source  Source   `json:"source"`
}

// Questions is section 6.
type Questions struct {
	Open         bool     `json:"open"`
	FreshReading bool     `json:"fresh_reading"`
	PerDay       int      `json:"per_day"`
	Suggested    []string `json:"suggested"`
}

// Onchain is section 7.
type Onchain struct {
	Figures   []Figure  `json:"figures"`
	Contract  Contract  `json:"contract"`
	Holders   HoldersOf `json:"holders"`
	Pools     []PoolOut `json:"pools"`
	PoolsLine string    `json:"pools_line"`
	Origin    Origin    `json:"origin"`
	Tags      []string  `json:"tags"`
	Checks    []Check   `json:"checks"`
}

// Contract is the coin's own account on Solana.
type Contract struct {
	Mint            string     `json:"mint"`
	Program         *string    `json:"program"`
	Decimals        *int       `json:"decimals"`
	Supply          *float64   `json:"supply"`
	MintAuthority   Authority  `json:"mint_authority"`
	FreezeAuthority Authority  `json:"freeze_authority"`
	Extensions      []string   `json:"extensions"`
	At              *time.Time `json:"at"`
}

// Authority is whether someone can still make more of the coin or freeze it.
type Authority struct {
	Open    *bool   `json:"open"`
	Address *string `json:"address"`
	Line    string  `json:"line"`
}

// HoldersOf is who holds the coin.
type HoldersOf struct {
	Count      *int64       `json:"count"`
	Top10Share *float64     `json:"top10_share"`
	Top        []TopHolder  `json:"top"`
	Trend      []TrendPoint `json:"trend"`
	Line       string       `json:"line"`
}

// TopHolder is one of the largest wallets.
type TopHolder struct {
	Rank    int     `json:"rank"`
	Address string  `json:"address"`
	Share   float64 `json:"share"`
	Label   string  `json:"label"`
}

// PoolOut is one trading pool.
type PoolOut struct {
	Dex          string   `json:"dex"`
	Pair         string   `json:"pair"`
	Address      string   `json:"address"`
	URL          string   `json:"url"`
	MoneyUSD     *float64 `json:"money_usd"`
	Volume24hUSD *float64 `json:"volume_24h_usd"`
	Share        *float64 `json:"share"`
	OpenedAt     *string  `json:"opened_at"`
}

// Origin is where the coin came from.
type Origin struct {
	Launchpad    *string  `json:"launchpad"`
	CreatedAt    *string  `json:"created_at"`
	Creator      *string  `json:"creator"`
	CreatorShare *float64 `json:"creator_share"`
	Line         string   `json:"line"`
}

// Check is one of Mandate's rules with its numbers.
type Check struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Level string `json:"level"` // ok, look, risk, unknown
	Value string `json:"value"`
	Limit string `json:"limit"`
	Line  string `json:"line"`
}

// Recent is one thing that happened.
type Recent struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"` // news, research, condition, fact, social
	Text   string    `json:"text"`
	Source *Source   `json:"source"`
}

// Record is section 9.
type Record struct {
	History    []HistoryRow `json:"history"`
	PastCalls  []PastCall   `json:"past_calls"`
	Gaps       []Gap        `json:"gaps"`
	Sources    []SourceSum  `json:"sources"`
	FindIt     []Link       `json:"find_it"`
	Project    []Link       `json:"project"`
	Social     []Figure     `json:"social"`
	NewsReadAt *time.Time   `json:"news_read_at"`
}

// HistoryRow is one time the research or the call was written or changed.
type HistoryRow struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

// PastCall is one earlier call on the coin.
type PastCall struct {
	WrittenAt   time.Time  `json:"written_at"`
	Line        string     `json:"line"`
	Benchmark   string     `json:"benchmark"`
	HorizonDays int        `json:"horizon_days"`
	CheckedAt   *time.Time `json:"checked_at"`
	Outcome     string     `json:"outcome"` // right, wrong, open
	ResultLine  string     `json:"result_line"`
}

// SourceSum counts what Mandate read from one source.
type SourceSum struct {
	Name   string     `json:"name"`
	Kind   string     `json:"kind"`
	Count  int        `json:"count"`
	Opened int        `json:"opened"`
	LastAt *time.Time `json:"last_at"`
}

// empty returns an answer with every list present.
func empty() Out {
	return Out{
		Sections: map[string]Part{},
		Overview: Overview{Categories: []string{}, Figures: []Figure{}},
		Price: Price{Sources: []string{}, ChangePct: map[string]*float64{"24h": nil, "7d": nil, "30d": nil, "90d": nil}, VsSOLPct: map[string]*float64{"7d": nil, "30d": nil},
			Ranges: []string{}, Series: map[string][]SeriesPoint{}, Volume: map[string][]SeriesPoint{}},
		Thesis: Thesis{Conditions: []Condition{}, Changes: []string{}, Versions: []ThesisVersion{}, Measures: []string{}, ForHolders: ForHolders{Status: "steady", Steps: []string{}}},
		Research: Research{View: View{Conditions: []Condition{}}, Parts: []RPart{}, Dives: []Dive{}, Ways: []Way{}, Invalidation: []string{}, Claims: []Claim{}, Risks: []Risk{},
			OpenQuestions: []string{}, Strength: Strength{Of: 100, Parts: []StrengthPart{}}, Conclusions: []string{}},
		Valuation: Valuation{Method: []string{}, ComparedWith: []Compared{}},
		Questions: Questions{Suggested: []string{}},
		Onchain: Onchain{Figures: []Figure{}, Contract: Contract{Extensions: []string{}}, Holders: HoldersOf{Top: []TopHolder{}, Trend: []TrendPoint{}},
			Pools: []PoolOut{}, Tags: []string{}, Checks: []Check{}},
		Recent: []Recent{},
		Record: Record{History: []HistoryRow{}, PastCalls: []PastCall{}, Gaps: []Gap{}, Sources: []SourceSum{}, FindIt: []Link{}, Project: []Link{}, Social: []Figure{}},
	}
}

// ConditionsSum counts every condition on a coin and gives them one state:
// broken when any is broken, close when any is near its limit, holds when
// all that were checked hold, unchecked when none was checked, none when
// there are no conditions.
type ConditionsSum struct {
	State      string `json:"state"`
	Total      int    `json:"total"`
	Holding    int    `json:"holding"`
	Close      int    `json:"close"`
	Broken     int    `json:"broken"`
	NotChecked int    `json:"not_checked"`
	Line       string `json:"line"`
}

// Chances is how likely the coin is to end ahead of, level with or behind
// its benchmark.
type Chances struct {
	Ahead  int `json:"ahead"`
	Level  int `json:"level"`
	Behind int `json:"behind"`
}
