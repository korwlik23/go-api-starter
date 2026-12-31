package domain

import (
	"errors"
	"time"
)

type Kind string

const (
	KindExport Kind = "export"
	KindImport Kind = "import"
)

type Status string

const (
	// StatusReviewed is an import that waits for a person to confirm its report.
	StatusReviewed Status = "reviewed"
	StatusQueued   Status = "queued"
	StatusRunning  Status = "running"
	StatusDone     Status = "done"
	StatusFailed   Status = "failed"
)

var (
	ErrTransferNotFound = errors.New("import_export: transfer not found")
	ErrTransferState    = errors.New("import_export: transfer is not in the right state")
	ErrTooManyTransfers = errors.New("import_export: too many recent transfers")
)

// Actor is the person a transfer acts for.
type Actor struct {
	UserID    string
	AccountID string
	RequestID string
}

type Transfer struct {
	ID        string
	Actor     Actor
	Kind      Kind
	Status    Status
	Overwrite bool
	// Bundle is empty in lists.
	Bundle    []byte
	Checksum  string
	Report    Report
	Failure   string
	Attempts  int
	CreatedAt time.Time
	UpdatedAt time.Time
	ExpiresAt time.Time
}
