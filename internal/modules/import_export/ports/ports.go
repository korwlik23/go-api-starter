// Package ports holds what a transfer needs from the rest of the application.
package ports

import (
	"context"
	"encoding/json"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
)

// Section moves one kind of thing. Entries use names, never the IDs of an
// installation.
type Section interface {
	Name() string
	ReadPermission() string
	WritePermission() string
	Export(ctx context.Context, actor domain.Actor) ([]json.RawMessage, error)
	// Compare tells what an import would do. It changes nothing.
	Compare(ctx context.Context, actor domain.Actor, entry json.RawMessage) (domain.ReportItem, error)
	// Apply creates or overwrites. It runs in a transaction with Compare.
	Apply(ctx context.Context, actor domain.Actor, entry json.RawMessage) error
}

// Problem is an error that belongs to one entry and becomes its note.
type Problem string

func (problem Problem) Error() string { return "import_export: " + string(problem) }

type TransferRepository interface {
	Create(ctx context.Context, transfer domain.Transfer) error
	Count(ctx context.Context, accountID string) (int64, error)
	List(ctx context.Context, accountID string, kind domain.Kind, limit int) ([]domain.Transfer, error)
	Find(ctx context.Context, accountID string, kind domain.Kind, id string) (domain.Transfer, error)
	// Confirm queues a reviewed import. It answers false when it is no longer waiting.
	Confirm(ctx context.Context, id string, actor domain.Actor, overwrite bool, now time.Time) (bool, error)
	// Claim takes the next queued transfer, or one whose worker stopped.
	Claim(ctx context.Context, now, leaseUntil time.Time) (*domain.Transfer, error)
	// Finish answers false when another worker has taken the transfer since.
	Finish(ctx context.Context, transfer domain.Transfer) (bool, error)
	DeleteExpired(ctx context.Context, now time.Time) error
}

type Authorizer interface {
	Allowed(ctx context.Context, actor domain.Actor, permission string) (bool, error)
}

type Auditor interface {
	RecordTransfer(ctx context.Context, action string, transfer domain.Transfer) error
}
