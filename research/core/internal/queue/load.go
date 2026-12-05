package queue

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/roles"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Querier is the part of a pool or a transaction Load uses.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// jobCols reads a jobs row j with its subject's name and the deep dive it
// belongs to: its own bundle, or the one a final review was queued for.
const jobCols = `j.id::text, j.kind, j.subject, coalesce(j.subject_id::text, ''), j.priority, j.status, coalesce(j.queued_by, ''),
	coalesce(j.subject->>'trigger', ''), j.attempts, j.not_before, j.parked_at, j.created_at, j.started_at, j.finished_at, coalesce(j.error, ''),
	coalesce((select coalesce(s.name, s.symbol, s.identifier) from subjects s where s.id = j.subject_id), ''),
	coalesce((select b.id::text from run_bundles b where b.job_id = j.id order by b.started_at desc limit 1),
	         case when j.subject->>'bundle_id' ~ '^[0-9a-fA-F-]{36}$' then j.subject->>'bundle_id' end, '')`

func scanJob(row pgx.Row, extra ...any) (Job, error) {
	var j Job
	var subj []byte
	var name string
	dest := append([]any{&j.ID, &j.Kind, &subj, &j.SubjectID, &j.Priority, &j.Status, &j.QueuedBy, &j.Trigger, &j.Attempts,
		&j.NotBefore, &j.ParkedAt, &j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.Error, &name, &j.BundleID}, extra...)
	if err := row.Scan(dest...); err != nil {
		return j, err
	}
	j.Subject = name
	if j.Subject == "" {
		j.Subject = SubjectWords(subj)
	}
	return j, nil
}

// SubjectWords names a job's subject from its payload: name, symbol, then a
// shortened address.
func SubjectWords(raw []byte) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{"name", "symbol", "ticker", "subject", "identifier", "subject_id"} {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			s = strings.TrimSpace(s)
			if (k == "identifier" || k == "subject_id") && len(s) > 10 {
				s = s[:6] + "..." + s[len(s)-4:]
			}
			return s
		}
	}
	return ""
}

