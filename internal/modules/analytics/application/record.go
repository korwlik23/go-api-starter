// Package application counts page views, reports them and forgets old ones.
package application

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/analytics/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/analytics/ports"
)

const maximumPagesPerDay = 2_000

var ErrInvalidDependencies = errors.New("analytics: invalid dependencies")

type RecordInput struct {
	AccountID, Locale, Path, Consent, UserAgent string
}

type RecordView struct {
	views ports.Views
	now   func() time.Time
}

func NewRecordView(views ports.Views, now func() time.Time) (*RecordView, error) {
	if views == nil || now == nil {
		return nil, ErrInvalidDependencies
	}
	return &RecordView{views: views, now: now}, nil
}

// Execute counts one view. The browser name is only looked at, never stored.
func (record *RecordView) Execute(ctx context.Context, input RecordInput) error {
	if input.Consent != domain.ConsentGranted {
		return domain.ErrConsentRequired
	}
	path, err := domain.NormalizePath(input.Path)
	if err != nil {
		return err
	}
	if domain.IsAutomated(input.UserAgent) {
		return nil
	}
	return record.views.Add(ctx, ports.View{
		AccountID: input.AccountID, Day: startOfDay(record.now()), Locale: input.Locale, Path: path,
	}, maximumPagesPerDay)
}

func startOfDay(at time.Time) time.Time { return at.UTC().Truncate(24 * time.Hour) }
