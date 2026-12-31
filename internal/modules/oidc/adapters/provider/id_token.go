package provider

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
)

const clockLeeway = time.Minute

// Asymmetric algorithms only: with HMAC, or "none", a token could be forged by
// anyone who knows a public value.
var signatureAlgorithms = []jose.SignatureAlgorithm{
	jose.RS256, jose.RS384, jose.RS512, jose.PS256, jose.PS384, jose.PS512,
	jose.ES256, jose.ES384, jose.ES512, jose.EdDSA,
}

type idTokenClaims struct {
	Nonce           string          `json:"nonce"`
	AuthorizedParty string          `json:"azp"`
	Email           string          `json:"email"`
	EmailVerified   json.RawMessage `json:"email_verified"`
}

func (provider registered) verify(ctx context.Context, raw, nonce string, now time.Time) (domain.Claims, error) {
	rejected := func(reason string) (domain.Claims, error) {
		return domain.Claims{}, fmt.Errorf("%w: %s", ports.ErrRejected, reason)
	}
	token, err := jwt.ParseSigned(raw, signatureAlgorithms)
	if err != nil || len(token.Headers) != 1 {
		return rejected("unreadable id token")
	}
	key, err := provider.remote.key(ctx, token.Headers[0].KeyID)
	if err != nil {
		return domain.Claims{}, err
	}
	if key.Algorithm != "" && key.Algorithm != token.Headers[0].Algorithm {
		return rejected("the key is for another algorithm")
	}
	var standard jwt.Claims
	var extra idTokenClaims
	if err := token.Claims(key.Key, &standard, &extra); err != nil {
		return rejected("invalid signature")
	}
	if standard.Expiry == nil || standard.IssuedAt == nil {
		return rejected("missing times")
	}
	if err := standard.ValidateWithLeeway(jwt.Expected{
		Issuer: provider.settings.Issuer, AnyAudience: jwt.Audience{provider.settings.ClientID}, Time: now,
	}, clockLeeway); err != nil {
		return rejected("issuer, audience or time does not match")
	}
	if (len(standard.Audience) > 1 || extra.AuthorizedParty != "") && extra.AuthorizedParty != provider.settings.ClientID {
		return rejected("issued to another client")
	}
	if nonce == "" || subtle.ConstantTimeCompare([]byte(extra.Nonce), []byte(nonce)) != 1 {
		return rejected("nonce does not match")
	}
	return domain.Claims{
		Issuer: standard.Issuer, Subject: standard.Subject, Email: extra.Email,
		// Some providers send the boolean as text.
		EmailVerified: slices.Contains([]string{"true", `"true"`}, string(extra.EmailVerified)),
	}, nil
}
