package httpserver

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

const metricsTimeout = 10 * time.Second

type Runner interface {
	Run(context.Context) error
}

type metricsRunner struct {
	api    Runner
	server *http.Server
}

// WithMetrics serves GET /metrics on its own address for as long as the API
// runs, so the numbers never share a port with public traffic.
func WithMetrics(api Runner, address string, metrics http.Handler) Runner {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics)
	return &metricsRunner{api: api, server: &http.Server{
		Addr: address, Handler: mux,
		ReadHeaderTimeout: metricsTimeout, ReadTimeout: metricsTimeout, WriteTimeout: metricsTimeout,
	}}
}

func (runner *metricsRunner) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", runner.server.Addr)
	if err != nil {
		return fmt.Errorf("metrics listener: %w", err)
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = runner.server.Serve(listener)
	}()
	defer func() {
		_ = runner.server.Close()
		<-stopped
	}()
	return runner.api.Run(ctx)
}
