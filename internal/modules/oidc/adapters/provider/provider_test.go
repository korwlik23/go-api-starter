package provider

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	nethttp "net/http"
	"net/url"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/outbound"
	"github.com/stretchr/testify/require"
)

const issuer = "https://sso.example.com/realms/main"

// fakeProvider answers like a provider without a network.
type fakeProvider struct {
	t        *testing.T
	keys     map[string]*rsa.PrivateKey
	keyID    string
	claims   map[string]any
	document map[string]any
	status   int
	down     bool
	requests map[string]int
	form     url.Values
	user     string
	password string
	token    string
}

func newFake(t *testing.T) *fakeProvider {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	now := time.Now().Unix()
	return &fakeProvider{
		t: t, keys: map[string]*rsa.PrivateKey{"k1": key}, keyID: "k1", status: nethttp.StatusOK, requests: map[string]int{},
		document: map[string]any{
			"issuer": issuer, "authorization_endpoint": issuer + "/auth?kc=1", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys",
		},
		claims: map[string]any{
			"iss": issuer, "aud": "client", "sub": "person-1", "nonce": "n", "iat": now, "exp": now + 300,
			"email": "a@example.com", "email_verified": true,
		},
	}
}

func (fake *fakeProvider) Do(request *nethttp.Request) (outbound.Response, error) {
	fake.requests[request.URL.Path]++
	if fake.down {
		return outbound.Response{}, errors.New("no route")
	}
	answer := func(status int, body any) (outbound.Response, error) {
		encoded, err := json.Marshal(body)
		return outbound.Response{StatusCode: status, Body: encoded}, err
	}
	switch request.URL.Path {
	case "/realms/main/.well-known/openid-configuration":
		return answer(nethttp.StatusOK, fake.document)
	case "/realms/main/keys":
		set := jose.JSONWebKeySet{}
		for id, key := range fake.keys {
			set.Keys = append(set.Keys, jose.JSONWebKey{Key: key.Public(), KeyID: id, Use: "sig", Algorithm: "RS256"})
		}
		return answer(nethttp.StatusOK, set)
	default:
		body, err := io.ReadAll(request.Body)
		require.NoError(fake.t, err)
		fake.form, err = url.ParseQuery(string(body))
		require.NoError(fake.t, err)
		fake.user, fake.password, _ = request.BasicAuth()
		token := fake.token
		if token == "" {
			token = fake.sign(jose.RS256, fake.keys[fake.keyID])
		}
		return answer(fake.status, map[string]any{"id_token": token, "access_token": "provider-secret"})
	}
}

func (fake *fakeProvider) sign(algorithm jose.SignatureAlgorithm, key any) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", fake.keyID))
	require.NoError(fake.t, err)
	token, err := jwt.Signed(signer).Claims(fake.claims).Serialize()
	require.NoError(fake.t, err)
	return token
}

func newTestClient(t *testing.T, fake *fakeProvider) *Client {
	t.Helper()

	client, err := New([]Settings{{ID: "company", Issuer: issuer, ClientID: "client", ClientSecret: "s e+cret"}}, fake, time.Now)
	require.NoError(t, err)
	return client
}

var exchange = ports.CodeExchange{Provider: "company", RedirectURI: "https://admin.example.com/login/oidc/company", Code: "code", CodeVerifier: "verifier", Nonce: "n"}

func TestAuthorizationURLAsksForACodeWithPKCE(t *testing.T) {
	fake := newFake(t)
	client := newTestClient(t, fake)
	raw, err := client.AuthorizationURL(t.Context(), ports.AuthorizationRequest{
		Provider: "company", RedirectURI: exchange.RedirectURI, State: "s", Nonce: "n", CodeChallenge: "c",
	})
	require.NoError(t, err)
	address, err := url.Parse(raw)
	require.NoError(t, err)
	require.Equal(t, "sso.example.com", address.Host)
	require.Equal(t, url.Values{
		"kc": {"1"}, "response_type": {"code"}, "scope": {"openid email"}, "client_id": {"client"},
		"redirect_uri": {exchange.RedirectURI}, "state": {"s"}, "nonce": {"n"}, "code_challenge": {"c"}, "code_challenge_method": {"S256"},
	}, address.Query())
}

func TestExchangeRedeemsTheCodeAndChecksTheToken(t *testing.T) {
	fake := newFake(t)
	client := newTestClient(t, fake)
	claims, err := client.Exchange(t.Context(), exchange)
	require.NoError(t, err)
	require.Equal(t, "person-1", claims.Subject)
	require.Equal(t, issuer, claims.Issuer)
	require.Equal(t, "a@example.com", claims.Email)
	require.True(t, claims.EmailVerified)
	require.Equal(t, "verifier", fake.form.Get("code_verifier"))
	require.Equal(t, "authorization_code", fake.form.Get("grant_type"))
	require.Empty(t, fake.form.Get("client_secret"))
	require.Equal(t, "client", fake.user)
	require.Equal(t, "s+e%2Bcret", fake.password)
	_, err = client.Exchange(t.Context(), exchange)
	require.NoError(t, err)
	require.Equal(t, 1, fake.requests["/realms/main/keys"], "keys are cached")
}

