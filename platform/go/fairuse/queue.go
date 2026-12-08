package fairuse

import (
	"context"
	"sync"
)

// Queue runs jobs on a shared upstream, for example one API key or one RPC.
// At most Workers jobs run at the same time.
// Each subject has its own first-in-first-out line, and subjects take turns.
// A free worker takes the next job from the next subject that has a job.
// Thus a subject with a thousand jobs delays the job of a different subject by one job per worker or less.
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

// NewQueue runs at most workers jobs at the same time. When workers < 1, it uses 1.
func NewQueue(workers int) *Queue {
	return &Queue{lines: map[string][]*job{}, workers: max(workers, 1)}
}

// Do queues fn for subject and waits for it.
// If ctx ends before fn starts, Do removes the job and returns the error of ctx.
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
		// fn can already run. Do ignores its result.
		return ctx.Err()
	}
}

// Waiting is the number of jobs in the queue for subject. Running jobs are not counted.
func (q *Queue) Waiting(subject string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.lines[subject])
}

// dispatch starts jobs while workers are free. The caller must hold q.mu.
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
