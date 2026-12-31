// Package application holds the webhook use cases. Permission checks sit on the
// routes; storage, encryption, sending and audit arrive as interfaces.
package application

import (
	"context"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
)

var (
	ErrInvalidDependencies = errors.New("webhooks: invalid dependencies")
	ErrInvalidRequest      = errors.New("webhooks: invalid request")
	ErrInvalidTarget       = errors.New("webhooks: target url is not allowed")
	ErrTooManyEndpoints    = errors.New("webhooks: too many endpoints")
	ErrEndpointDisabled    = errors.New("webhooks: endpoint is disabled")
)

const (
	AuditEndpointCreated  = "webhooks.endpoint.created"
	AuditEndpointUpdated  = "webhooks.endpoint.updated"
	AuditEndpointDeleted  = "webhooks.endpoint.deleted"
	AuditSecretRotated    = "webhooks.secret.rotated"
	AuditEndpointDisabled = "webhooks.endpoint.disabled"
)

// Actor identifies who is making a change, for the audit trail. The system has
// no user id.
type Actor struct {
	UserID    string
	RequestID string
}

type AuditEvent struct {
	Action   string
	Actor    Actor
	Endpoint domain.Endpoint
}

// Auditor appends audit events inside the caller's transaction.
type Auditor interface {
	RecordWebhookEvent(context.Context, AuditEvent) error
}

// Secrets encrypts signing secrets, each bound to its endpoint.
type Secrets interface {
	Seal(endpointID, secret string) (domain.SealedSecret, error)
	Open(endpointID string, sealed domain.SealedSecret) (string, error)
}
