package themes

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// The scan's default slot (UTC): before the 21:00 fact packs, so a theme's
// thesis is checked on that night's numbers.
const (
	ScanHour, ScanMinute = 20, 30
	ScanLoopName         = "themes.scan"
	TickLoopName         = "themes.tick"
	TickEvery            = 15 * time.Minute
)

var scanMu sync.Mutex

// ScanOnce runs one scan when the themes stage is on (themes_enabled, and
// neither the kill switch nor Pause everything); a stopped stage scans
// nothing and spends nothing.
func ScanOnce(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients) (Result, bool, error) {
	if controls.Stopped(ctx, pool, "themes") {
		return Result{}, false, nil
	}
	scanMu.Lock()
	defer scanMu.Unlock()
	s := &Scanner{Pool: pool, C: c, Stocks: equity.Shared(pool), SkipDrafts: true}
	res, err := s.Run(ctx)
	recordScan(ctx, pool, "crypto", res.Day, err, res.Notes, map[string]any{"calls": res.Calls, "leaders": nonNil(res.Leaders),
		"new": nonNil(res.New), "updated": nonNil(res.Updated), "signals": res.Signals})
	if err != nil {
		log.Printf("themes: scan: %v", err)
	} else {
		log.Printf("themes: scan %s: %d calls, leaders %v, %d new, %d updated, %d signals%s",
			res.Day, res.Calls, res.Leaders, len(res.New), len(res.Updated), res.Signals, notes(res.Notes))
	}
	// The stock half: the same stage, switch and budget (it spends no AI).
	sr, serr := s.RunStocks(ctx)
	recordScan(ctx, pool, "stocks", sr.Day, serr, sr.Notes, map[string]any{"history_calls": sr.History, "breakouts": nonNil(sr.Breakouts),
		"etfs_read": nonNil(sr.Warm), "leaders": nonNil(sr.Leaders), "new": nonNil(sr.New), "updated": nonNil(sr.Updated), "signals": sr.Signals})
	if serr != nil {
		log.Printf("themes: stock scan: %v", serr)
	} else {
		log.Printf("themes: stock scan %s: %d history calls, %d profiles, ETF breakouts %v, ETFs read %v, leaders %v, %d new, %d updated, %d signals%s",
			sr.Day, sr.History, sr.Profiles, sr.Breakouts, sr.Warm, sr.Leaders, len(sr.New), len(sr.Updated), sr.Signals, notes(sr.Notes))
	}
	// The trend radar on what both scans stored (no AI), and the top
	// persistent entries opened as candidate themes for the drafts below.
	if rr, rerr := s.RadarPass(ctx); rerr != nil {
		log.Printf("themes: radar: %v", rerr)
	} else {
		log.Printf("themes: radar %s: %d candidates, %d categories read, %d now, %d next, themes opened %v%s",
			rr.Day, rr.Reading, rr.Read, rr.Now, rr.Next, rr.Opened, notes(rr.Notes))
	}
	// Drafts once, after both markets, under the shared daily cap.
	n, derr := QueueDrafts(ctx, pool, time.Now())
	if derr != nil {
		log.Printf("themes: drafts: %v", derr)
	}
	res.Drafts = n
	if err == nil {
		err = serr
	}
	return res, true, err
}

// recordScan keeps one market's scan result for the Themes page
// (theme_scan_runs): the notes say what the scan could not do.
func recordScan(ctx context.Context, pool *pgxpool.Pool, market, day string, err error, ns []string, summary map[string]any) {
	d := Day(time.Now())
	if t, perr := time.Parse("2006-01-02", day); perr == nil {
		d = t
	}
	if err != nil {
		ns = append(append([]string(nil), ns...), "the scan stopped: "+err.Error())
	}
	clean := make([]string, 0, len(ns))
	for _, n := range ns {
		clean = append(clean, clients.RedactText(n))
	}
	b, _ := json.Marshal(summary)
	if _, xerr := pool.Exec(ctx, `insert into theme_scan_runs (day, market, finished_at, ok, notes, summary) values ($1, $2, now(), $3, $4, $5)
		on conflict (day, market) do update set finished_at = now(), ok = excluded.ok, notes = excluded.notes, summary = excluded.summary`,
		d, market, err == nil, clean, b); xerr != nil {
		log.Printf("themes: scan record: %v", xerr)
	}
}

