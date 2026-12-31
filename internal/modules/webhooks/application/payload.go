package application

import (
	"encoding/json"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

// payload is the body receivers get. It holds ids only, so a receiver reads the
// current state through the API with its own access rights.
type payload struct {
	ID        string            `json:"id"`
	Type      string            `json:"type"`
	Timestamp time.Time         `json:"timestamp"`
	AccountID string            `json:"account_id,omitempty"`
	SubjectID string            `json:"subject_id,omitempty"`
	Data      map[string]string `json:"data"`
}

func encodePayload(event events.Event) ([]byte, error) {
	data := event.Data
	if data == nil {
		data = map[string]string{}
	}
	return json.Marshal(payload{
		ID: event.ID, Type: event.Name, Timestamp: event.OccurredAt.UTC(),
		AccountID: event.AccountID, SubjectID: event.SubjectID, Data: data,
	})
}
