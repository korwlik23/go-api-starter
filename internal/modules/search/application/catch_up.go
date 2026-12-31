package application

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
)

const (
	outdatedPerBatch = 50
	batchesPerRun    = 20
	idlePause        = 15 * time.Second
)

// CatchUp indexes whatever the index does not hold yet: content from before the
// module was turned on, saved drafts, and everything after a rebuild request.
type CatchUp struct {
	sync      *SyncContent
	state     ports.IndexState
	now       func() time.Time
	idleUntil time.Time
}

func NewCatchUp(sync *SyncContent, state ports.IndexState, now func() time.Time) (*CatchUp, error) {
	if sync == nil || state == nil || now == nil {
		return nil, ErrInvalidDependencies
	}
	return &CatchUp{sync: sync, state: state, now: now}, nil
}

func (*CatchUp) ID() string { return "search.catch_up" }

// Run is called by one loop at a time. Other API instances may do the same work;
// SyncContent makes that harmless.
func (job *CatchUp) Run(ctx context.Context) error {
	if job.now().Before(job.idleUntil) {
		return nil
	}
	for range batchesPerRun {
		if ctx.Err() != nil {
			return nil
		}
		outdated, err := job.state.Outdated(ctx, outdatedPerBatch)
		if err != nil {
			return err
		}
		var failures error
		for _, ref := range outdated {
			if ctx.Err() != nil {
				return nil
			}
			failures = errors.Join(failures, job.sync.Execute(ctx, ref))
		}
		if failures != nil || len(outdated) < outdatedPerBatch {
			// Content that failed is still outdated and is tried again after the pause.
			job.idleUntil = job.now().Add(idlePause)
			return failures
		}
	}
	return nil
}
