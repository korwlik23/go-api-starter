package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/platform/jobs"
	"github.com/stretchr/testify/require"
)

func TestBackgroundJobsStopBeforeRunReturns(t *testing.T) {
	t.Parallel()

	started, finished := make(chan struct{}), false
	down := errors.New("server down")
	server, err := withBackgroundJobs(stubHTTPServer{run: func(context.Context) error {
		<-started
		return down
	}}, slog.New(slog.DiscardHandler), jobs.FuncJob{Name: "work", Handler: func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		finished = true
		return ctx.Err()
	}})
	require.NoError(t, err)
	require.ErrorIs(t, server.Run(context.Background()), down)
	require.True(t, finished)
}
