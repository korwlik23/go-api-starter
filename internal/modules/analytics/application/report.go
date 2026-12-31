package application

import (
	"context"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/analytics/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/analytics/ports"
)

const (
	MaximumReportDays = 366
	pagesInReport     = 20
)

type Report struct {
	From, To time.Time
	Total    int64
	// Days has one entry per day, also for days without views.
	Days  []ports.DayTotal
	Pages []ports.PageTotal
}

type ReadReport struct {
	views ports.Views
	now   func() time.Time
}

func NewReadReport(views ports.Views, now func() time.Time) (*ReadReport, error) {
	if views == nil || now == nil {
		return nil, ErrInvalidDependencies
	}
	return &ReadReport{views: views, now: now}, nil
}

// Execute reports the last days, today included. Without an account no site is
// public, so there is nothing to report.
func (read *ReadReport) Execute(ctx context.Context, accountID string, days int) (Report, error) {
	if days < 1 || days > MaximumReportDays {
		return Report{}, domain.ErrInvalidRange
	}
	to := startOfDay(read.now())
	report := Report{From: to.AddDate(0, 0, 1-days), To: to, Days: make([]ports.DayTotal, days)}
	for index := range report.Days {
		report.Days[index].Day = report.From.AddDate(0, 0, index)
	}
	if accountID == "" {
		return report, nil
	}
	period := ports.Range{AccountID: accountID, From: report.From, To: report.To}
	counted, err := read.views.Days(ctx, period)
	if err != nil {
		return Report{}, err
	}
	for _, day := range counted {
		index := int(startOfDay(day.Day).Sub(report.From) / (24 * time.Hour))
		if index >= 0 && index < days {
			report.Days[index].Views = day.Views
			report.Total += day.Views
		}
	}
	report.Pages, err = read.views.Pages(ctx, period, pagesInReport)
	return report, err
}
