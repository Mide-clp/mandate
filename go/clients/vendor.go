package clients

// Vendor gating for the apps that share the platform's vendor plans.
//
// Apps on one machine use the same keys and the same IP.
// Thus they share the limit of each vendor plan.
// platform.vendor_shares holds the split as weights for each (vendor, app).
// The rate of an app is the plan rate times its weight, divided by the sum of the weights.
// Each app applies its own part in its own process, so together they stay below the plan limit.
//
// The Gate meters each call: one Usage for each attempt that reached the vendor.
// It also counts the call in the daily and monthly credit totals of the app. These totals can have a cap.
// Client.Do and its per-host limiters do not use this transport.
// The gated transport serves the desk and each caller that NewVendors builds.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Apps that can hold a share (the check constraint on platform.vendor_shares).
const (
	AppResearch = "research"
	AppMeme     = "meme"
)

// Vendor names, as platform.vendor_usage and the snapshot sources record them.
const (
	VendorJupiter       = "jupiter"
	VendorHelius        = "helius"
	VendorGeckoTerminal = "geckoterminal"
	VendorDexScreener   = "dexscreener"
	VendorSolanaTracker = "solanatracker"
	VendorPumpPortal    = "pumpportal"
)

// ErrQuota tells that a call would take the app past its daily or monthly credit cap.
// The client returns it and does not call the vendor.
var ErrQuota = errors.New("vendor quota reached")

// ErrNoShare tells that the app has no share of a vendor with a rate limit.
// The weight in platform.vendor_shares is zero.
// The client returns it and does not call the vendor.
var ErrNoShare = errors.New("app has no share of this vendor")

// StatusError is a vendor reply with a status that the caller must handle.
// The status is a 4xx other than 429, or the last 429 or 5xx after the retries.
// Body is short and has no secrets.
type StatusError struct {
	Vendor   string
	Endpoint string
	Status   int
	Body     string
}

func (e *StatusError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("%s %s: status %d", e.Vendor, e.Endpoint, e.Status)
	}
	return fmt.Sprintf("%s %s: status %d: %s", e.Vendor, e.Endpoint, e.Status, e.Body)
}

// Bucket is one rate limit of a vendor plan, for all apps together.
type Bucket struct {
	Vendor    string
	Name      string  // the bucket key: vendor or vendor.sub
	PerSecond float64 // the plan limit for this bucket, for all apps together
	Burst     int
	Tries     int // attempts for each call, including the first
}

// Buckets are the rate limits of each vendor.
// PerSecond is the value without a key, or the default.
// For vendors with a key, the plan in VendorOptions.Plans replaces it (PlanRates).
// GeckoTerminal without a key allows 10 a minute for each IP.
// This is the swagger value. The FAQ says 30, but the plan uses 10.
// DexScreener allows 60 a minute on profiles and boosts, and 300 on tokens and pairs (its OpenAPI file).
// Jupiter and GeckoTerminal try again one time in the slot.
var Buckets = map[string]Bucket{
	"jupiter":           {Vendor: VendorJupiter, Name: "jupiter", PerSecond: 1, Burst: 1, Tries: 2},
	"helius.rpc":        {Vendor: VendorHelius, Name: "helius.rpc", PerSecond: 10, Burst: 2, Tries: 3},
	"helius.das":        {Vendor: VendorHelius, Name: "helius.das", PerSecond: 2, Burst: 1, Tries: 3},
	"geckoterminal":     {Vendor: VendorGeckoTerminal, Name: "geckoterminal", PerSecond: 10.0 / 60, Burst: 1, Tries: 2},
	"dexscreener.slow":  {Vendor: VendorDexScreener, Name: "dexscreener.slow", PerSecond: 60.0 / 60, Burst: 2, Tries: 3},
	"dexscreener.fast":  {Vendor: VendorDexScreener, Name: "dexscreener.fast", PerSecond: 300.0 / 60, Burst: 2, Tries: 3},
	"solanatracker":     {Vendor: VendorSolanaTracker, Name: "solanatracker", PerSecond: 3, Burst: 1, Tries: 2},
	"helius.stream":     {Vendor: VendorHelius, Name: "helius.stream"},
	"pumpportal.stream": {Vendor: VendorPumpPortal, Name: "pumpportal.stream"},
}