func TestExchangeCanSendTheSecretInTheForm(t *testing.T) {
	fake := newFake(t)
	fake.document["token_endpoint_auth_methods_supported"] = []string{"client_secret_post"}
	_, err := newTestClient(t, fake).Exchange(t.Context(), exchange)
	require.NoError(t, err)
	require.Equal(t, "s e+cret", fake.form.Get("client_secret"))
	require.Empty(t, fake.password)
}

func TestExchangeRejectsTokensThatFailACheck(t *testing.T) {
	now := time.Now().Unix()
	for name, change := range map[string]func(*fakeProvider){
		"another issuer":       func(fake *fakeProvider) { fake.claims["iss"] = "https://evil.example.com" },
		"another audience":     func(fake *fakeProvider) { fake.claims["aud"] = "other" },
		"another party":        func(fake *fakeProvider) { fake.claims["azp"] = "other" },
		"audiences, no party":  func(fake *fakeProvider) { fake.claims["aud"] = []string{"client", "other"} },
		"another nonce":        func(fake *fakeProvider) { fake.claims["nonce"] = "x" },
		"no nonce":             func(fake *fakeProvider) { delete(fake.claims, "nonce") },
		"expired":              func(fake *fakeProvider) { fake.claims["exp"] = now - 120 },
		"no expiry":            func(fake *fakeProvider) { delete(fake.claims, "exp") },
		"issued in the future": func(fake *fakeProvider) { fake.claims["iat"] = now + 600 },
		"unreadable":           func(fake *fakeProvider) { fake.token = "a.b.c" },
		"the code was refused": func(fake *fakeProvider) { fake.status = nethttp.StatusBadRequest },
		"signed by another key": func(fake *fakeProvider) {
			other := newFake(fake.t)
			fake.token = other.sign(jose.RS256, other.keys["k1"])
		},
		"unknown key": func(fake *fakeProvider) {
			other := newFake(fake.t)
			other.keyID = "k9"
			fake.token = other.sign(jose.RS256, other.keys["k1"])
		},
		"signed with hmac": func(fake *fakeProvider) {
			fake.token = fake.sign(jose.HS256, []byte("0123456789abcdef0123456789abcdef"))
		},
		"another algorithm": func(fake *fakeProvider) {
			_, key, err := ed25519.GenerateKey(rand.Reader)
			require.NoError(fake.t, err)
			fake.token = fake.sign(jose.EdDSA, key)
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := newFake(t)
			change(fake)
			_, err := newTestClient(t, fake).Exchange(t.Context(), exchange)
			require.ErrorIs(t, err, ports.ErrRejected)
			require.NotContains(t, err.Error(), "provider-secret")
		})
	}
}

func TestProviderFailuresAreNotBlamedOnThePerson(t *testing.T) {
	for name, change := range map[string]func(*fakeProvider){
		"down":            func(fake *fakeProvider) { fake.down = true },
		"token error":     func(fake *fakeProvider) { fake.status = nethttp.StatusBadGateway },
		"secret refused":  func(fake *fakeProvider) { fake.status = nethttp.StatusUnauthorized },
		"names another":   func(fake *fakeProvider) { fake.document["issuer"] = "https://evil.example.com" },
		"plain http keys": func(fake *fakeProvider) { fake.document["jwks_uri"] = "http://sso.example.com/keys" },
	} {
		t.Run(name, func(t *testing.T) {
			fake := newFake(t)
			change(fake)
			_, err := newTestClient(t, fake).Exchange(t.Context(), exchange)
			require.ErrorIs(t, err, ports.ErrProviderUnavailable)
			require.NotErrorIs(t, err, ports.ErrRejected)
			require.NotContains(t, err.Error(), "e+cret")
		})
	}
}

func TestRotatedKeysAreFetchedAgainButNotOnEveryRequest(t *testing.T) {
	fake := newFake(t)
	client := newTestClient(t, fake)
	now := time.Now()
	client.now = func() time.Time { return now }
	client.providers["company"].remote.now = client.now
	_, err := client.Exchange(t.Context(), exchange)
	require.NoError(t, err)

	fresh := newFake(t)
	fake.keys["k2"], fake.keyID = fresh.keys["k1"], "k2"
	_, err = client.Exchange(t.Context(), exchange)
	require.ErrorIs(t, err, ports.ErrRejected, "asked less than a minute ago")
	now = now.Add(2 * time.Minute)
	_, err = client.Exchange(t.Context(), exchange)
	require.NoError(t, err)
	require.Equal(t, 2, fake.requests["/realms/main/keys"])
}

func TestEmailCountsAsVerifiedOnlyWhenTheProviderSaysSo(t *testing.T) {
	for value, want := range map[any]bool{true: true, "true": true, false: false, "false": false, 1: false, nil: false} {
		fake := newFake(t)
		fake.claims["email_verified"] = value
		claims, err := newTestClient(t, fake).Exchange(t.Context(), exchange)
		require.NoError(t, err)
		require.Equal(t, want, claims.EmailVerified, "%v", value)
	}
}

func TestTheRealClientRefusesInternalAddresses(t *testing.T) {
	client, err := NewClient()
	require.NoError(t, err)
	provider, err := New([]Settings{{ID: "company", Issuer: "https://127.0.0.1:1", ClientID: "c", ClientSecret: "s"}}, client, time.Now)
	require.NoError(t, err)
	_, err = provider.AuthorizationURL(t.Context(), ports.AuthorizationRequest{Provider: "company"})
	require.ErrorIs(t, err, outbound.ErrBlockedAddress)
}
