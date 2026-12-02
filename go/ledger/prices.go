// Package ledger is the cost ledger: the provider's own usage object per
// call, split into exclusive buckets and priced once at call time with a
// versioned price table; sums over rows; reconciliation against what each
// provider reports; and the status words the Money screen prints.
package ledger

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

//go:embed prices/*.json
var priceFiles embed.FS

// Rates are USD per 1M tokens for one tier of one model. A nil price is a
// bucket the provider does not sell (n/a), never zero.
type Rates struct {
	UncachedInput *decimal.Decimal `json:"uncached_input"`
	CacheWrite5m  *decimal.Decimal `json:"cache_write_5m,omitempty"`
	CacheWrite1h  *decimal.Decimal `json:"cache_write_1h,omitempty"`
	CacheRead     *decimal.Decimal `json:"cache_read"`
	Output        *decimal.Decimal `json:"output"`
}

// ModelPrice is one row of the table, matched on the exact model string.
type ModelPrice struct {
	Model               string           `json:"model"`
	Provider            string           `json:"provider"`
	WebSearchUSDPer1000 *decimal.Decimal `json:"web_search_usd_per_1000,omitempty"`
	Tiers               map[string]Rates `json:"tiers"`
}

// ScheduledPrice is a row a provider has announced for a later date: from
// EffectiveFrom on it prices the model in place of its row in Models.
type ScheduledPrice struct {
	ModelPrice
	EffectiveFrom time.Time `json:"effective_from"`
}

// Table is one version of the price table.
type Table struct {
	Version          string           `json:"version"`
	VerifiedOn       string           `json:"verified_on"`
	Unit             string           `json:"unit"`
	DeepSeekHolidays []string         `json:"deepseek_holidays"`
	Models           []ModelPrice     `json:"models"`
	Scheduled        []ScheduledPrice `json:"scheduled,omitempty"`
}

// Find returns the price row for a model in force now, or nil: there is no
// regex and no fallback, an unknown model is unpriced.
func (t *Table) Find(provider, model string) *ModelPrice {
	return t.FindAt(provider, model, time.Now())
}

// FindAt returns the price row in force at `at`: the latest scheduled row
// that has started, else the model's row.
func (t *Table) FindAt(provider, model string, at time.Time) *ModelPrice {
	if t == nil {
		return nil
	}
	var best *ScheduledPrice
	for i := range t.Scheduled {
		s := &t.Scheduled[i]
		if s.Model == model && s.Provider == provider && !s.EffectiveFrom.After(at) &&
			(best == nil || s.EffectiveFrom.After(best.EffectiveFrom)) {
			best = s
		}
	}
	if best != nil {
		return &best.ModelPrice
	}
	for i := range t.Models {
		m := &t.Models[i]
		if m.Model == model && m.Provider == provider {
			return m
		}
	}
	return nil
}

// IsDeepSeekHoliday reports whether an ISO date is in the table's list.
func (t *Table) IsDeepSeekHoliday(isoDate string) bool {
	if t == nil {
		return false
	}
	for _, d := range t.DeepSeekHolidays {
		if d == isoDate {
			return true
		}
	}
	return false
}

var (
	tablesOnce sync.Once
	tables     map[string]*Table
	versions   []string
)

func loadTables() {
	tables = map[string]*Table{}
	entries, err := priceFiles.ReadDir("prices")
	if err != nil {
		return
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := priceFiles.ReadFile("prices/" + e.Name())
		if err != nil {
			continue
		}
		t, err := ParseTable(b)
		if err != nil {
			panic(fmt.Sprintf("ledger: price table %s: %v", e.Name(), err))
		}
		tables[t.Version] = t
		versions = append(versions, t.Version)
	}
	sort.Strings(versions)
}

// ParseTable decodes a table document and checks it names a version.
func ParseTable(b []byte) (*Table, error) {
	var t Table
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	if t.Version == "" {
		return nil, fmt.Errorf("price table without a version")
	}
	return &t, nil
}

// Versions lists the embedded table versions, oldest first.
func Versions() []string {
	tablesOnce.Do(loadTables)
	return append([]string(nil), versions...)
}

// Current is the newest embedded table.
func Current() *Table {
	tablesOnce.Do(loadTables)
	if len(versions) == 0 {
		return nil
	}
	return tables[versions[len(versions)-1]]
}

// Get returns one embedded version.
func Get(version string) (*Table, bool) {
	tablesOnce.Do(loadTables)
	t, ok := tables[version]
	return t, ok
}