// PlanRates are the rates of the vendors with keys, for each plan and bucket.
// The unit is requests a second, for all apps together.
// Jupiter counts for each organisation in a sliding window.
// Solana Tracker gives no rate above Free. Thus its 3 a second is the limit on all plans.
var PlanRates = map[string]map[string]map[string]float64{
	VendorJupiter: {
		"free":      {"jupiter": 1},
		"developer": {"jupiter": 10},
		"launch":    {"jupiter": 50},
		"pro":       {"jupiter": 150},
	},
	VendorHelius: {
		"free":      {"helius.rpc": 10, "helius.das": 2},
		"developer": {"helius.rpc": 50, "helius.das": 10},
	},
	VendorSolanaTracker: {
		"free": {"solanatracker": 3}, "advanced": {"solanatracker": 3}, "pro": {"solanatracker": 3}, "premium": {"solanatracker": 3},
	},
}

// PlanMonthlyCaps are the monthly quotas that a vendor enforces with 429 and no extra credits.
// Only Solana Tracker works this way (requests a month).
// Helius bills extra use. Jupiter's credits are much more than the plan uses.
// Thus neither has a cap from the plan.
var PlanMonthlyCaps = map[string]map[string]float64{
	VendorSolanaTracker: {"free": 2_500, "advanced": 200_000, "pro": 1_000_000, "premium": 10_000_000},
}

// DefaultPlans are the plans to use when VendorOptions.Plans does not name a plan.
// They are the plans of the keys at the last live check.
// Jupiter gave a window of 10 per 10 seconds. Helius refused transactionSubscribe on the free plan.
// A full desk needs Jupiter and Helius Developer and Solana Tracker Advanced.
// After you buy them, name them in Plans (the desk's meme.vendor_plans).
var DefaultPlans = map[string]string{
	VendorJupiter:       "free",
	VendorHelius:        "free",
	VendorSolanaTracker: "free",
}

// DefaultShares are the weights for a vendor with no platform.vendor_shares row.
// Jupiter is 7 to 3. The desk bootstrap writes only this row.
// The other weights make sure that the planned load of the desk fits its part:
//   - GeckoTerminal: 6 of 10 a minute, for 5.7 planned.
//   - DexScreener: half of each bucket, for approximately 6 a minute planned.
//   - Helius: 8 of 10, because the desk uses it most.
//   - Solana Tracker: only the desk.
var DefaultShares = map[string]map[string]float64{
	VendorJupiter:       {AppMeme: 7, AppResearch: 3},
	VendorHelius:        {AppMeme: 8, AppResearch: 2},
	VendorGeckoTerminal: {AppMeme: 6, AppResearch: 4},
	VendorDexScreener:   {AppMeme: 5, AppResearch: 5},
	VendorSolanaTracker: {AppMeme: 1},
}

// ShareOf returns the fraction of the vendor limits for app.
// The fraction is its weight divided by the sum of the weights.
// The weights come from rows (platform.vendor_shares) if rows has the vendor.
// Otherwise they come from DefaultShares.
// A vendor with no weights is not split (1).
func ShareOf(vendor, app string, rows map[string]map[string]float64) float64 {
	w, ok := rows[vendor]
	if !ok {
		w, ok = DefaultShares[vendor]
	}
	if !ok || len(w) == 0 {
		return 1
	}
	sum := 0.0
	for _, x := range w {
		if x > 0 {
			sum += x
		}
	}
	if sum <= 0 || w[app] <= 0 {
		return 0
	}
	return w[app] / sum
}

// Usage is one metered vendor call. For a stream, it is one minute of the stream.
type Usage struct {
	At       time.Time
	Vendor   string
	Endpoint string
	Status   string // ok, http_<code>, error
	Units    int    // requests, or bytes for a stream
	Credits  float64
	Latency  time.Duration
}

// Meter gets each Usage. It must not block.
type Meter interface {
	Record(ctx context.Context, u Usage)
}

