package runner

import (
	"context"
	"errors"
	"time"
)

// idleRecheck is how long the scheduler waits before re-reading a zero
// (disabled) interval.
const idleRecheck = time.Minute

// RunScheduler scans all active libraries every interval() until ctx is done.
// interval is re-read before each wait; 0 disables scanning, re-checked every
// minute. A scan already running (ErrBusy) is skipped quietly.
func RunScheduler(ctx context.Context, r *Runner, interval func() time.Duration) {
	for {
		d := interval()
		wait := d
		if d <= 0 {
			wait = idleRecheck
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		if d <= 0 {
			continue
		}
		if _, err := r.Run(ctx, nil); errors.Is(err, ErrBusy) {
			r.log().Debug("scheduled scan skipped: scan already running")
		} else if err != nil && ctx.Err() == nil {
			r.log().Error("scheduled scan failed", "err", err)
		}
	}
}
