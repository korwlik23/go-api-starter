package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/jobs"
)

const backgroundInterval = 5 * time.Second

type backgroundServer struct {
	server HTTPServer
	runner *jobs.Runner
	logger *slog.Logger
}

// withBackgroundJobs runs jobs for as long as the API serves requests. Every
// API instance runs them, so a job must be safe to run twice at once.
func withBackgroundJobs(server HTTPServer, logger *slog.Logger, work ...jobs.Job) (HTTPServer, error) {
	runner, err := jobs.NewRunner(work...)
	if err != nil {
		return nil, err
	}
	return backgroundServer{server: server, runner: runner, logger: logger}, nil
}

func (background backgroundServer) Run(ctx context.Context) error {
	jobContext, stop := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		jobs.Loop(jobContext, background.runner, backgroundInterval, func(id string, err error) {
			background.logger.Error("background job failed", slog.String("job", id), slog.String("error", err.Error()))
		})
	}()
	// The database closes after Run, so a job must not outlive it.
	defer func() {
		stop()
		<-stopped
	}()
	return background.server.Run(ctx)
}