// MeterFunc changes a function into a Meter.
type MeterFunc func(ctx context.Context, u Usage)

func (f MeterFunc) Record(ctx context.Context, u Usage) { f(ctx, u) }

type nopMeter struct{}

func (nopMeter) Record(context.Context, Usage) {}

// Execer is the part of a pgx pool or connection that PGMeter uses.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

const recordUsageSQL = `select platform.record_vendor_usage($1, $2, $3, $4, $5, $6)`

// PGMeter writes each Usage through platform.record_vendor_usage.
// That function gets the app name from the role of the session.
// Record never blocks a vendor call. It puts the row in a queue.
// When the queue is full, it drops the row and counts the drop.
type PGMeter struct {
	db      Execer
	ch      chan Usage
	dropped atomic.Int64
	failed  atomic.Int64
	written atomic.Int64
}

// NewPGMeter makes a meter with a queue of buffer rows. When buffer is 0, the queue has 4096 rows.
// Run must be active, or no rows are written.
func NewPGMeter(db Execer, buffer int) *PGMeter {
	if buffer <= 0 {
		buffer = 4096
	}
	return &PGMeter{db: db, ch: make(chan Usage, buffer)}
}

func (m *PGMeter) Record(_ context.Context, u Usage) {
	select {
	case m.ch <- u:
	default:
		m.dropped.Add(1)
	}
}

// Run writes the rows in the queue until ctx ends.
// Then it writes the remaining rows for up to 5 seconds.
func (m *PGMeter) Run(ctx context.Context) {
	for {
		select {
		case u := <-m.ch:
			m.write(ctx, u)
		case <-ctx.Done():
			flush, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			for {
				select {
				case u := <-m.ch:
					m.write(flush, u)
				default:
					return
				}
			}
		}
	}
}

func (m *PGMeter) write(ctx context.Context, u Usage) {
	var credits any
	if u.Credits != 0 {
		credits = u.Credits
	}
	var latency any
	if u.Latency > 0 {
		latency = int(u.Latency / time.Millisecond)
	}
	if _, err := m.db.Exec(ctx, recordUsageSQL, u.Vendor, u.Endpoint, u.Status, u.Units, credits, latency); err != nil {
		m.failed.Add(1)
		return
	}
	m.written.Add(1)
}

// Stats are the counters of the meter.
// They count rows written, rows failed (a database error) and rows dropped (a full queue).
func (m *PGMeter) Stats() (written, failed, dropped int64) {
	return m.written.Load(), m.failed.Load(), m.dropped.Load()
}

// QuotaUsage is a snapshot of the counted use of one vendor by this app.
type QuotaUsage struct {
	Vendor       string
	Day          string // UTC date
	Month        string // UTC yyyy-mm
	DayUnits     int64
	MonthUnits   int64
	DayCredits   float64
	MonthCredits float64
	DailyCap     float64 // 0 means none
	MonthlyCap   float64
}

// Quota counts the units and credits of one vendor for this app, for each UTC day and month.
// It starts at zero in each process.
// Seed loads the use that the platform already recorded today and this month.
type Quota struct {
	mu           sync.Mutex
	vendor       string
	now          func() time.Time
	day, month   string
	dayUnits     int64
	monthUnits   int64
	dayCredits   float64
	monthCredits float64
	dailyCap     float64
	monthlyCap   float64
}

func newQuota(vendor string, now func() time.Time, daily, monthly float64) *Quota {
	if now == nil {
		now = time.Now
	}
	return &Quota{vendor: vendor, now: now, dailyCap: daily, monthlyCap: monthly}
}

func (q *Quota) roll() {
	t := q.now().UTC()
	d, m := t.Format("2006-01-02"), t.Format("2006-01")
	if m != q.month {
		q.month, q.monthUnits, q.monthCredits = m, 0, 0
	}
	if d != q.day {
		q.day, q.dayUnits, q.dayCredits = d, 0, 0
	}
}

