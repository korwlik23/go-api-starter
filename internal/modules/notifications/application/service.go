package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/notifications/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/notifications/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

var ErrInvalidService = errors.New("notifications: invalid service")

// Service works on the notifications of one user. The route guard checks the
// permission within the account; every query here is limited to that user.
type Service struct {
	repository   ports.Repository
	transactions database.Transactor
	now          func() time.Time
}

func NewService(repository ports.Repository, transactions database.Transactor) (*Service, error) {
	if repository == nil {
		return nil, ErrInvalidService
	}
	return &Service{repository: repository, transactions: transactions, now: time.Now}, nil
}

func (service *Service) List(ctx context.Context, actorUserID string, limit int) ([]domain.Notification, error) {
	if err := service.check(ctx, actorUserID); err != nil {
		return nil, err
	}
	return service.repository.ListForUser(ctx, actorUserID, limit)
}

func (service *Service) MarkRead(ctx context.Context, actorUserID, notificationID string) error {
	if err := service.check(ctx, actorUserID); err != nil {
		return err
	}
	if err := service.transactionsOr(ctx, func(operationContext context.Context) error {
		current, err := service.repository.FindForUser(operationContext, actorUserID, notificationID)
		if err != nil {
			return err
		}
		if err := current.MarkRead(service.now().UTC()); err != nil {
			return err
		}
		return service.repository.MarkRead(operationContext, actorUserID, notificationID, current)
	}); err != nil {
		return err
	}
	return nil
}

func (service *Service) MarkAllRead(ctx context.Context, actorUserID string) error {
	if err := service.check(ctx, actorUserID); err != nil {
		return err
	}
	now := service.now().UTC()
	return service.transactionsOr(ctx, func(operationContext context.Context) error {
		return service.repository.MarkAllRead(operationContext, actorUserID, domain.Notification{ReadAt: &now})
	})
}

func (service *Service) transactionsOr(ctx context.Context, operation func(context.Context) error) error {
	if service == nil || ctx == nil || operation == nil {
		return ErrInvalidService
	}
	if service.transactions != nil {
		return service.transactions.WithinTransaction(ctx, operation)
	}
	return operation(ctx)
}

func (service *Service) check(ctx context.Context, userID string) error {
	if service == nil || ctx == nil || strings.TrimSpace(userID) == "" {
		return ErrInvalidService
	}
	return nil
}
