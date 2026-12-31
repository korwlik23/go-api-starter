package app

import (
	"context"
	"errors"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modules/operations/ports"
	"github.com/stretchr/testify/require"
)

func TestModuleProjectionProbeFailsClosed(t *testing.T) {
	t.Parallel()

	registry, err := Modules()
	require.NoError(t, err)
	enabled, err := enabledModuleConfiguration(registry, nil)
	require.NoError(t, err)

	reader := &projectionReaderFake{
		snapshot: ports.ReconcileSnapshot{
			Revision:     1,
			CatalogEpoch: 1,
		},
	}
	probe, err := newModuleProjectionProbe(registry, enabled, reader)
	require.NoError(t, err)
	require.Error(t, probe(context.Background()))

	privateFailure := errors.New("private database failure")
	reader.err = privateFailure
	require.ErrorIs(t, probe(context.Background()), errModuleProjectionUnavailable)
	require.NotErrorIs(t, probe(context.Background()), privateFailure)
}

func TestModuleProjectionProbeAcceptsOnlyNewerRevisionsOnceVerified(t *testing.T) {
	t.Parallel()

	reader := &projectionReaderFake{snapshot: ports.ReconcileSnapshot{Revision: 5, CatalogEpoch: 1}}
	matches := true
	probe := projectionProbe{reader: reader, verify: func(ports.ReconcileSnapshot) error {
		if matches {
			return nil
		}
		return errors.New("drift")
	}}
	matches = false
	require.Error(t, probe.check(t.Context()), "never verified")
	matches = true
	require.NoError(t, probe.check(t.Context()))
	matches = false
	require.Error(t, probe.check(t.Context()), "same revision, other content")
	reader.snapshot.Revision = 4
	require.Error(t, probe.check(t.Context()), "restored from an older backup")
	reader.snapshot.Revision = 6
	require.NoError(t, probe.check(t.Context()), "a newer release migrated")
}

type projectionReaderFake struct {
	snapshot ports.ReconcileSnapshot
	err      error
}

func (reader *projectionReaderFake) CurrentSnapshot(
	context.Context,
) (ports.ReconcileSnapshot, error) {
	return reader.snapshot, reader.err
}
