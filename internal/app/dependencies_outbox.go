package app

import (
	"time"

	operationsgorm "github.com/korwlik23/go-api-starter/internal/modules/operations/adapters/gorm"
	operationsapp "github.com/korwlik23/go-api-starter/internal/modules/operations/application"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

// eventOutbox stores events with the change they describe and delivers them
// afterwards.
type eventOutbox struct {
	repository *operationsgorm.OutboxRepository
	publisher  events.Publisher
}

func buildEventOutbox(connections database.ConnectionProvider) (eventOutbox, error) {
	repository, err := operationsgorm.NewOutboxRepository(connections)
	if err != nil {
		return eventOutbox{}, err
	}
	publisher, err := operationsapp.NewPublishEvent(repository, newRuntimeID, time.Now)
	if err != nil {
		return eventOutbox{}, err
	}
	return eventOutbox{repository: repository, publisher: publisher}, nil
}

// dispatcher delivers events to the subscribers of the enabled modules. With no
// subscriber, events are marked done and removed after the retention time.
func (outbox eventOutbox) dispatcher(subscribers ...events.Subscriber) (*operationsapp.DispatchEvents, error) {
	return operationsapp.NewDispatchEvents(outbox.repository, time.Now, subscribers...)
}