// reserve takes credits before a call, or it refuses with ErrQuota.
func (q *Quota) reserve(credits float64) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.roll()
	if q.dailyCap > 0 && q.dayCredits+credits > q.dailyCap {
		return fmt.Errorf("%w: %s daily %.0f of %.0f", ErrQuota, q.vendor, q.dayCredits, q.dailyCap)
	}
	if q.monthlyCap > 0 && q.monthCredits+credits > q.monthlyCap {
		return fmt.Errorf("%w: %s monthly %.0f of %.0f", ErrQuota, q.vendor, q.monthCredits, q.monthlyCap)
	}
	q.dayCredits += credits
	q.monthCredits += credits
	return nil
}

// release returns the reserved credits that a call did not use.
func (q *Quota) release(credits float64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.roll()
	q.dayCredits -= credits
	q.monthCredits -= credits
	if q.dayCredits < 0 {
		q.dayCredits = 0
	}
	if q.monthCredits < 0 {
		q.monthCredits = 0
	}
}

// add counts units and credits that are already used, for example the bytes of a stream.
func (q *Quota) add(units int64, credits float64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.roll()
	q.dayUnits += units
	q.monthUnits += units
	q.dayCredits += credits
	q.monthCredits += credits
}

// Seed sets the totals already used today and this month.
// The values come from platform.my_vendor_usage at start.
// Thus the caps stay correct after a restart.
func (q *Quota) Seed(dayUnits, monthUnits int64, dayCredits, monthCredits float64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.roll()
	q.dayUnits, q.monthUnits = dayUnits, monthUnits
	q.dayCredits, q.monthCredits = dayCredits, monthCredits
}

// SetCaps changes the caps when the budget in the settings changes. 0 removes a cap.
func (q *Quota) SetCaps(daily, monthly float64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.dailyCap, q.monthlyCap = daily, monthly
}

// Usage returns the current snapshot.
func (q *Quota) Usage() QuotaUsage {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.roll()
	return QuotaUsage{Vendor: q.vendor, Day: q.day, Month: q.month, DayUnits: q.dayUnits, MonthUnits: q.monthUnits,
		DayCredits: q.dayCredits, MonthCredits: q.monthCredits, DailyCap: q.dailyCap, MonthlyCap: q.monthlyCap}
}

// Gate is one bucket of one vendor for this app.
// It has a limiter (the plan rate times the share of the app).
// It has the quota of the vendor, which all buckets of the vendor share.
// It also has the meter.
type Gate struct {
	Bucket  Bucket
	App     string
	Rate    float64 // requests a second for this app in this bucket
	lim     *limiter
	quota   *Quota
	meter   Meter
	now     func() time.Time
	noShare bool
}

func (g *Gate) wait(ctx context.Context) error { return g.lim.Wait(ctx) }

func (g *Gate) record(ctx context.Context, endpoint, status string, units int, credits float64, latency time.Duration) {
	g.meter.Record(ctx, Usage{At: g.now().UTC(), Vendor: g.Bucket.Vendor, Endpoint: endpoint, Status: status,
		Units: units, Credits: credits, Latency: latency})
}

// Quota returns the counter of the vendor for this gate.
func (g *Gate) Quota() *Quota { return g.quota }

// VendorKeys are the credentials of the keyed vendors.
type VendorKeys struct {
	Jupiter       string
	Helius        string
	SolanaTracker string
}

// VendorKeysFromEnv reads each key from <NAME>_FILE, then <NAME>.
func VendorKeysFromEnv() VendorKeys {
	return VendorKeys{Jupiter: JupiterKeyFromEnv(), Helius: secret("HELIUS_API_KEY"), SolanaTracker: SolanaTrackerKeyFromEnv()}
}

// Caps are the credit caps of one vendor for this app. 0 means no cap.
type Caps struct {
	Daily   float64
	Monthly float64
}

