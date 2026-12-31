package application

import (
	"context"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/analytics/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/analytics/ports"
	"github.com/stretchr/testify/require"
)

const browser = "Mozilla/5.0 (Windows NT 10.0) Chrome/140.0 Safari/537.36"

var today = time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)

// now is 11 January in Bangkok and still 10 January in UTC.
func now() time.Time { return time.Date(2027, 1, 11, 2, 0, 0, 0, time.FixedZone("ICT", 7*3600)) }

type fakeViews struct {
	added  []ports.View
	days   []ports.DayTotal
	period ports.Range
	before []time.Time
	left   int64
}

func (views *fakeViews) Add(_ context.Context, view ports.View, _ int64) error {
	views.added = append(views.added, view)
	return nil
}

func (views *fakeViews) Days(_ context.Context, period ports.Range) ([]ports.DayTotal, error) {
	views.period = period
	return views.days, nil
}

func (views *fakeViews) Pages(context.Context, ports.Range, int) ([]ports.PageTotal, error) {
	return []ports.PageTotal{{Locale: "th", Path: "/", Views: 5}}, nil
}

func (views *fakeViews) DeleteBefore(_ context.Context, day time.Time, limit int) (int64, error) {
	views.before = append(views.before, day)
	deleted := min(views.left, int64(limit))
	views.left -= deleted
	return deleted, nil
}

func TestRecordViewCountsOnlyPeopleWhoAgreed(t *testing.T) {
	views := &fakeViews{}
	record, err := NewRecordView(views, now)
	require.NoError(t, err)
	input := RecordInput{AccountID: "a", Locale: "th", Path: "/about?ref=mail", Consent: "granted", UserAgent: browser}

	for _, consent := range []string{"", "denied", "GRANTED"} {
		refused := input
		refused.Consent = consent
		require.ErrorIs(t, record.Execute(t.Context(), refused), domain.ErrConsentRequired)
	}
	bot := input
	bot.UserAgent = "Googlebot/2.1"
	require.NoError(t, record.Execute(t.Context(), bot))
	require.Empty(t, views.added)

	require.NoError(t, record.Execute(t.Context(), input))
	require.Equal(t, []ports.View{{AccountID: "a", Day: today, Locale: "th", Path: "/about"}}, views.added)
}

func TestReadReportFillsDaysWithoutViews(t *testing.T) {
	views := &fakeViews{days: []ports.DayTotal{{Day: today.AddDate(0, 0, -2), Views: 3}, {Day: today, Views: 2}}}
	read, err := NewReadReport(views, now)
	require.NoError(t, err)

	report, err := read.Execute(t.Context(), "a", 3)
	require.NoError(t, err)
	require.Equal(t, int64(5), report.Total)
	require.Equal(t, []ports.DayTotal{
		{Day: today.AddDate(0, 0, -2), Views: 3}, {Day: today.AddDate(0, 0, -1)}, {Day: today, Views: 2},
	}, report.Days)
	require.Len(t, report.Pages, 1)
	require.Equal(t, ports.Range{AccountID: "a", From: today.AddDate(0, 0, -2), To: today}, views.period)

	for _, days := range []int{0, -1, 367} {
		_, err = read.Execute(t.Context(), "a", days)
		require.ErrorIs(t, err, domain.ErrInvalidRange)
	}
	report, err = read.Execute(t.Context(), "", 7)
	require.NoError(t, err)
	require.Len(t, report.Days, 7)
	require.Zero(t, report.Total)
}

func TestForgetOldViewsKeepsTheRetentionAndRests(t *testing.T) {
	views := &fakeViews{left: 1_500}
	clock := now()
	job, err := NewForgetOldViews(views, 30, func() time.Time { return clock })
	require.NoError(t, err)

	require.NoError(t, job.Run(t.Context()))
	require.Zero(t, views.left)
	require.Equal(t, today.AddDate(0, 0, -29), views.before[0], "30 days are kept, today included")
	calls := len(views.before)
	require.NoError(t, job.Run(t.Context()))
	require.Len(t, views.before, calls, "it rests for an hour")
	clock = clock.Add(forgetEvery)
	require.NoError(t, job.Run(t.Context()))
	require.Len(t, views.before, calls+1)
}
