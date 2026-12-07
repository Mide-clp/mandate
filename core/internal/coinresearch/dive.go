package coinresearch

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/mide-clp/mandate/internal/desk"
)

// diveSteps are the parts of a research in depth, in the order the page
// shows them, and the engine roles that make each one.
var diveSteps = []struct {
	key, label string
	roles      []string
}{
	{"project", "The project", []string{"project"}},
	{"social", "Attention and community", []string{"social"}},
	{"story", "The story", []string{"narrative", "news"}},
	{"onchain", "On-chain", []string{"onchain", "chainfacts"}},
	{"against", "The case against", []string{"contrarian"}},
	{"review", "The final review", []string{"synthesis"}},
}

// eJob is a job row from the engine's list.
type eJob struct {
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	StartedAt *time.Time `json:"started_at"`
}

// Progress is a coin's research in depth as it stands (desk.Starter's
// Progress): whether one is waiting or running, how far it has got, and
// when the latest one was written.
func (s *Service) Progress(ctx context.Context, mint, symbol string) (desk.DiveProgress, error) {
	p := desk.DiveProgress{State: "none", Steps: []desk.DiveStep{}}
	c, err := s.Desk(ctx, mint)
	if err != nil {
		return p, err
	}
	sym := c.Symbol
	if sym == "" {
		sym = symbol
	}
	if sym == "" {
		sym = "this coin"
	}
	if c.Research == nil || c.Research.SubjectID == "" || s.Engine == nil {
		if c.Researching {
			p.State, p.Line = "queued", "Mandate has "+sym+" in line for research in depth."
		}
		return p, nil
	}
	sid := c.Research.SubjectID
	var dives []eBundleRow
	if err := s.Engine.get(ctx, "/api/bundles?subject_id="+url.QueryEscape(sid), &dives); err != nil {
		return p, err
	}
	var jobs []eJob
	_ = s.Engine.get(ctx, "/api/jobs?kind=research&subject_id="+url.QueryEscape(sid), &jobs)
	return progressOf(dives, jobs, s.bundle(ctx), sym, s.now()), nil
}

// bundle reads one dive's runs from the engine.
func (s *Service) bundle(ctx context.Context) func(id string) *eBundle {
	return func(id string) *eBundle {
		var b eBundle
		if s.Engine.get(ctx, "/api/bundles/"+url.PathEscape(id), &b) != nil {
			return nil
		}
		return &b
	}
}

// progressOf builds the progress from the coin's dives (newest first), its
// research jobs and a reader for one dive's runs.
func progressOf(dives []eBundleRow, jobs []eJob, bundle func(string) *eBundle, sym string, now time.Time) desk.DiveProgress {
	p := desk.DiveProgress{State: "none", Steps: []desk.DiveStep{}}
	for _, d := range dives {
		if d.Status == "done" && d.FinishedAt != nil {
			at := d.FinishedAt.UTC()
			p.ResearchedAt = &at
			break
		}
	}
	var running *eBundleRow
	if len(dives) > 0 && dives[0].Status == "running" {
		running = &dives[0]
	}
	waiting := false
	for _, j := range jobs {
		waiting = waiting || j.Status == "queued" || j.Status == "running"
	}
	switch {
	case running != nil:
		p.State = "running"
		started := running.StartedAt.UTC()
		due := started.Add(15 * time.Minute)
		if due.Before(now) {
			due = now.Add(5 * time.Minute)
		}
		p.StartedAt, p.ExpectedBy = &started, &due
		var b *eBundle
		if bundle != nil {
			b = bundle(running.ID)
		}
		for _, st := range diveSteps {
			state := "waiting"
			if b != nil {
				for _, r := range b.Runs {
					for _, role := range st.roles {
						if r.Role != role {
							continue
						}
						switch {
						case r.Status == "done":
							state = "done"
						case r.Status == "running" && state != "done":
							state = "running"
						}
					}
				}
			}
			if state == "done" {
				p.StepsDone++
			}
			p.Steps = append(p.Steps, desk.DiveStep{Key: st.key, Label: st.label, State: state})
		}
		p.Line = "Mandate is researching " + sym + " in depth: " + strconv.Itoa(p.StepsDone) + " of " + strconv.Itoa(len(diveSteps)) + " parts done. Expected by " + clock(due) + "."
	case waiting:
		p.State, p.Line = "queued", "Mandate has "+sym+" in line for research in depth."
	case p.ResearchedAt != nil:
		p.State, p.Line = "done", "Mandate researched "+sym+" in depth on "+day(*p.ResearchedAt)+"."
	}
	if p.State != "running" {
		for _, st := range diveSteps {
			state := "waiting"
			if p.State == "done" {
				state = "done"
				p.StepsDone++
			}
			p.Steps = append(p.Steps, desk.DiveStep{Key: st.key, Label: st.label, State: state})
		}
	}
	return p
}
