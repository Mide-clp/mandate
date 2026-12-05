package api

import "github.com/mide-clp/mandate/research/core/internal/queue"

// JobKinds are the job kinds the worker has a handler for
// (worker/worker/db.py KNOWN_KINDS; TestJobKindsMatchTheWorker keeps the two
// lists equal). POST /api/jobs accepts these and no others, so a typo can no
// longer queue a job the worker would send to a paid research run.
// The list itself lives in the queue package, which reads the queue in the
// worker's claim order and must skip the same kinds the worker skips.
var JobKinds = queue.Kinds

func knownJobKind(kind string) bool {
	for _, k := range JobKinds {
		if k == kind {
			return true
		}
	}
	return false
}