// VendorOptions configure NewVendors.
type VendorOptions struct {
	App    string                        // AppMeme or AppResearch (required)
	Meter  Meter                         // nil means no metering
	Shares map[string]map[string]float64 // platform.vendor_shares rows; nil uses DefaultShares
	Plans  map[string]string             // vendor to plan (PlanRates keys); absent uses DefaultPlans
	// Caps are the credit caps of this app for each vendor.
	// A missing vendor gets the monthly quota of its plan times the share of this app.
	// It gets no daily cap.
	Caps map[string]Caps
	HTTP *http.Client // nil uses a 20 second timeout client
	Now  func() time.Time
	// Bases replace the vendor root URLs in tests.
	// The keys are jupiter, helius, geckoterminal, dexscreener and solanatracker.
	Bases  map[string]string
	NoWait bool // tests: limiters never wait, and retries do not sleep
	// UserAgent replaces the package UserAgent for these clients. "" uses the package value.
	UserAgent string
}

// Vendors are the gated clients of one app.
type Vendors struct {
	App           string
	Jupiter       *Jupiter
	DexScreener   *DexScreener
	Gecko         *GeckoTerminal
	SolanaTracker *SolanaTracker
	HeliusRPC     *HeliusRPC
	HeliusDAS     *HeliusDAS

	opts   VendorOptions
	keys   VendorKeys
	gates  map[string]*Gate
	quotas map[string]*Quota
	tr     *vendorHTTP
}

// NewVendors builds the gated clients for app.
func NewVendors(keys VendorKeys, o VendorOptions) (*Vendors, error) {
	if o.App != AppMeme && o.App != AppResearch {
		return nil, fmt.Errorf("vendors: unknown app %q", o.App)
	}
	if o.Meter == nil {
		o.Meter = nopMeter{}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{Timeout: 20 * time.Second}
	}
	v := &Vendors{App: o.App, opts: o, keys: keys, gates: map[string]*Gate{}, quotas: map[string]*Quota{}}
	for name, b := range Buckets {
		share := ShareOf(b.Vendor, o.App, o.Shares)
		plan := o.Plans[b.Vendor]
		if plan == "" {
			plan = DefaultPlans[b.Vendor]
		}
		if _, known := PlanRates[b.Vendor]; known && plan != "" {
			if _, ok := PlanRates[b.Vendor][plan]; !ok {
				return nil, fmt.Errorf("vendors: unknown %s plan %q", b.Vendor, plan)
			}
		}
		q, ok := v.quotas[b.Vendor]
		if !ok {
			caps, has := o.Caps[b.Vendor]
			if !has {
				caps = Caps{Monthly: PlanMonthlyCaps[b.Vendor][plan] * share}
			}
			q = newQuota(b.Vendor, o.Now, caps.Daily, caps.Monthly)
			v.quotas[b.Vendor] = q
		}
		perSecond := b.PerSecond
		if r, ok := PlanRates[b.Vendor][plan][name]; ok {
			perSecond = r
		}
		b.PerSecond = perSecond
		rate := perSecond * share
		interval := time.Duration(0)
		if rate > 0 && !o.NoWait {
			interval = time.Duration(float64(time.Second) / rate)
		}
		burst := b.Burst
		if burst < 1 {
			burst = 1
		}
		v.gates[name] = &Gate{Bucket: b, App: o.App, Rate: rate, lim: newLimiter(interval, burst), quota: q, meter: o.Meter, now: o.Now,
			noShare: perSecond > 0 && rate <= 0}
	}
	v.tr = &vendorHTTP{http: o.HTTP, noWait: o.NoWait, ua: o.UserAgent}
	base := func(k, def string) string {
		if b := o.Bases[k]; b != "" {
			return strings.TrimRight(b, "/")
		}
		return def
	}
	vx := func(bucket string) *vendorCaller { return &vendorCaller{t: v.tr, g: v.gates[bucket]} }
	v.Jupiter = &Jupiter{http: o.HTTP, base: base("jupiter", JupiterBase), key: keys.Jupiter, limiter: v.gates["jupiter"].lim,
		gate: v.gates["jupiter"], noSleep: o.NoWait, ua: o.UserAgent}
	v.DexScreener = &DexScreener{base: base("dexscreener", ""), slow: vx("dexscreener.slow"), fast: vx("dexscreener.fast")}
	v.Gecko = &GeckoTerminal{base: base("geckoterminal", ""), vx: vx("geckoterminal")}
	v.SolanaTracker = &SolanaTracker{base: base("solanatracker", SolanaTrackerBase), key: keys.SolanaTracker, vx: vx("solanatracker")}
	heliusURL := base("helius", HeliusRPCBase)
	if keys.Helius != "" {
		heliusURL += "/?api-key=" + url.QueryEscape(keys.Helius)
	}
	v.HeliusRPC = &HeliusRPC{url: heliusURL, vx: vx("helius.rpc"), hist: vx("helius.das")}
	v.HeliusDAS = &HeliusDAS{url: heliusURL, vx: vx("helius.das")}
	return v, nil
}

