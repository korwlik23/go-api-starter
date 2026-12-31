// Package application exports and imports bundles.
package application

import (
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

const (
	keepFor       = 24 * time.Hour
	keepAtMost    = 20
	leaseDuration = 10 * time.Minute
	maxAttempts   = 3
)

var (
	ErrInvalidDependencies = errors.New("import_export: invalid dependencies")
	ErrDenied              = errors.New("import_export: a section needs another permission")
)

type Dependencies struct {
	// Sections are imported in this order: things that others refer to come first.
	Sections     []ports.Section
	Transfers    ports.TransferRepository
	Transactions database.Transactor
	Authorizer   ports.Authorizer
	Auditor      ports.Auditor
	NewID        func() (string, error)
	Now          func() time.Time
}

type Service struct{ Dependencies }

func NewService(dependencies Dependencies) (*Service, error) {
	if len(dependencies.Sections) == 0 || dependencies.Transfers == nil || dependencies.Transactions == nil ||
		dependencies.Authorizer == nil || dependencies.Auditor == nil || dependencies.NewID == nil || dependencies.Now == nil {
		return nil, ErrInvalidDependencies
	}
	return &Service{Dependencies: dependencies}, nil
}