func notes(ns []string) string {
	if len(ns) == 0 {
		return ""
	}
	return "; notes: " + joinN(ns, 4)
}

func joinN(xs []string, n int) string {
	if len(xs) > n {
		xs = append(xs[:n:n], "and more")
	}
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += "; "
		}
		out += x
	}
	return out
}

// Loop runs the daily scan at schedule_themes (20:30 UTC), and every 15
// minutes: the status pass (always, unless the kill switch is on: checking
// is how the operator learns a theme died), and, while the stage is on, the
// pending work (history for new coins, theses for adopted themes) and a
// scan when today's slot went by with none. Blocks until ctx ends.
func Loop(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients) {
	loops.Go(ctx, ScanLoopName, func(ctx context.Context) {
		loops.DailyAt(ctx, pool, ScanLoopName, knobs.SlotOf(pool, "schedule_themes", ScanHour, ScanMinute), nil,
			func(ctx context.Context, _ time.Time) error {
				_, _, err := ScanOnce(ctx, pool, c)
				return err
			})
	})
	loops.Go(ctx, ReviewLoopName, func(ctx context.Context) { reviewLoop(ctx, pool) })
	loops.Go(ctx, TickLoopName, func(ctx context.Context) {
		// once at start: repair member names and symbols stored wrong (from
		// stored data; one CoinGecko call at most, and none while Themes is off)
		if !killSwitch(ctx, pool) {
			s := &Scanner{Pool: pool, C: c}
			if n, err := s.BackfillNames(ctx, !controls.Stopped(ctx, pool, "themes")); err != nil {
				log.Printf("themes: names: %v", err)
			} else if n > 0 {
				log.Printf("themes: repaired the name or symbol of %d theme member(s)", n)
			}
		}
		t := time.NewTicker(TickEvery)
		defer t.Stop()
		for {
			Tick(ctx, pool, c, time.Now())
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-kick:
			}
		}
	})
	<-ctx.Done()
}

var kick = make(chan struct{}, 1)

// Kick asks the loop for a tick now (an operator adopted or named a theme).
func Kick() {
	select {
	case kick <- struct{}{}:
	default:
	}
}

// Tick is one 15 minute pass.
func Tick(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients, now time.Time) {
	if killSwitch(ctx, pool) {
		return
	}
	if n, err := StatusPass(ctx, pool, now); err != nil {
		log.Printf("themes: status pass: %v", err)
	} else if n > 0 {
		log.Printf("themes: %d theme(s) changed status", n)
	}
	if controls.Stopped(ctx, pool, "themes") {
		return
	}
	s := &Scanner{Pool: pool, C: c, Stocks: equity.Shared(pool)}
	if err := s.Pending(ctx); err != nil {
		log.Printf("themes: pending: %v", err)
	}
	// a radar theme drafted since the last tick: tell the operator once
	if n, err := TrendNotices(ctx, pool); err != nil {
		log.Printf("themes: trend notices: %v", err)
	} else if n > 0 {
		log.Printf("themes: %d radar theme(s) drafted and announced", n)
	}
	// tonight's news read, tried again when GDELT refused it earlier today
	if read, err := NewsRetry(ctx, pool, c, now); err != nil {
		log.Printf("themes: news retry: %v", err)
	} else if read {
		log.Printf("themes: news read on the retry")
	}
	// a scan missed today (the stage was switched on after the slot)
	hh, mm, loc := knobs.SlotOf(pool, "schedule_themes", ScanHour, ScanMinute)(ctx)
	slot := loops.PrevSlotIn(now, hh, mm, loc)
	var scanned bool
	_ = pool.QueryRow(ctx, `select exists (select 1 from market_daily where taken_at >= $1 and total_market_cap is not null)`, slot).Scan(&scanned)
	if !scanned {
		_, _, _ = ScanOnce(ctx, pool, c)
	}
}

func killSwitch(ctx context.Context, pool *pgxpool.Pool) bool {
	var killed bool
	_ = pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)`).Scan(&killed)
	return killed
}
