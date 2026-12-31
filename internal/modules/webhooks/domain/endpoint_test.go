package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

func validValues() Values {
	return Values{URL: "https://hooks.example.com/in", Events: []string{events.ContentPublished}, Enabled: true}
}

func TestNewEndpointNormalizesItsEvents(t *testing.T) {
	t.Parallel()

	values := validValues()
	values.Events = []string{events.MediaFinalized, events.ContentPublished, events.MediaFinalized}
	values.Description = "  Shop  "
	endpoint, err := NewEndpoint("id", values, time.Unix(10, 0))
	require.NoError(t, err)
	require.Equal(t, []string{events.ContentPublished, events.MediaFinalized}, endpoint.Events)
	require.Equal(t, "Shop", endpoint.Description)
	require.EqualValues(t, 1, endpoint.Version)
	require.True(t, endpoint.Wants(events.MediaFinalized))
	require.False(t, endpoint.Wants(events.AccountCreated))
	endpoint.Enabled = false
	require.False(t, endpoint.Wants(events.MediaFinalized))
}

func TestEndpointRefusesInvalidValues(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*Values){
		"no url":           func(v *Values) { v.URL = "" },
		"no events":        func(v *Values) { v.Events = nil },
		"unknown event":    func(v *Values) { v.Events = []string{"content.exploded"} },
		"test event":       func(v *Values) { v.Events = []string{TestEvent} },
		"long description": func(v *Values) { v.Description = strings.Repeat("ก", 201) },
		"control char":     func(v *Values) { v.Description = "a\nb" },
	} {
		values := validValues()
		change(&values)
		_, err := NewEndpoint("id", values, time.Now())
		require.ErrorIs(t, err, ErrInvalidEndpoint, name)
	}
}

func TestTurningAnEndpointOnAgainClearsItsFailures(t *testing.T) {
	t.Parallel()

	endpoint, err := NewEndpoint("id", validValues(), time.Unix(10, 0))
	require.NoError(t, err)
	at := time.Unix(20, 0)
	endpoint.Enabled, endpoint.ConsecutiveFailures, endpoint.AutoDisabledAt = false, MaximumConsecutiveFailures, &at

	still := validValues()
	still.Enabled = false
	edited, err := endpoint.Update(still, 1, time.Unix(30, 0))
	require.NoError(t, err)
	require.Equal(t, MaximumConsecutiveFailures, edited.ConsecutiveFailures)
	require.NotNil(t, edited.AutoDisabledAt)

	on, err := edited.Update(validValues(), 2, time.Unix(40, 0))
	require.NoError(t, err)
	require.True(t, on.Enabled)
	require.Zero(t, on.ConsecutiveFailures)
	require.Nil(t, on.AutoDisabledAt)
	require.EqualValues(t, 3, on.Version)

	_, err = on.Update(validValues(), 1, time.Now())
	require.ErrorIs(t, err, ErrVersionConflict)
}
