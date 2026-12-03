package fairuse

import (
	"context"
	"sync"
)

// Queue runs jobs against a shared upstream (one API key, one RPC) with at
// most Workers at once, taking subjects in turn: each subject has its own
// first-in-first-out line, and a free worker takes the next job from the
// next subject that has one. A subject that queues a thousand jobs delays
// another subject's one job by at most one job per worker.
type Queue struct {
	mu      sync.Mutex
	lines   map[string][]*job
	order   []string // subjects with waiting jobs, in turn order
	running int
	workers int
}

type job struct {
	ctx  context.Context
	fn   func(context.Context) error
	done chan error
}

// NewQueue runs at most workers jobs at once (1 when workers < 1).
func NewQueue(workers int) *Queue {
	return &Queue{lines: map[string][]*job{}, workers: max(workers, 1)}
}

// Do queues fn for subject and waits for it. If ctx ends before fn starts,
// the job is dropped and ctx's error returned.
func (q *Queue) Do(ctx context.Context, subject string, fn func(context.Context) error) error {
	j := &job{ctx: ctx, fn: fn, done: make(chan error, 1)}
	q.mu.Lock()
	if len(q.lines[subject]) == 0 {
		q.order = append(q.order, subject)
	}
	q.lines[subject] = append(q.lines[subject], j)
	q.dispatch()
	q.mu.Unlock()
	select {
	case err := <-j.done:
		return err
	case <-ctx.Done():
		// fn may already be running; its result is dropped.
		return ctx.Err()
	}
}

// Waiting is how many jobs are queued for subject (not running).
func (q *Queue) Waiting(subject string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.lines[subject])
}

// dispatch starts jobs while workers are free. Caller holds q.mu.
func (q *Queue) dispatch() {
	for q.running < q.workers && len(q.order) > 0 {
		s := q.order[0]
		q.order = q.order[1:]
		line := q.lines[s]
		j := line[0]
		if len(line) == 1 {
			delete(q.lines, s)
		} else {
			q.lines[s] = line[1:]
			q.order = append(q.order, s) // back of the turn order
		}
		if j.ctx.Err() != nil {
			j.done <- j.ctx.Err()
			continue
		}
		q.running++
		go func() {
			err := j.fn(j.ctx)
			j.done <- err
			q.mu.Lock()
			q.running--
			q.dispatch()
			q.mu.Unlock()
		}()
	}
}
