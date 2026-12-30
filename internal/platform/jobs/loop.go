package jobs

import (
	"context"
	"time"
)

// Loop runs every job at once and then again after each interval, until ctx
// ends. A failed run is reported and tried again at the next interval.
func Loop(ctx context.Context, runner *Runner, interval time.Duration, report func(jobID string, err error)) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		results, _ := runner.RunOnce(ctx)
		for _, result := range results {
			if result.Err != nil && ctx.Err() == nil {
				report(result.ID, result.Err)
			}
		}
		timer.Reset(interval)
	}
}