// Gate returns the gate of a bucket (a Buckets key), or nil.
func (v *Vendors) Gate(bucket string) *Gate { return v.gates[bucket] }

// Quota returns the counter of a vendor, or nil.
func (v *Vendors) Quota(vendor string) *Quota { return v.quotas[vendor] }

// Quotas returns the current use of all vendors, for the feeds view.
func (v *Vendors) Quotas() []QuotaUsage {
	out := make([]QuotaUsage, 0, len(v.quotas))
	for _, name := range []string{VendorJupiter, VendorHelius, VendorGeckoTerminal, VendorDexScreener, VendorSolanaTracker, VendorPumpPortal} {
		if q, ok := v.quotas[name]; ok {
			out = append(out, q.Usage())
		}
	}
	return out
}

// vendorHTTP is the gated transport.
// It has no memo and no snapshot store, because the desk keeps its own rows.
// It tries again with exponential backoff and Retry-After.
// Its errors name only the host.
type vendorHTTP struct {
	http   *http.Client
	noWait bool
	ua     string // VendorOptions.UserAgent; "" uses the package UserAgent
}

type vendorCaller struct {
	t *vendorHTTP
	g *Gate
}

const maxVendorBody = 32 << 20

// backoff is the wait before attempt n+1. n starts at 0.
// The wait starts at 500 ms and doubles, with up to 20 percent jitter.
// The limit is 30 s. A Retry-After of 30 s or less has priority.
func backoff(n int, retryAfter string, now time.Time) time.Duration {
	if d, ok := parseRetryAfter(retryAfter, now); ok {
		return d
	}
	d := 500 * time.Millisecond << n
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d + time.Duration(rand.Int64N(int64(d)/5+1))
}

func parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(v); err == nil {
		if secs >= 0 && secs <= 30 {
			return time.Duration(secs) * time.Second, true
		}
		return 0, false
	}
	if t, err := http.ParseTime(v); err == nil {
		d := t.Sub(now)
		if d < 0 {
			d = 0
		}
		if d <= 30*time.Second {
			return d, true
		}
	}
	return 0, false
}

func statusLabel(code int) string {
	if code >= 200 && code < 300 {
		return "ok"
	}
	return "http_" + strconv.Itoa(code)
}

// do runs one gated call.
// It reserves credits before the first attempt and releases them if no attempt succeeds.
// A 2xx returns the body.
// A different final status returns a *StatusError (with the body) or a transport error.
func (vc *vendorCaller) do(ctx context.Context, endpoint string, credits float64, method, u string, headers map[string]string, body []byte) (*Resp, error) {
	return vc.doChecked(ctx, endpoint, credits, method, u, headers, body, nil)
}

