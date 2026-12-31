package application

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

// MaximumEndpoints bounds the work one event can cause.
const MaximumEndpoints = 20

type ManageEndpointsDependencies struct {
	Endpoints    ports.EndpointRepository
	Transactions database.Transactor
	Auditor      Auditor
	Secrets      Secrets
	NewID        func() (string, error)
	Random       io.Reader
	Now          func() time.Time
	// AllowHTTP accepts plain http targets. For development only.
	AllowHTTP bool
}

type ManageEndpoints struct{ dependencies ManageEndpointsDependencies }

func NewManageEndpoints(dependencies ManageEndpointsDependencies) (*ManageEndpoints, error) {
	if dependencies.Endpoints == nil || dependencies.Transactions == nil || dependencies.Auditor == nil ||
		dependencies.Secrets == nil || dependencies.NewID == nil || dependencies.Random == nil || dependencies.Now == nil {
		return nil, ErrInvalidDependencies
	}
	return &ManageEndpoints{dependencies: dependencies}, nil
}

func (manage *ManageEndpoints) List(ctx context.Context) ([]domain.Endpoint, error) {
	return manage.dependencies.Endpoints.List(ctx)
}

// Create returns the signing secret, which cannot be read again.
func (manage *ManageEndpoints) Create(ctx context.Context, actor Actor, values domain.Values) (domain.Endpoint, string, error) {
	if err := checkTargetURL(values.URL, manage.dependencies.AllowHTTP); err != nil {
		return domain.Endpoint{}, "", err
	}
	id, err := manage.dependencies.NewID()
	if err != nil {
		return domain.Endpoint{}, "", err
	}
	endpoint, err := domain.NewEndpoint(id, values, manage.now())
	if err != nil {
		return domain.Endpoint{}, "", err
	}
	secret, sealed, err := manage.newSecret(id)
	if err != nil {
		return domain.Endpoint{}, "", err
	}
	endpoint.Secret = sealed
	endpoint, err = manage.change(ctx, actor, AuditEndpointCreated, func(ctx context.Context) (domain.Endpoint, error) {
		existing, err := manage.dependencies.Endpoints.List(ctx)
		if err != nil {
			return domain.Endpoint{}, err
		}
		if len(existing) >= MaximumEndpoints {
			return domain.Endpoint{}, ErrTooManyEndpoints
		}
		return endpoint, manage.dependencies.Endpoints.Create(ctx, endpoint)
	})
	if err != nil {
		return domain.Endpoint{}, "", err
	}
	return endpoint, secret, nil
}

func (manage *ManageEndpoints) Update(
	ctx context.Context, actor Actor, id string, values domain.Values, expectedVersion int64,
) (domain.Endpoint, error) {
	if err := checkTargetURL(values.URL, manage.dependencies.AllowHTTP); err != nil {
		return domain.Endpoint{}, err
	}
	return manage.change(ctx, actor, AuditEndpointUpdated, func(ctx context.Context) (domain.Endpoint, error) {
		current, err := manage.dependencies.Endpoints.Find(ctx, id)
		if err != nil {
			return domain.Endpoint{}, err
		}
		endpoint, err := current.Update(values, expectedVersion, manage.now())
		if err != nil {
			return domain.Endpoint{}, err
		}
		return endpoint, manage.dependencies.Endpoints.Update(ctx, endpoint, expectedVersion)
	})
}

// RotateSecret replaces the signing secret and returns the new one once.
func (manage *ManageEndpoints) RotateSecret(ctx context.Context, actor Actor, id string) (domain.Endpoint, string, error) {
	secret, sealed, err := manage.newSecret(id)
	if err != nil {
		return domain.Endpoint{}, "", err
	}
	endpoint, err := manage.change(ctx, actor, AuditSecretRotated, func(ctx context.Context) (domain.Endpoint, error) {
		current, err := manage.dependencies.Endpoints.Find(ctx, id)
		if err != nil {
			return domain.Endpoint{}, err
		}
		endpoint := current.WithSecret(sealed, manage.now())
		return endpoint, manage.dependencies.Endpoints.Update(ctx, endpoint, current.Version)
	})
	if err != nil {
		return domain.Endpoint{}, "", err
	}
	return endpoint, secret, nil
}

func (manage *ManageEndpoints) Delete(ctx context.Context, actor Actor, id string) error {
	_, err := manage.change(ctx, actor, AuditEndpointDeleted, func(ctx context.Context) (domain.Endpoint, error) {
		endpoint, err := manage.dependencies.Endpoints.Find(ctx, id)
		if err != nil {
			return domain.Endpoint{}, err
		}
		return endpoint, manage.dependencies.Endpoints.Delete(ctx, id)
	})
	return err
}

// change runs one write and its audit event in the same transaction.
func (manage *ManageEndpoints) change(
	ctx context.Context, actor Actor, action string, write func(context.Context) (domain.Endpoint, error),
) (domain.Endpoint, error) {
	if strings.TrimSpace(actor.UserID) == "" {
		return domain.Endpoint{}, ErrInvalidRequest
	}
	var endpoint domain.Endpoint
	err := manage.dependencies.Transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		var err error
		if endpoint, err = write(ctx); err != nil {
			return err
		}
		return manage.dependencies.Auditor.RecordWebhookEvent(ctx, AuditEvent{Action: action, Actor: actor, Endpoint: endpoint})
	})
	if err != nil {
		return domain.Endpoint{}, err
	}
	return endpoint, nil
}

func (manage *ManageEndpoints) newSecret(endpointID string) (string, domain.SealedSecret, error) {
	random := make([]byte, domain.SecretBytes)
	if _, err := io.ReadFull(manage.dependencies.Random, random); err != nil {
		return "", domain.SealedSecret{}, err
	}
	secret, err := domain.NewSecret(random)
	if err != nil {
		return "", domain.SealedSecret{}, err
	}
	sealed, err := manage.dependencies.Secrets.Seal(endpointID, secret)
	return secret, sealed, err
}

func (manage *ManageEndpoints) now() time.Time { return manage.dependencies.Now().UTC() }
