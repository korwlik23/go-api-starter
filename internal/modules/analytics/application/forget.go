package application

import (
	"context"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/analytics/ports"
)

const (
	forgetEvery = time.Hour
	forgetBatch = 1_000
)

// ForgetOldViews is the background job that deletes days past the retention.
type ForgetOldViews struct {
	views     ports.Views
	retention int
	now       func() time.Time
	nextRun   time.Time
}

func NewForgetOldViews(views ports.Views, retentionDays int, now func() time.Time) (*ForgetOldViews, error) {
	if views == nil || retentionDays < 1 || now == nil {
		return nil, ErrInvalidDependencies
	}
	return &ForgetOldViews{views: views, retention: retentionDays, now: now}, nil
}

func (*ForgetOldViews) ID() string { return "analytics.forget_old_views" }

// Run is called by one loop at a time. It deletes in batches so that no
// statement holds locks for long.
func (job *ForgetOldViews) Run(ctx context.Context) error {
	if job.now().Before(job.nextRun) {
		return nil
	}
	oldest := startOfDay(job.now()).AddDate(0, 0, 1-job.retention)
	for ctx.Err() == nil {
		deleted, err := job.views.DeleteBefore(ctx, oldest, forgetBatch)
		if err != nil {
			return err
		}
		if deleted < forgetBatch {
			job.nextRun = job.now().Add(forgetEvery)
			return nil
		}
	}
	return nil
}
