package schedules

import (
	"context"
	"errors"
	"strings"
	"time"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
)

var errEndTimePassed = errors.New("the end time passed before the content was published")

// RunDue publishes content whose time has come and takes down content whose
// end time has passed. One schedule that cannot be stored does not stop the
// others.
func (service *Service) RunDue(ctx context.Context, input RunDueInput) (RunDueResult, error) {
	if service == nil || ctx == nil || input.Limit < 1 || input.Limit > 100 {
		return RunDueResult{}, ErrInvalidScheduleCommand
	}
	now := service.dependencies.Now().UTC()
	if now.IsZero() {
		return RunDueResult{}, ErrInvalidScheduleCommand
	}
	schedules, err := service.dependencies.Repository.ClaimDue(ctx, now, now.Add(service.dependencies.LeaseDuration), input.Limit)
	if err != nil {
		return RunDueResult{}, err
	}
	result := RunDueResult{Claimed: len(schedules)}
	var failures error
	for _, schedule := range schedules {
		outcome := service.execute(ctx, schedule, now)
		if err := service.store(ctx, schedule, outcome); err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		switch {
		case outcome.FailureReason == "":
			result.Succeeded++
		case outcome.State == publishingdomain.ScheduleFailed:
			result.Failed++
		default:
			result.Retried++
		}
	}
	return result, failures
}

func (service *Service) execute(
	ctx context.Context,
	schedule publishingdomain.PublicationSchedule,
	now time.Time,
) ports.ScheduleFinishCommand {
	outcome := ports.ScheduleFinishCommand{
		AccountID: schedule.AccountID, ScheduleID: schedule.ID, ExpectedAttempts: schedule.Attempts,
		Phase: schedule.Phase, State: publishingdomain.ScheduleSucceeded, FinishedAt: now,
	}
	takedown := schedule.Phase == publishingdomain.PhaseUnpublish
	if !takedown && schedule.UnpublishAt != nil && !now.Before(*schedule.UnpublishAt) {
		outcome.State, outcome.FailureReason = publishingdomain.ScheduleFailed, errEndTimePassed.Error()
		return outcome
	}
	err := service.dependencies.Executor.Execute(ctx, schedule)
	switch {
	case err == nil && !takedown && schedule.UnpublishAt != nil:
		outcome.State, outcome.NextPhase = publishingdomain.SchedulePending, publishingdomain.PhaseUnpublish
	case err == nil:
	case !takedown && schedule.Attempts >= service.dependencies.MaxAttempts:
		outcome.State, outcome.FailureReason = publishingdomain.ScheduleFailed, sanitizeFailure(err)
	default:
		// A takedown never gives up: its content is still public.
		next := now.Add(backoff(schedule.Attempts))
		outcome.State, outcome.FailureReason, outcome.NextAttemptAt = publishingdomain.SchedulePending, sanitizeFailure(err), &next
	}
	return outcome
}

func (service *Service) store(
	ctx context.Context,
	schedule publishingdomain.PublicationSchedule,
	outcome ports.ScheduleFinishCommand,
) error {
	action := "publishing.schedule.succeeded"
	switch {
	case outcome.FailureReason != "":
		action = "publishing.schedule.failed"
	case schedule.Phase == publishingdomain.PhaseUnpublish:
		action = "publishing.schedule.unpublished"
	}
	return service.runMutation(ctx, func(operationContext context.Context) error {
		if err := service.dependencies.Repository.Finish(operationContext, outcome); err != nil {
			return err
		}
		if action == "publishing.schedule.succeeded" {
			// The newest schedule decides when this content comes down.
			if err := service.dependencies.Repository.CancelTakedowns(operationContext, ports.CancelTakedownsCommand{
				AccountID: schedule.AccountID, TranslationID: schedule.TranslationID,
				ExceptID: schedule.ID, CanceledAt: outcome.FinishedAt,
			}); err != nil {
				return err
			}
		}
		return service.dependencies.Auditor.RecordScheduleChange(operationContext, ScheduleAuditEvent{
			AccountID: schedule.AccountID, Action: action, ScheduleID: schedule.ID,
			TranslationID: schedule.TranslationID, State: outcome.State, Attempts: schedule.Attempts,
		})
	})
}

func backoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > 6 {
		attempts = 6
	}
	return time.Duration(1<<uint(attempts-1)) * time.Minute
}

func sanitizeFailure(err error) string {
	value := strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(err.Error()))
	if value == "" {
		return "unknown failure"
	}
	if len(value) > 2000 {
		return strings.ToValidUTF8(value[:2000], "")
	}
	return value
}
