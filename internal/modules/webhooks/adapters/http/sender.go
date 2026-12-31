// Package http sends webhook messages through the SSRF-safe outbound client.
package http

import (
	"bytes"
	"context"
	"errors"
	"net"
	nethttp "net/http"
	"strconv"
	"strings"
	"unicode"

	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/outbound"
)

const (
	maximumResponseRunes = 1024
	maximumResponseBytes = 4 * maximumResponseRunes
)

type client interface {
	Do(*nethttp.Request) (outbound.Response, error)
}

// NewClient returns the only client webhooks may use. A redirect counts as a
// failure: following it would hand the signed payload to an address nobody chose.
func NewClient() (*outbound.Client, error) {
	return outbound.New(outbound.Options{
		Timeout: webhooksapp.SendTimeout, MaxBodyBytes: maximumResponseBytes, RefuseRedirects: true,
	})
}

type Sender struct{ client client }

func NewSender(client client) (*Sender, error) {
	if client == nil {
		return nil, webhooksapp.ErrInvalidDependencies
	}
	return &Sender{client: client}, nil
}

func (sender *Sender) Send(ctx context.Context, message webhooksapp.Message) domain.Outcome {
	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodPost, message.URL, bytes.NewReader(message.Payload))
	if err != nil {
		return domain.Outcome{Failure: domain.FailureConnection}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "go-api-starter-webhooks/1")
	request.Header.Set("webhook-id", message.ID)
	request.Header.Set("webhook-timestamp", strconv.FormatInt(message.At.Unix(), 10))
	request.Header.Set("webhook-signature", message.Signature)
	response, err := sender.client.Do(request)
	if err != nil {
		return domain.Outcome{Failure: failureOf(err)}
	}
	outcome := domain.Outcome{StatusCode: response.StatusCode, ResponseBody: readable(response.Body)}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		outcome.Failure = domain.FailureStatus
	}
	return outcome
}

func failureOf(err error) domain.Failure {
	var network net.Error
	switch {
	case errors.Is(err, outbound.ErrBlockedAddress):
		return domain.FailureAddress
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return domain.FailureTimeout
	default:
		return domain.FailureConnection
	}
}

// readable keeps the start of a response as plain text that every database
// can store.
func readable(body []byte) string {
	text := []rune(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\n' && char != '\t' {
			return ' '
		}
		return char
	}, strings.ToValidUTF8(string(body), "")))
	return string(text[:min(len(text), maximumResponseRunes)])
}

var _ webhooksapp.Sender = (*Sender)(nil)
