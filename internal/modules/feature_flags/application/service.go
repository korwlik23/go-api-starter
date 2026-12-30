// Package application holds the feature flag use cases. Permission checks sit
// on the routes; storage and audit arrive as interfaces.
package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

var (
	ErrInvalidDependencies = errors.New("feature_flags: invalid dependencies")
	ErrInvalidRequest      = errors.New("feature_flags: invalid request")
)

const (
	// Audit actions allow no underscore, so the module ID is written "featureflags".
	AuditFlagCreated = "featureflags.flag.created"
	AuditFlagUpdated = "featureflags.flag.updated"
	AuditFlagDeleted = "featureflags.flag.deleted"
)

// Auditor appends audit events inside the caller's transaction.
type Auditor interface {
	RecordFlagEvent(ctx context.Context, event FlagAuditEvent) error
}

// FlagAuditEvent carries the flag as it stands after the change, or as it was
// when deleted.
type FlagAuditEvent struct {
	Action      string
	ActorUserID string
	RequestID   string
	Flag        domain.Flag
}

type Dependencies struct {
	Repository   ports.Repository
	Transactions database.Transactor
	Auditor      Auditor
	Now          func() time.Time
}

// Actor identifies who is making a change, for the audit trail.
type Actor struct {
	UserID    string
	RequestID string
}

type Service struct{ dependencies Dependencies }

func NewService(dependencies Dependencies) (*Service, error) {
	if dependencies.Repository == nil || dependencies.Transactions == nil ||
		dependencies.Auditor == nil || dependencies.Now == nil {
		return nil, ErrInvalidDependencies
	}
	return &Service{dependencies: dependencies}, nil
}

func (service *Service) List(ctx context.Context) ([]domain.Flag, error) {
	return service.dependencies.Repository.List(ctx)
}

// ListPublic returns only the flags an anonymous visitor may see.
func (service *Service) ListPublic(ctx context.Context) ([]domain.Flag, error) {
	flags, err := service.dependencies.Repository.List(ctx)
	if err != nil {
		return nil, err
	}
	public := make([]domain.Flag, 0, len(flags))
	for _, flag := range flags {
		if flag.Public {
			public = append(public, flag)
		}
	}
	return public, nil
}

// Evaluate decides every flag for one signed-in user.
func (service *Service) Evaluate(ctx context.Context, userID string) (map[string]bool, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, ErrInvalidRequest
	}
	flags, err := service.dependencies.Repository.List(ctx)
	if err != nil {
		return nil, err
	}
	decisions := make(map[string]bool, len(flags))
	for _, flag := range flags {
		decisions[flag.Key] = flag.EnabledFor(userID)
	}
	return decisions, nil
}

func (service *Service) Create(ctx context.Context, actor Actor, key string, values domain.Values) (domain.Flag, error) {
	return service.change(ctx, actor, AuditFlagCreated, func(ctx context.Context) (domain.Flag, error) {
		flag, err := domain.NewFlag(key, values, service.dependencies.Now().UTC())
		if err != nil {
			return domain.Flag{}, err
		}
		return flag, service.dependencies.Repository.Create(ctx, flag)
	})
}

func (service *Service) Update(ctx context.Context, actor Actor, key string, values domain.Values, expectedVersion int64) (domain.Flag, error) {
	return service.change(ctx, actor, AuditFlagUpdated, func(ctx context.Context) (domain.Flag, error) {
		current, err := service.dependencies.Repository.Find(ctx, key)
		if err != nil {
			return domain.Flag{}, err
		}
		flag, err := current.Update(values, expectedVersion, service.dependencies.Now().UTC())
		if err != nil {
			return domain.Flag{}, err
		}
		return flag, service.dependencies.Repository.Update(ctx, flag, expectedVersion)
	})
}

func (service *Service) Delete(ctx context.Context, actor Actor, key string) error {
	_, err := service.change(ctx, actor, AuditFlagDeleted, func(ctx context.Context) (domain.Flag, error) {
		flag, err := service.dependencies.Repository.Find(ctx, key)
		if err != nil {
			return domain.Flag{}, err
		}
		return flag, service.dependencies.Repository.Delete(ctx, key)
	})
	return err
}

// change runs one write and its audit event in the same transaction.
func (service *Service) change(
	ctx context.Context,
	actor Actor,
	action string,
	write func(context.Context) (domain.Flag, error),
) (domain.Flag, error) {
	if strings.TrimSpace(actor.UserID) == "" {
		return domain.Flag{}, ErrInvalidRequest
	}
	var flag domain.Flag
	err := service.dependencies.Transactions.WithinTransaction(ctx, func(transactionContext context.Context) error {
		var err error
		if flag, err = write(transactionContext); err != nil {
			return err
		}
		return service.dependencies.Auditor.RecordFlagEvent(transactionContext, FlagAuditEvent{
			Action: action, ActorUserID: actor.UserID, RequestID: actor.RequestID, Flag: flag,
		})
	})
	if err != nil {
		return domain.Flag{}, err
	}
	return flag, nil
}
