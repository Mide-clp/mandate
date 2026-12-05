package retro

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// memStore is the in-memory Store the tests drive instead of Postgres. It
// mirrors the SQL semantics that matter: unique snapshot per subject and
// day, latest check per evidence, one outcome per report and horizon.
type memStore struct {
	mu        sync.Mutex
	subjects  []Subject
	snapshots map[string]map[time.Time]MarketSnapshot
	sources   []Source
	checks    []SourceCheck
	reports   []Report
	evidence  map[string][]int64 // report id -> evidence ids
	outcomes  map[string]map[int]Outcome
	snapshotE error
	// stored daily closes by subject id, and by benchmark symbol
	stored      map[string]Series
	storedBench map[string]Series
}

func newMemStore() *memStore {
	return &memStore{
		snapshots: map[string]map[time.Time]MarketSnapshot{},
		evidence:  map[string][]int64{},
		outcomes:  map[string]map[int]Outcome{},
	}
}

func (m *memStore) ActiveSubjects(ctx context.Context) ([]Subject, error) {
	var out []Subject
	for _, s := range m.subjects {
		for _, st := range ActiveStatuses {
			if s.Status == st {
				out = append(out, s)
				break
			}
		}
	}
	return out, nil
}

func (m *memStore) SnapshottedOn(ctx context.Context, day time.Time) (map[string]bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]bool{}
	for id, days := range m.snapshots {
		if _, ok := days[dayOf(day)]; ok {
			out[id] = true
		}
	}
	return out, nil
}

func (m *memStore) InsertSnapshot(ctx context.Context, s MarketSnapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.snapshotE != nil {
		return m.snapshotE
	}
	days := m.snapshots[s.SubjectID]
	if days == nil {
		days = map[time.Time]MarketSnapshot{}
		m.snapshots[s.SubjectID] = days
	}
	if _, exists := days[dayOf(s.Day)]; exists {
		return nil
	}
	s.Day = dayOf(s.Day)
	days[s.Day] = s
	return nil
}

func (m *memStore) Snapshots(ctx context.Context, subjectID string, from, to time.Time) ([]MarketSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []MarketSnapshot
	for d, s := range m.snapshots[subjectID] {
		if !d.Before(dayOf(from)) && !d.After(dayOf(to)) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day.Before(out[j].Day) })
	return out, nil
}

func (m *memStore) SourcesDue(ctx context.Context, since time.Time, limit int) ([]Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Source
	for _, s := range m.sources {
		checked := false
		var first string
		for _, c := range m.checks {
			if c.EvidenceID != s.EvidenceID {
				continue
			}
			if first == "" {
				first = c.Hash
			}
			if !c.CheckedAt.Before(since) {
				checked = true
			}
		}
		if checked {
			continue
		}
		if s.BaselineHash == "" {
			s.BaselineHash = first
		}
		out = append(out, s)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (m *memStore) RecordSourceCheck(ctx context.Context, c SourceCheck) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.checks = append(m.checks, c)
	return nil
}

func (m *memStore) SourceCounts(ctx context.Context, reportID string) (SourceCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out SourceCounts
	for _, eid := range m.evidence[reportID] {
		var latest *SourceCheck
		for i := range m.checks {
			c := &m.checks[i]
			if c.EvidenceID == eid && (latest == nil || !c.CheckedAt.Before(latest.CheckedAt)) {
				latest = c
			}
		}
		if latest == nil {
			continue
		}
		switch latest.Status {
		case "alive":
			out.Alive++
		case "changed":
			out.Changed++
		case "gone":
			out.Gone++
		}
	}
	return out, nil
}

func (m *memStore) ReportsDue(ctx context.Context, now time.Time, horizon int, limit int) ([]Report, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Report
	for _, r := range m.reports {
		if r.CreatedAt.AddDate(0, 0, horizon).After(now) {
			continue
		}
		if _, done := m.outcomes[r.ID][horizon]; done {
			continue
		}
		out = append(out, r)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (m *memStore) InsertOutcome(ctx context.Context, o Outcome) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.outcomes[o.ReportID] == nil {
		m.outcomes[o.ReportID] = map[int]Outcome{}
	}
	if _, exists := m.outcomes[o.ReportID][o.HorizonDays]; !exists {
		m.outcomes[o.ReportID][o.HorizonDays] = o
	}
	return nil
}

func (m *memStore) Outcomes(ctx context.Context, horizon int) ([]Graded, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Graded
	for _, r := range m.reports {
		o, ok := m.outcomes[r.ID][horizon]
		if !ok {
			continue
		}
		out = append(out, Graded{ReportID: r.ID, HorizonDays: horizon, Score: r.Score, ExcessReturnPct: o.ExcessReturnPct,
			Brier: o.Brier, DirectionCorrect: o.DirectionCorrect, CostUSD: o.CostUSD, Direction: r.Direction, BrierDirection: o.BrierDirection})
	}
	return out, nil
}

func (m *memStore) StoredPrices(ctx context.Context, s Subject, from, to time.Time) (Series, error) {
	return between(m.stored[s.ID], from, to), nil
}

func (m *memStore) StoredBenchmark(ctx context.Context, symbol string, from, to time.Time) (Series, error) {
	return between(m.storedBench[symbol], from, to), nil
}

func between(src Series, from, to time.Time) Series {
	out := Series{}
	for d, v := range src {
		if !d.Before(dayOf(from)) && !d.After(dayOf(to)) {
			out[d] = v
		}
	}
	return out
}

var _ Store = (*memStore)(nil)

// fakeMarket serves canned quotes and histories and counts calls.
type fakeMarket struct {
	quotes    map[string]MarketSnapshot // subject id -> quote
	quoteErr  map[string]error
	history   map[string][]clients.DailyBar // subject id -> bars
	bench     map[string][]clients.DailyBar // coin id -> bars
	benchErr  error
	quoteN    int
	historyN  int
	benchmark int
}

func (f *fakeMarket) Quote(ctx context.Context, s Subject) (MarketSnapshot, error) {
	f.quoteN++
	if err, ok := f.quoteErr[s.ID]; ok {
		return MarketSnapshot{}, err
	}
	q, ok := f.quotes[s.ID]
	if !ok {
		return MarketSnapshot{}, ErrNoQuote
	}
	return q, nil
}

func (f *fakeMarket) History(ctx context.Context, s Subject, pool string, from, to time.Time) ([]clients.DailyBar, error) {
	f.historyN++
	return f.history[s.ID], nil
}

func (f *fakeMarket) Benchmark(ctx context.Context, coinID string, from, to time.Time) ([]clients.DailyBar, error) {
	f.benchmark++
	if f.benchErr != nil {
		return nil, f.benchErr
	}
	return f.bench[coinID], nil
}

// bars builds daily closes from day0 with one value per element.
func bars(day0 time.Time, closes ...float64) []clients.DailyBar {
	out := make([]clients.DailyBar, len(closes))
	for i, c := range closes {
		out[i] = clients.DailyBar{Day: day0.AddDate(0, 0, i), Open: c, Close: c, High: c, Low: c}
	}
	return out
}

// series builds a Series from day0 with one value per element.
func series(day0 time.Time, values ...float64) Series {
	s := Series{}
	for i, v := range values {
		s.Set(day0.AddDate(0, 0, i), v)
	}
	return s
}
