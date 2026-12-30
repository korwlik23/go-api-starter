package jobs

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoopRunsJobsAgainUntilStopped(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		runs, failures := 0, []string{}
		runner, err := NewRunner(FuncJob{Name: "work", Handler: func(context.Context) error {
			runs++
			switch runs {
			case 1:
				return errors.New("offline")
			case 2:
				panic("boom")
			}
			return nil
		}})
		require.NoError(t, err)
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			Loop(ctx, runner, time.Second, func(id string, err error) { failures = append(failures, id+": "+err.Error()) })
		}()
		time.Sleep(2500 * time.Millisecond)
		stop()
		<-done
		require.Equal(t, 3, runs, "at once, then every second")
		require.Equal(t, []string{"work: offline", "work: jobs: job panicked"}, failures)
	})
}
