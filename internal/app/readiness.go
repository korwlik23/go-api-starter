package app

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/korwlik23/go-api-starter/internal/modular"
	operationsapp "github.com/korwlik23/go-api-starter/internal/modules/operations/application"
	"github.com/korwlik23/go-api-starter/internal/modules/operations/ports"
)

var errModuleProjectionUnavailable = errors.New(
	"app: module projection unavailable",
)

type moduleProjectionReader interface {
	CurrentSnapshot(context.Context) (ports.ReconcileSnapshot, error)
}

func newModuleProjectionProbe(
	registry *modular.Registry,
	enabled map[string]bool,
	reader moduleProjectionReader,
) (func(context.Context) error, error) {
	if registry == nil || reader == nil {
		return nil, errModuleProjectionUnavailable
	}
	if _, err := modular.ProjectState(registry, enabled); err != nil {
		return nil, errModuleProjectionUnavailable
	}
	probe := &projectionProbe{reader: reader}
	probe.verify = func(snapshot ports.ReconcileSnapshot) error {
		return operationsapp.VerifyProjection(registry, enabled, snapshot)
	}
	return probe.check, nil
}

// projectionProbe checks that the database was migrated for this release. The
// first check, at startup, must match exactly.
type projectionProbe struct {
	reader   moduleProjectionReader
	verify   func(ports.ReconcileSnapshot) error
	verified atomic.Int64
}

func (probe *projectionProbe) check(ctx context.Context) error {
	if ctx == nil {
		return errModuleProjectionUnavailable
	}
	snapshot, err := probe.reader.CurrentSnapshot(ctx)
	if err != nil {
		return errModuleProjectionUnavailable
	}
	if err := probe.verify(snapshot); err != nil {
		// A newer release has migrated and is about to replace this one. Failing
		// here would take the site down until the new one is ready.
		if verified := probe.verified.Load(); verified > 0 && snapshot.Revision > verified {
			return nil
		}
		return errModuleProjectionUnavailable
	}
	probe.verified.Store(snapshot.Revision)
	return nil
}