func collect(rows pgx.Rows, extra func() []any, after func(*Job)) ([]Job, error) {
	defer rows.Close()
	var out []Job
	for rows.Next() {
		var ex []any
		if extra != nil {
			ex = extra()
		}
		j, err := scanJob(rows, ex...)
		if err != nil {
			return nil, err
		}
		if after != nil {
			after(&j)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// Load reads the queue as it stands at now. lanes is how many workers take
// jobs: 1 today (the worker claims one job at a time); more running jobs
// than that raise it.
func Load(ctx context.Context, pool *pgxpool.Pool, now time.Time, lanes int) (Input, error) {
	in := Input{Now: now.UTC(), Providers: map[string]Provider{}, Durations: map[string]Typical{}}
	in.Env.Lanes = lanes

	// Running jobs with their newest AI session and the spend since they started.
	var runID, role, model, display, provider string
	var turns, unpriced int
	var cost string
	rows, err := pool.Query(ctx, `select `+jobCols+`,
		coalesce(r.id::text, ''), coalesce(r.role, ''), coalesce(r.model, ''), coalesce(mc.display_name, ''), coalesce(r.provider, ''), coalesce(r.turns, 0),
		coalesce((select sum(c.cost_usd) from cost_ledger c where c.job_id = j.id and c.called_at >= coalesce(j.started_at, j.created_at)), 0)::text,
		(select count(*) from cost_ledger c where c.job_id = j.id and c.cost_usd is null and c.called_at >= coalesce(j.started_at, j.created_at))::int
		from jobs j
		left join lateral (select * from runs where job_id = j.id order by (status = 'running') desc, started_at desc limit 1) r on true
		left join model_catalog mc on mc.provider = r.provider and mc.model = r.model
		where j.status = 'running' order by j.started_at`)
	if err != nil {
		return in, err
	}
	in.Running, err = collect(rows, func() []any { return []any{&runID, &role, &model, &display, &provider, &turns, &cost, &unpriced} }, func(j *Job) {
		j.RunID, j.Role, j.Model, j.Provider, j.Turns, j.CostUSD, j.Unpriced = runID, role, model, provider, turns, cost, unpriced
		if strings.HasPrefix(j.Model, "code:") {
			j.Model = ""
		} else if j.Model != "" {
			// named as the console names models, never the raw id
			j.Model = settings.ModelName(provider, model, display)
		}
	})
	if err != nil {
		return in, err
	}
	// one worker today; if more jobs run at once than that, there are more workers
	if len(in.Running) > in.Env.Lanes {
		in.Env.Lanes = len(in.Running)
	}
	expected := knobs.Strings(ctx, pool, "research_roles")
	if len(expected) == 0 {
		expected = Researchers
	}
	in.Env.Expected = expected
	for i := range in.Running {
		if in.Running[i].BundleID != "" && (in.Running[i].Kind == "research" || in.Running[i].Kind == "synthesis") {
			in.Running[i].Steps = deepDiveSteps(ctx, pool, in.Running[i], expected)
		}
	}

	// Everything queued: the counts cover all of it.
	rows, err = pool.Query(ctx, `select `+jobCols+` from jobs j where j.status = 'queued' order by j.priority desc, j.created_at limit 5000`)
	if err != nil {
		return in, err
	}
	if in.Queued, err = collect(rows, nil, nil); err != nil {
		return in, err
	}

	// The last 24 hours of finished work (the core's own safety check records are not queue work).
	rows, err = pool.Query(ctx, `select `+jobCols+`,
		coalesce((select r.id::text from runs r where r.job_id = j.id order by r.started_at desc limit 1), ''),
		coalesce((select sum(c.cost_usd) from cost_ledger c where c.job_id = j.id), 0)::text
		from jobs j where j.status in ('done', 'failed', 'cancelled') and j.kind <> 'gate'
		  and coalesce(j.finished_at, j.created_at) > $1
		order by coalesce(j.finished_at, j.created_at) desc limit 2000`, now.Add(-24*time.Hour))
	if err != nil {
		return in, err
	}
	in.Recent, err = collect(rows, func() []any { return []any{&runID, &cost} }, func(j *Job) { j.RunID, j.CostUSD = runID, cost })
	if err != nil {
		return in, err
	}

	// AI services: switched on, and usable now.
	rows, err = pool.Query(ctx, `select s.provider, s.enabled,
		coalesce(p.available or p.cooldown_until is null or p.cooldown_until < now(), true)
		from provider_settings s left join provider_status p on p.provider = s.provider`)
	if err != nil {
		return in, err
	}
	on := 0
	for rows.Next() {
		var p Provider
		if err := rows.Scan(&p.ID, &p.Enabled, &p.Usable); err != nil {
			rows.Close()
			return in, err
		}
		if p.Enabled {
			on++
		}
		in.Providers[p.ID] = p
	}
	rows.Close()
	in.Env.AllOff = len(in.Providers) > 0 && on == 0

	// How long each kind took lately: the mean of its last 20 finished jobs
	// in two weeks (a mean, because the waits ahead of a job add up).
	rows, err = pool.Query(ctx, `select kind, count(*)::int, coalesce(avg(extract(epoch from finished_at - started_at)), 0)::int from (
		select kind, started_at, finished_at, row_number() over (partition by kind order by finished_at desc) rn from jobs
		where status in ('done', 'failed') and started_at is not null and finished_at > started_at
		  and finished_at > now() - interval '14 days' and finished_at - started_at < interval '3 hours') x
		where rn <= 20 group by kind`)
	if err != nil {
		return in, err
	}
	for rows.Next() {
		var t Typical
		if err := rows.Scan(&t.Kind, &t.Samples, &t.Seconds); err != nil {
			rows.Close()
			return in, err
		}
		t.Word = Title(t.Kind)
		in.Durations[t.Kind] = t
	}
	rows.Close()

	_ = pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)`).Scan(&in.Env.Stopped)
	// Controls (0032): Pause everything, and each paused section's kinds.
	if ps, err := controls.Read(ctx, pool); err == nil {
		in.Env.PausedAll = ps[controls.All].Paused
		for _, st := range controls.Stages {
			if !ps[st.Key].Paused {
				continue
			}
			for _, k := range st.Kinds {
				if in.Env.Paused == nil {
					in.Env.Paused = map[string]string{}
				}
				in.Env.Paused[k] = st.Label
			}
		}
	}
	// The daily cap counts each stage up to its own budget (migration 0033),
	// as the worker does; a stage at its budget holds its kinds.
	l, lerr := controls.LoadLedger(ctx, pool, now)
	if lerr == nil {
		in.Env.Budgeted = l.Holds()
	}
	// The AI services' own caps and switches (13 Oct 2026): a kind whose
	// every usable service is capped or off waits like a paused stage, and
	// a waiting job's reason names the cap.
	if sb, err := controls.LoadServiceBoard(ctx, pool, now); err == nil {
		in.Env.Services = sb.Blocks
		in.Env.Switches = sb.Switches
		AddCaps(in.Providers, sb.Services)
	}
	if b, err := settings.GetBudgets(ctx, pool); err == nil {
		if sp, err := settings.SpendNow(ctx, pool); err == nil {
			switch {
			case lerr == nil && l.AtCap:
				in.Env.Budget = "daily"
			case lerr != nil && b.DailyUSD != nil && sp.Today.GreaterThanOrEqual(*b.DailyUSD):
				in.Env.Budget = "daily"
			case b.MonthlyUSD != nil && sp.Month.GreaterThanOrEqual(*b.MonthlyUSD):
				in.Env.Budget = "monthly"
			}
		}
	}
	return in, nil
}

// deepDiveSteps is where each part of a running deep dive stands: the
// researchers the operator chose (a stock's: its own researchers and the
// technicals step), the devil's advocate, the final review.
func deepDiveSteps(ctx context.Context, q Querier, j Job, expected []string) []Step {
	rows, err := q.Query(ctx, `select coalesce(role, ''), status from runs where bundle_id = $1 order by started_at, id`, j.BundleID)
	if err != nil {
		return nil
	}
	state := map[string]string{}
	for rows.Next() {
		var role, status string
		if rows.Scan(&role, &status) != nil {
			continue
		}
		// a later run of the same role wins, except that a finished one stays finished
		if state[role] == "done" && status != "running" {
			continue
		}
		state[role] = status
	}
	rows.Close()
	var hasReport bool
	_ = q.QueryRow(ctx, `select exists (select 1 from reports where bundle_id = $1)`, j.BundleID).Scan(&hasReport)
	word := func(s string) string {
		switch s {
		case "done", "running", "failed", "skipped":
			return s
		case "", "interrupted":
			// an interrupted session (a restart) runs again: it waits
			return "waiting"
		}
		return "failed"
	}
	// a stock's deep dive runs its own roles (the roles registry): the four
	// equity researchers and the technicals step, its own devil's advocate
	var kind string
	_ = q.QueryRow(ctx, `select coalesce(s.kind, '') from run_bundles b left join subjects s on s.id = b.subject_id where b.id = $1`, j.BundleID).Scan(&kind)
	market := roles.MarketOf(kind)
	label := Title
	if market == roles.Equity {
		expected = nil
		for _, r := range roles.Plan(market) {
			if r.Stage == roles.Research {
				expected = append(expected, r.Key)
			}
		}
		label = roles.Label
	}
	challenge, review := roles.ChallengeOf(market), roles.ReviewOf(market)
	var out []Step
	for _, r := range expected {
		out = append(out, Step{Key: r, Label: label(r), State: word(state[r])})
	}
	out = append(out, Step{Key: challenge, Label: label(challenge), State: word(state[challenge])})
	syn := word(state[review])
	if hasReport {
		syn = "done"
	}
	out = append(out, Step{Key: review, Label: label(review), State: syn})
	if j.Kind == "synthesis" {
		// a final review queued on its own: the rest is kept from before
		for i := range out[:len(out)-1] {
			if out[i].State != "done" && out[i].State != "skipped" {
				out[i].State = "skipped"
			}
		}
		if !hasReport {
			out[len(out)-1].State = "running"
		}
	}
	return out
}

// ReadBoard reads and builds the queue in one call.
func ReadBoard(ctx context.Context, pool *pgxpool.Pool, now time.Time, lanes int, plain func(string) (string, string)) (Board, error) {
	in, err := Load(ctx, pool, now, lanes)
	if err != nil {
		return Board{}, err
	}
	in.Plain = plain
	return Build(in), nil
}

// Spot is one job's place in the line, for the screens that show it beside
// their own controls (the Watchlists card, Try this step again).
type Spot struct {
	State    string     `json:"state"` // next, waiting, running
	Position int        `json:"position,omitempty"`
	Ahead    int        `json:"ahead"`
	StartsAt *time.Time `json:"starts_at,omitempty"`
	Words    string     `json:"words"` // "4th in line, about 30 minutes"
}

// SpotOf finds a job on a board.
func SpotOf(b Board, jobID string) *Spot {
	for _, r := range b.Running {
		if r.ID == jobID {
			return &Spot{State: "running", Words: "Running now"}
		}
	}
	for _, n := range b.Next {
		if n.ID == jobID {
			return &Spot{State: "next", Position: n.Position, Ahead: n.Position - 1, StartsAt: n.StartsAt, Words: n.Place}
		}
	}
	for _, w := range b.Waiting {
		if w.ID == jobID {
			s := &Spot{State: "waiting", Words: "Waiting: " + lowerFirst(w.Reason)}
			if !w.Parked && !w.Held {
				s.Words += "; tried again at " + Clock(w.RetryAt)
			}
			return s
		}
	}
	return nil
}

// AddCaps puts each service's own caps on the providers ReadWait checks
// against (a provider missing from provs is added, on and usable), so an
// "over its own cap" reason names the cap and knows when it was raised.
func AddCaps(provs map[string]Provider, services []controls.Service) {
	for _, sv := range services {
		p, ok := provs[sv.ID]
		if !ok {
			p = Provider{ID: sv.ID, Enabled: sv.Enabled, Usable: true}
		}
		p.OverCap = sv.Enabled && (sv.OverDaily() || sv.OverMonthly())
		p.CapWords = ""
		switch {
		case sv.OverDaily():
			p.CapWords = "its own " + controls.Money(*sv.DailyCapUSD) + " cap for today"
		case sv.OverMonthly():
			p.CapWords = "its own " + controls.Money(*sv.MonthlyCapUSD) + " cap for this month"
		}
		provs[sv.ID] = p
	}
}
