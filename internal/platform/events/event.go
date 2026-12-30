// Package events defines the domain events modules share without importing
// each other.
package events

import (
	"context"
	"errors"
	"time"
)

const (
	ContentPublished   = "content.published"
	ContentUnpublished = "content.unpublished"
	ContentDeleted     = "content.deleted"
	MediaFinalized     = "media.finalized"
	AccountCreated     = "account.created"
)

var ErrInvalidEvent = errors.New("events: invalid event")

// Event says that something happened to one subject of an account. Data holds
// ids only: subscribers read the current state, which may have moved on.
type Event struct {
	// ID stays the same when an event is delivered again. Subscribers use it to
	// ignore repeats.
	ID         string
	Name       string
	AccountID  string
	SubjectID  string
	Data       map[string]string
	OccurredAt time.Time
}

// Publisher records an event in the transaction carried by the context, so the
// event exists exactly when the change it describes was committed.
type Publisher interface {
	Publish(context.Context, Event) error
}

// Subscriber reacts to events after they are committed. Delivery is at least
// once and in no guaranteed order.
type Subscriber interface {
	ID() string
	Handles(name string) bool
	Handle(context.Context, Event) error
}
