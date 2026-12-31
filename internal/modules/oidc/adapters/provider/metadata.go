package provider

import (
	"context"
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
)

const (
	metadataTTL = time.Hour
	// keyRefreshInterval bounds how often an unknown key id asks the provider again.
	keyRefreshInterval = time.Minute
)

type metadata struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	TokenAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
}

// remote caches what one provider publishes about itself.
type remote struct {
	issuer string
	client client
	now    func() time.Time

	mutex      sync.Mutex
	metadata   metadata
	metadataAt time.Time
	keys       jose.JSONWebKeySet
	keysAt     time.Time
}

func (remote *remote) discover(ctx context.Context) (metadata, error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	return remote.discoverLocked(ctx)
}

func (remote *remote) discoverLocked(ctx context.Context) (metadata, error) {
	if !remote.metadataAt.IsZero() && remote.now().Sub(remote.metadataAt) < metadataTTL {
		return remote.metadata, nil
	}
	var found metadata
	if err := remote.get(ctx, strings.TrimSuffix(remote.issuer, "/")+"/.well-known/openid-configuration", &found); err != nil {
		return metadata{}, err
	}
	if found.Issuer != remote.issuer {
		return metadata{}, fmt.Errorf("%w: it names another issuer", ports.ErrProviderUnavailable)
	}
	for _, endpoint := range []string{found.AuthorizationEndpoint, found.TokenEndpoint, found.JWKSURI} {
		if parsed, err := url.Parse(endpoint); err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			return metadata{}, fmt.Errorf("%w: an endpoint is not https", ports.ErrProviderUnavailable)
		}
	}
	remote.metadata, remote.metadataAt = found, remote.now()
	return found, nil
}

// key finds the signing key, asking again when the provider has rotated its keys.
func (remote *remote) key(ctx context.Context, keyID string) (jose.JSONWebKey, error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	age := remote.now().Sub(remote.keysAt)
	if !remote.keysAt.IsZero() && age < metadataTTL {
		if key, ok := remote.find(keyID); ok {
			return key, nil
		}
		if age < keyRefreshInterval {
			return jose.JSONWebKey{}, fmt.Errorf("%w: unknown signing key", ports.ErrRejected)
		}
	}
	found, err := remote.discoverLocked(ctx)
	if err != nil {
		return jose.JSONWebKey{}, err
	}
	var keys jose.JSONWebKeySet
	if err := remote.get(ctx, found.JWKSURI, &keys); err != nil {
		return jose.JSONWebKey{}, err
	}
	remote.keys, remote.keysAt = keys, remote.now()
	if key, ok := remote.find(keyID); ok {
		return key, nil
	}
	return jose.JSONWebKey{}, fmt.Errorf("%w: unknown signing key", ports.ErrRejected)
}

// find accepts a token without a key id only when there is no choice of key.
func (remote *remote) find(keyID string) (jose.JSONWebKey, bool) {
	var found []jose.JSONWebKey
	for _, key := range remote.keys.Keys {
		if key.IsPublic() && (key.Use == "" || key.Use == "sig") && (keyID == "" || key.KeyID == keyID) {
			found = append(found, key)
		}
	}
	if len(found) != 1 {
		return jose.JSONWebKey{}, false
	}
	return found[0], true
}

func (remote *remote) get(ctx context.Context, address string, target any) error {
	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, address, nil)
	if err != nil {
		return fmt.Errorf("%w: invalid address", ports.ErrProviderUnavailable)
	}
	request.Header.Set("Accept", "application/json")
	response, err := remote.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", ports.ErrProviderUnavailable, err)
	}
	if response.StatusCode != nethttp.StatusOK || response.Truncated {
		return fmt.Errorf("%w: status %d", ports.ErrProviderUnavailable, response.StatusCode)
	}
	if err := json.Unmarshal(response.Body, target); err != nil {
		return fmt.Errorf("%w: unreadable answer", ports.ErrProviderUnavailable)
	}
	return nil
}
