// Package provider speaks OpenID Connect with the configured providers.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/outbound"
)

var ErrInvalidConfiguration = errors.New("oidc: invalid provider configuration")

type client interface {
	Do(*nethttp.Request) (outbound.Response, error)
}

// NewClient returns the only client this module may use. It refuses internal
// addresses, and redirects: they could carry a client secret somewhere else.
func NewClient() (*outbound.Client, error) {
	return outbound.New(outbound.Options{MaxBodyBytes: 256 << 10, RefuseRedirects: true})
}

type Settings struct {
	ID           string
	Issuer       string
	ClientID     string
	ClientSecret string
}

type registered struct {
	settings Settings
	remote   *remote
}

type Client struct {
	providers map[string]registered
	client    client
	now       func() time.Time
}

func New(settings []Settings, client client, now func() time.Time) (*Client, error) {
	if client == nil || now == nil {
		return nil, ErrInvalidConfiguration
	}
	providers := make(map[string]registered, len(settings))
	for _, item := range settings {
		if item.ID == "" || item.Issuer == "" || item.ClientID == "" || item.ClientSecret == "" {
			return nil, ErrInvalidConfiguration
		}
		providers[item.ID] = registered{settings: item, remote: &remote{issuer: item.Issuer, client: client, now: now}}
	}
	return &Client{providers: providers, client: client, now: now}, nil
}

func (client *Client) AuthorizationURL(ctx context.Context, request ports.AuthorizationRequest) (string, error) {
	provider, ok := client.providers[request.Provider]
	if !ok {
		return "", ErrInvalidConfiguration
	}
	found, err := provider.remote.discover(ctx)
	if err != nil {
		return "", err
	}
	address, err := url.Parse(found.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("%w: invalid address", ports.ErrProviderUnavailable)
	}
	query := address.Query()
	for key, value := range map[string]string{
		"response_type": "code", "scope": "openid email", "client_id": provider.settings.ClientID,
		"redirect_uri": request.RedirectURI, "state": request.State, "nonce": request.Nonce,
		"code_challenge": request.CodeChallenge, "code_challenge_method": "S256",
	} {
		query.Set(key, value)
	}
	address.RawQuery = query.Encode()
	return address.String(), nil
}

func (client *Client) Exchange(ctx context.Context, exchange ports.CodeExchange) (domain.Claims, error) {
	provider, ok := client.providers[exchange.Provider]
	if !ok {
		return domain.Claims{}, ErrInvalidConfiguration
	}
	found, err := provider.remote.discover(ctx)
	if err != nil {
		return domain.Claims{}, err
	}
	token, err := client.redeem(ctx, provider.settings, found, exchange)
	if err != nil {
		return domain.Claims{}, err
	}
	return provider.verify(ctx, token, exchange.Nonce, client.now())
}

// redeem trades the code for an ID token. The answer of the provider is never
// put in an error: it may hold tokens.
func (client *Client) redeem(ctx context.Context, settings Settings, found metadata, exchange ports.CodeExchange) (string, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {exchange.Code},
		"redirect_uri": {exchange.RedirectURI}, "code_verifier": {exchange.CodeVerifier},
	}
	// Basic is the default of the specification when a provider lists nothing.
	basic := len(found.TokenAuthMethods) == 0 || slices.Contains(found.TokenAuthMethods, "client_secret_basic")
	if !basic {
		form.Set("client_id", settings.ClientID)
		form.Set("client_secret", settings.ClientSecret)
	}
	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodPost, found.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("%w: invalid address", ports.ErrProviderUnavailable)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	if basic {
		request.SetBasicAuth(url.QueryEscape(settings.ClientID), url.QueryEscape(settings.ClientSecret))
	}
	response, err := client.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ports.ErrProviderUnavailable, err)
	}
	if response.StatusCode >= 500 || response.StatusCode == nethttp.StatusTooManyRequests {
		return "", fmt.Errorf("%w: status %d", ports.ErrProviderUnavailable, response.StatusCode)
	}
	var body struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	readable := !response.Truncated && json.Unmarshal(response.Body, &body) == nil
	if body.Error == "invalid_client" || response.StatusCode == nethttp.StatusUnauthorized {
		return "", fmt.Errorf("%w: the client id or secret was refused", ports.ErrProviderUnavailable)
	}
	if !readable || response.StatusCode != nethttp.StatusOK || body.IDToken == "" {
		return "", fmt.Errorf("%w: status %d", ports.ErrRejected, response.StatusCode)
	}
	return body.IDToken, nil
}

var _ ports.Provider = (*Client)(nil)