// doChecked is do, but it runs check on a 2xx body before it meters the call.
// It meters a JSON-RPC error in a 200 as rpc_error and counts its credits, because the vendor can bill it.
// It returns the error and does not try again.
func (vc *vendorCaller) doChecked(ctx context.Context, endpoint string, credits float64, method, u string, headers map[string]string, body []byte,
	check func([]byte) error) (*Resp, error) {
	g := vc.g
	if g.noShare {
		return nil, fmt.Errorf("%w: %s for %s", ErrNoShare, g.Bucket.Vendor, g.App)
	}
	if err := g.quota.reserve(credits); err != nil {
		return nil, err
	}
	tries := g.Bucket.Tries
	if tries < 1 {
		tries = 1
	}
	if once, _ := ctx.Value(onceKey{}).(bool); once {
		tries = 1
	}
	var last error
	for attempt := 0; attempt < tries; attempt++ {
		if err := g.wait(ctx); err != nil {
			g.quota.release(credits)
			return nil, err
		}
		var reader io.Reader
		if body != nil {
			reader = strings.NewReader(string(body))
		}
		req, err := http.NewRequestWithContext(ctx, method, u, reader)
		if err != nil {
			g.quota.release(credits)
			return nil, safeErr(u, err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", userAgentOr(vc.t.ua))
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		start := time.Now()
		resp, err := vc.t.http.Do(req)
		if err != nil {
			last = safeErr(u, err)
			g.record(ctx, endpoint, "error", 1, 0, time.Since(start))
			if ctx.Err() != nil || attempt+1 >= tries {
				break
			}
			if err := vc.sleep(ctx, backoff(attempt, "", time.Now())); err != nil {
				break
			}
			continue
		}
		b, rerr := io.ReadAll(io.LimitReader(resp.Body, maxVendorBody))
		resp.Body.Close()
		latency := time.Since(start)
		if rerr != nil {
			last = safeErr(u, rerr)
			g.record(ctx, endpoint, "error", 1, 0, latency)
			if attempt+1 >= tries {
				break
			}
			if err := vc.sleep(ctx, backoff(attempt, "", time.Now())); err != nil {
				break
			}
			continue
		}
		code := resp.StatusCode
		if code >= 200 && code < 300 {
			g.quota.add(1, 0)
			sum := sha256.Sum256(b)
			r := &Resp{URL: SafeURL(u), Status: code, Body: b, Hash: hex.EncodeToString(sum[:]), FetchedAt: time.Now().UTC()}
			if check != nil {
				if cerr := check(b); cerr != nil {
					g.record(ctx, endpoint, "rpc_error", 1, credits, latency)
					return r, cerr
				}
			}
			g.record(ctx, endpoint, "ok", 1, credits, latency)
			return r, nil
		}
		g.quota.add(1, 0)
		g.record(ctx, endpoint, statusLabel(code), 1, 0, latency)
		last = &StatusError{Vendor: g.Bucket.Vendor, Endpoint: endpoint, Status: code, Body: RedactText(trim(b))}
		if code != 429 && code < 500 {
			break
		}
		if attempt+1 >= tries {
			break
		}
		if err := vc.sleep(ctx, backoff(attempt, resp.Header.Get("Retry-After"), time.Now())); err != nil {
			break
		}
	}
	g.quota.release(credits)
	if last == nil {
		last = fmt.Errorf("%s %s: request failed", g.Bucket.Vendor, endpoint)
	}
	return nil, last
}

func (vc *vendorCaller) sleep(ctx context.Context, d time.Duration) error {
	if vc.t.noWait {
		d = 0
	}
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// getJSONVia reads u through the gated caller when vx is set (a client from NewVendors).
// Otherwise it reads u through the default Client.
func getJSONVia(ctx context.Context, c *Client, vx *vendorCaller, endpoint string, credits float64, u string, headers map[string]string, out any) (*Resp, error) {
	if vx == nil {
		if c == nil {
			return nil, errors.New("client not configured")
		}
		return c.GetJSON(ctx, u, headers, out)
	}
	r, err := vx.do(ctx, endpoint, credits, http.MethodGet, u, headers, nil)
	if err != nil {
		return r, err
	}
	if out != nil {
		if err := json.Unmarshal(r.Body, out); err != nil {
			return r, fmt.Errorf("decode %s %s: %w", vx.g.Bucket.Vendor, endpoint, err)
		}
	}
	return r, nil
}

// postJSONVia is getJSONVia for a POST with a JSON body.
func postJSONVia(ctx context.Context, vx *vendorCaller, endpoint string, credits float64, u string, headers map[string]string, in, out any) (*Resp, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	r, err := vx.do(ctx, endpoint, credits, http.MethodPost, u, headers, b)
	if err != nil {
		return r, err
	}
	if out != nil {
		if err := json.Unmarshal(r.Body, out); err != nil {
			return r, fmt.Errorf("decode %s %s: %w", vx.g.Bucket.Vendor, endpoint, err)
		}
	}
	return r, nil
}
