package schedules

import (
	"context"
	"errors"
	"testing"
	"time"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
	"github.com/stretchr/testify/require"
)

func TestPublishingWithAnEndTimeWaitsForTheTakedown(t *testing.T) {
	t.Parallel()

	repository := &scheduleRepositoryFake{due: []publishingdomain.PublicationSchedule{dueSchedule(publishingdomain.PhasePublish, time.Hour, 0)}}
	service := newScheduleService(t, repository, &scheduleExecutorFake{}, &scheduleAuditorFake{})
	_, err := service.RunDue(context.Background(), RunDueInput{Limit: 10})
	require.NoError(t, err)
	require.Equal(t, publishingdomain.SchedulePending, repository.finished.State)
	require.Equal(t, publishingdomain.PhasePublish, repository.finished.Phase)
	require.Equal(t, publishingdomain.PhaseUnpublish, repository.finished.NextPhase)
	require.Equal(t, scheduleTranslationID, repository.superseded)
}

func TestContentIsNotPublishedAfterItsEndTime(t *testing.T) {
	t.Parallel()

	repository := &scheduleRepositoryFake{due: []publishingdomain.PublicationSchedule{dueSchedule(publishingdomain.PhasePublish, 0, 0)}}
	executor := &scheduleExecutorFake{}
	service := newScheduleService(t, repository, executor, &scheduleAuditorFake{})
	result, err := service.RunDue(context.Background(), RunDueInput{Limit: 10})
	require.NoError(t, err)
	require.Zero(t, executor.calls)
	require.Equal(t, 1, result.Failed)
	require.Equal(t, publishingdomain.ScheduleFailed, repository.finished.State)
	require.Contains(t, repository.finished.FailureReason, "end time")
}

func TestTakedownFinishesOrKeepsRetrying(t *testing.T) {
	t.Parallel()

	repository := &scheduleRepositoryFake{due: []publishingdomain.PublicationSchedule{dueSchedule(publishingdomain.PhaseUnpublish, 0, 0)}}
	auditor := &scheduleAuditorFake{}
	service := newScheduleService(t, repository, &scheduleExecutorFake{}, auditor)
	_, err := service.RunDue(context.Background(), RunDueInput{Limit: 10})
	require.NoError(t, err)
	require.Equal(t, publishingdomain.ScheduleSucceeded, repository.finished.State)
	require.Empty(t, repository.finished.NextPhase)
	require.Equal(t, "publishing.schedule.unpublished", auditor.event.Action)

	repository.due = []publishingdomain.PublicationSchedule{dueSchedule(publishingdomain.PhaseUnpublish, 0, 50)}
	service = newScheduleService(t, repository, &scheduleExecutorFake{err: errors.New("offline")}, auditor)
	_, err = service.RunDue(context.Background(), RunDueInput{Limit: 10})
	require.NoError(t, err)
	require.Equal(t, publishingdomain.SchedulePending, repository.finished.State, "content must not stay public because of an outage")
	require.Equal(t, scheduleNow().Add(32*time.Minute), *repository.finished.NextAttemptAt)
}

func TestOneBrokenScheduleDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()

	repository := &scheduleRepositoryFake{
		finishErr: ports.ErrScheduleConflict,
		due: []publishingdomain.PublicationSchedule{
			dueSchedule(publishingdomain.PhasePublish, time.Hour, 0), dueSchedule(publishingdomain.PhasePublish, time.Hour, 0),
		},
	}
	executor := &scheduleExecutorFake{}
	service := newScheduleService(t, repository, executor, &scheduleAuditorFake{})
	_, err := service.RunDue(context.Background(), RunDueInput{Limit: 10})
	require.ErrorIs(t, err, ports.ErrScheduleConflict)
	require.Equal(t, 2, executor.calls)
}

func TestWorkerJobReportsFailedRuns(t *testing.T) {
	t.Parallel()

	repository := &scheduleRepositoryFake{due: []publishingdomain.PublicationSchedule{dueSchedule(publishingdomain.PhasePublish, time.Hour, 0)}}
	service := newScheduleService(t, repository, &scheduleExecutorFake{err: errors.New("offline")}, &scheduleAuditorFake{})
	require.ErrorIs(t, WorkerJob{Service: service, Limit: 10}.Run(context.Background()), ErrScheduleRunFailed)
}

func dueSchedule(phase publishingdomain.SchedulePhase, untilEnd time.Duration, attempts int) publishingdomain.PublicationSchedule {
	end := scheduleNow().Add(untilEnd)
	return publishingdomain.PublicationSchedule{
		ID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67582", AccountID: scheduleAccountID,
		TranslationID: scheduleTranslationID, PublishAt: scheduleNow().Add(-time.Hour), UnpublishAt: &end,
		ExpectedVersion: 2, IdempotencyKey: "schedule-key", State: publishingdomain.ScheduleLeased,
		Phase: phase, Attempts: attempts,
	}
}
