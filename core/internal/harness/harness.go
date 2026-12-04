// Package harness loads the rows imported read-only from the research system
// Mandate is built on (crypto-research-harness) and works out the honest
// figures from them. Nothing here connects to the harness: the CSVs are
// exported by hand (PLAN-v3 "Importing from the harness") into a folder such
// as data/import/harness-2026-12-04/, and Load copies them into Mandate's own
// tables (migration 0017).
//
// Every row was made before 1 December 2026 by that system and carries the
// label below wherever it is shown (PLAN-v3 rule 7). Only the Record feature
// reads these tables (rule 1). Nothing imported is served publicly until a
// person has read the report summaries.
package harness

// Label goes beside every imported row, figure or call shown to anyone.
const Label = "Made before 1 December 2026 by the research system Mandate is built on"

// MadeBefore is the date in Label, as stored on every row.
const MadeBefore = "2026-12-01"

// column is one CSV column and its Postgres type.
type column struct {
	name, typ string
	required  bool   // the CSV must have it
	def       string // SQL used when the value is empty, else null
}

// file is one CSV and the table it loads into.
type file struct {
	name  string // without .csv
	table string
	cols  []column
}

func c(name, typ string) column  { return column{name: name, typ: typ} }
func rq(name, typ string) column { return column{name: name, typ: typ, required: true} }
func d(name, typ, def string) column {
	return column{name: name, typ: typ, def: def}
}

// files are loaded in this order. A column the CSV lacks is left null;
// a column the table lacks is ignored.
var files = []file{
	{"subjects", "mandate.harness_subject", []column{
		rq("id", "uuid"), rq("kind", "text"), c("chain", "text"), c("identifier", "text"), c("name", "text"), c("symbol", "text")}},
	{"reports", "mandate.harness_report", []column{
		rq("id", "uuid"), rq("subject_id", "uuid"), rq("created_at", "timestamptz"), c("summary", "text"), c("thesis", "text"),
		c("counter_thesis", "text"), c("confidence", "numeric"), c("unknowns", "jsonb"), c("risks", "jsonb"), c("direction", "text"),
		c("horizon_days", "int"), c("score_total", "numeric"), c("score_version", "text")}},
	{"retro_outcomes", "mandate.harness_outcome", []column{
		rq("id", "bigint"), rq("report_id", "uuid"), rq("horizon_days", "int"), c("benchmark", "text"),
		c("price_start_usd", "float8"), c("price_end_usd", "float8"), c("return_pct", "float8"), c("benchmark_return_pct", "float8"),
		c("excess_return_pct", "float8"), c("max_drawdown_pct", "float8"), c("liquidity_change_pct", "float8"), c("volume_change_pct", "float8"),
		c("sources_alive", "int"), c("sources_changed", "int"), c("sources_gone", "int"), c("risks_materialised", "int"), c("risks_total", "int"),
		rq("direction_correct", "boolean"), c("brier", "float8"), c("cost_usd", "float8"), c("price_days", "int"), c("graded_at", "timestamptz"),
		c("risk_grades", "jsonb"), c("direction_prob", "float8"), c("brier_direction", "float8"), c("neutral_band_pct", "float8"),
		c("volatility_pct", "float8")}},
	{"evidence", "mandate.harness_evidence", []column{
		rq("id", "bigint"), rq("subject_id", "uuid"), rq("claim", "text"), c("source_url", "text"), c("retrieved_at", "text"), c("reliability", "text")}},
	{"thesis", "mandate.harness_thesis", []column{
		rq("id", "uuid"), rq("subject_id", "uuid"), c("report_id", "uuid"), rq("version", "int"), rq("status", "text"), rq("stance", "text"),
		rq("headline", "text"), rq("body", "text"), rq("created_at", "timestamptz")}},
	{"thesis_predicate", "mandate.harness_condition", []column{
		rq("id", "bigint"), rq("thesis_id", "uuid"), rq("predicate_id", "text"), rq("kind", "text"), rq("claim", "text"), rq("spec", "jsonb"),
		rq("severity", "text"), rq("state", "text"), d("trip_count", "int", "0"), c("first_trip_at", "timestamptz"), c("last_checked_at", "timestamptz"),
		c("last_value", "text"), c("legacy_id", "int")}},
	{"thesis_event", "mandate.harness_condition_event", []column{
		rq("id", "bigint"), rq("thesis_id", "uuid"), c("predicate_id", "text"), rq("kind", "text"), d("detail", "jsonb", "'{}'"), rq("created_at", "timestamptz"),
		c("legacy_id", "int")}},
}

// excluded is the hand-made test subject that must never appear.
const excluded = "11111111-1111-1111-1111-111111111111"
