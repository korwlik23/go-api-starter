// Package domain holds the rules of webhook endpoints and their deliveries.
package domain

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

const (
	maximumDescriptionLength = 200
	// MaximumConsecutiveFailures is how many deliveries in a row may be given up
	// before the endpoint is turned off.
	MaximumConsecutiveFailures = 5
)

var (
	ErrInvalidEndpoint = errors.New("webhooks: invalid endpoint")
	ErrVersionConflict = errors.New("webhooks: endpoint version conflict")
)

// EventTypes lists the events an endpoint can subscribe to.
func EventTypes() []string {
	return []string{
		events.AccountCreated, events.ContentDeleted, events.ContentPublished,
		events.ContentUnpublished, events.MediaFinalized,
	}
}

// Values are the fields an administrator edits.
type Values struct {
	URL         string
	Description string
	Events      []string
	Enabled     bool
}

// SealedSecret is the encrypted signing secret.
type SealedSecret struct {
	KeyVersion int64
	Nonce      []byte
	Ciphertext []byte
}

type Endpoint struct {
	ID string
	Values
	Secret SealedSecret
	// ConsecutiveFailures counts deliveries given up since the last success.
	ConsecutiveFailures int
	// AutoDisabledAt is set when repeated failures turned the endpoint off.
	AutoDisabledAt *time.Time
	Version        int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func NewEndpoint(id string, values Values, now time.Time) (Endpoint, error) {
	values, err := normalize(values)
	if err != nil {
		return Endpoint{}, err
	}
	return Endpoint{ID: id, Values: values, Version: 1, CreatedAt: now, UpdatedAt: now}, nil
}

// Update replaces the editable fields. Turning an endpoint on starts its
// failure count again.
func (endpoint Endpoint) Update(values Values, expectedVersion int64, now time.Time) (Endpoint, error) {
	if endpoint.Version != expectedVersion {
		return Endpoint{}, ErrVersionConflict
	}
	values, err := normalize(values)
	if err != nil {
		return Endpoint{}, err
	}
	if values.Enabled && !endpoint.Enabled {
		endpoint.ConsecutiveFailures, endpoint.AutoDisabledAt = 0, nil
	}
	endpoint.Values = values
	endpoint.Version++
	endpoint.UpdatedAt = now
	return endpoint, nil
}

// Wants reports whether an event must be sent to the endpoint.
func (endpoint Endpoint) Wants(eventType string) bool {
	return endpoint.Enabled && slices.Contains(endpoint.Events, eventType)
}

func normalize(values Values) (Values, error) {
	values.Description = strings.TrimSpace(values.Description)
	selected := slices.Compact(slices.Sorted(slices.Values(values.Events)))
	if values.URL == "" || len(selected) == 0 ||
		!utf8.ValidString(values.Description) ||
		utf8.RuneCountInString(values.Description) > maximumDescriptionLength ||
		strings.ContainsFunc(values.Description, unicode.IsControl) {
		return Values{}, ErrInvalidEndpoint
	}
	known := EventTypes()
	for _, eventType := range selected {
		if !slices.Contains(known, eventType) {
			return Values{}, ErrInvalidEndpoint
		}
	}
	values.Events = selected
	return values, nil
}

// WithSecret replaces the signing secret. The old one stops working at once.
func (endpoint Endpoint) WithSecret(secret SealedSecret, now time.Time) Endpoint {
	endpoint.Secret = secret
	endpoint.Version++
	endpoint.UpdatedAt = now
	return endpoint
}
