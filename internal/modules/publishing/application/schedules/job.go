package schedules

import (
	"context"
	"errors"
	"fmt"
)

// ErrScheduleRunFailed reports schedules that failed or will be tried again.
var ErrScheduleRunFailed = errors.New("publishing: scheduled changes failed")

// WorkerJob adapts the publishing scheduler to the platform job runner. The
// application bootstrap supplies the configured Service and limit.
type WorkerJob struct {
	Service *Service
	Limit   int
}

func (job WorkerJob) ID() string { return "publishing.schedule.process" }

func (job WorkerJob) Run(ctx context.Context) error {
	if job.Service == nil || job.Limit < 1 {
		return ErrInvalidScheduleService
	}
	result, err := job.Service.RunDue(ctx, RunDueInput{Limit: job.Limit})
	if failed := result.Failed + result.Retried; failed > 0 {
		err = errors.Join(err, fmt.Errorf("%w: %d", ErrScheduleRunFailed, failed))
	}
	return err
}
