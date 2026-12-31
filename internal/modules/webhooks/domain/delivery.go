package domain

import "time"

// TestEvent is sent on request only; endpoints do not subscribe to it.
const TestEvent = "webhook.test"

// MaximumAttempts spreads the retries over about eight and a half hours.
const MaximumAttempts = 10

type DeliveryState string

const (
	DeliveryPending   DeliveryState = "pending"
	DeliverySucceeded DeliveryState = "succeeded"
	DeliveryFailed    DeliveryState = "failed"
)

// Failure says why an attempt failed without repeating network details, which
// could describe the internal network.
type Failure string

const (
	FailureNone       Failure = ""
	FailureStatus     Failure = "http_status"
	FailureTimeout    Failure = "timeout"
	FailureConnection Failure = "connection_failed"
	FailureAddress    Failure = "address_not_allowed"
	FailureSecret     Failure = "secret_unavailable"
)

// Outcome is the result of one attempt.
type Outcome struct {
	// StatusCode is 0 when no response arrived.
	StatusCode   int
	Latency      time.Duration
	ResponseBody string
	Failure      Failure
	At           time.Time
}

// Delivery is one event for one endpoint. Every attempt sends the same payload.
type Delivery struct {
	ID         string
	EndpointID string
	// EventID is the message id receivers use to ignore repeats.
	EventID       string
	EventType     string
	Payload       []byte
	State         DeliveryState
	Attempts      int
	NextAttemptAt time.Time
	Last          Outcome
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// IsTest reports a delivery that says nothing about the health of real events.
func (delivery Delivery) IsTest() bool { return delivery.EventType == TestEvent }

// After applies the outcome of the current attempt.
func (delivery Delivery) After(outcome Outcome) Delivery {
	delivery.Last, delivery.UpdatedAt = outcome, outcome.At
	switch {
	case outcome.Failure == FailureNone:
		delivery.State = DeliverySucceeded
	case delivery.IsTest() || delivery.Attempts >= MaximumAttempts:
		delivery.State = DeliveryFailed
	default:
		delivery.NextAttemptAt = outcome.At.Add(time.Minute << max(delivery.Attempts-1, 0))
	}
	return delivery
}
