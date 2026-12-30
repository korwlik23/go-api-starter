package app

import (
	"context"
	"testing"
	"time"

	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	schedulesapp "github.com/korwlik23/go-api-starter/internal/modules/publishing/application/schedules"
	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/stretchr/testify/require"
)

type auditRepositoryFake struct{ stored []auditdomain.Event }

func (fake *auditRepositoryFake) Append(_ context.Context, event auditdomain.Event) error {
	fake.stored = append(fake.stored, event)
	return nil
}

// The audit log accepts plain values only. It rejected every schedule, and the
// schedule was rolled back with it.
func TestScheduleChangesAreAcceptedByTheAuditLog(t *testing.T) {
	t.Parallel()

	repository := &auditRepositoryFake{}
	appender, err := auditapp.NewAppendEvent(auditapp.AppendDependencies{
		Repository: repository, NewID: newRuntimeID, Now: time.Now,
	})
	require.NoError(t, err)
	require.NoError(t, cmsAuditAdapter{appender: appender}.RecordScheduleChange(context.Background(), schedulesapp.ScheduleAuditEvent{
		AccountID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", Action: "publishing.schedule.succeeded",
		ScheduleID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67587", State: publishingdomain.ScheduleSucceeded, Attempts: 1,
	}))
	require.Len(t, repository.stored, 1)
}
