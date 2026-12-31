package application

import (
	"context"

	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

type ManageIndex struct {
	state        ports.IndexState
	transactions database.Transactor
	auditor      Auditor
}

func NewManageIndex(state ports.IndexState, transactions database.Transactor, auditor Auditor) (*ManageIndex, error) {
	if state == nil || transactions == nil || auditor == nil {
		return nil, ErrInvalidDependencies
	}
	return &ManageIndex{state: state, transactions: transactions, auditor: auditor}, nil
}

func (manage *ManageIndex) Status(ctx context.Context) (ports.Summary, error) {
	return manage.state.Summary(ctx)
}

// Rebuild asks for all content to be indexed again. CatchUp does the work in the
// background, and searches keep working meanwhile.
func (manage *ManageIndex) Rebuild(ctx context.Context, actor Actor) error {
	if actor.UserID == "" {
		return ErrInvalidDependencies
	}
	return manage.transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := manage.state.Expire(ctx); err != nil {
			return err
		}
		return manage.auditor.RecordSearchEvent(ctx, AuditEvent{Action: AuditIndexRebuild, Actor: actor})
	})
}
