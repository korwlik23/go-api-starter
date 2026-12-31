package http

import (
	"context"
	"errors"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/outbound"
	"github.com/stretchr/testify/require"
)

type clientFunc func(*nethttp.Request) (outbound.Response, error)

func (client clientFunc) Do(request *nethttp.Request) (outbound.Response, error) {
	return client(request)
}

func message(target string) webhooksapp.Message {
	return webhooksapp.Message{URL: target, ID: "event-1", At: time.Unix(1_700_000_000, 0), Signature: "v1,abc", Payload: []byte(`{"a":1}`)}
}

func TestSenderPostsTheSignedPayload(t *testing.T) {
	t.Parallel()

	sender, err := NewSender(clientFunc(func(request *nethttp.Request) (outbound.Response, error) {
		require.Equal(t, nethttp.MethodPost, request.Method)
		require.Equal(t, "application/json", request.Header.Get("Content-Type"))
		require.Equal(t, "event-1", request.Header.Get("webhook-id"))
		require.Equal(t, "1700000000", request.Header.Get("webhook-timestamp"))
		require.Equal(t, "v1,abc", request.Header.Get("webhook-signature"))
		body, err := io.ReadAll(request.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"a":1}`, string(body))
		return outbound.Response{StatusCode: 202, Body: []byte("a\x00b\xff" + strings.Repeat("ก", 2000))}, nil
	}))
	require.NoError(t, err)
	outcome := sender.Send(context.Background(), message("https://hooks.example.com"))
	require.Equal(t, 202, outcome.StatusCode)
	require.Equal(t, domain.FailureNone, outcome.Failure)
	require.True(t, strings.HasPrefix(outcome.ResponseBody, "a b"))
	require.Len(t, []rune(outcome.ResponseBody), maximumResponseRunes)
}

func TestSenderNamesFailuresWithoutNetworkDetails(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		response outbound.Response
		err      error
		want     domain.Failure
	}{
		"status":     {response: outbound.Response{StatusCode: 500}, want: domain.FailureStatus},
		"redirect":   {response: outbound.Response{StatusCode: 307}, want: domain.FailureStatus},
		"blocked":    {err: errors.Join(outbound.ErrBlockedAddress, errors.New("10.0.0.8")), want: domain.FailureAddress},
		"timeout":    {err: context.DeadlineExceeded, want: domain.FailureTimeout},
		"connection": {err: errors.New("dial tcp 10.0.0.8: refused"), want: domain.FailureConnection},
	} {
		sender, err := NewSender(clientFunc(func(*nethttp.Request) (outbound.Response, error) { return test.response, test.err }))
		require.NoError(t, err)
		outcome := sender.Send(context.Background(), message("https://hooks.example.com"))
		require.Equal(t, test.want, outcome.Failure, name)
		require.Empty(t, outcome.ResponseBody, name)
	}
}

func TestTheRealClientNeverReachesInternalAddresses(t *testing.T) {
	t.Parallel()

	reached := false
	server := httptest.NewServer(nethttp.HandlerFunc(func(nethttp.ResponseWriter, *nethttp.Request) { reached = true }))
	defer server.Close()
	client, err := NewClient()
	require.NoError(t, err)
	sender, err := NewSender(client)
	require.NoError(t, err)
	target := strings.Replace(server.URL, "127.0.0.1", "localhost", 1)
	require.Equal(t, domain.FailureAddress, sender.Send(context.Background(), message(target)).Failure)
	require.False(t, reached)
}
