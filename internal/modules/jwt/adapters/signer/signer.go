// Package signer writes and reads access tokens signed with Ed25519.
package signer

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	josejwt "github.com/go-jose/go-jose/v4/jwt"
	"github.com/korwlik23/go-api-starter/internal/modules/jwt/application"
	"github.com/korwlik23/go-api-starter/internal/modules/jwt/domain"
)

// tokenType (RFC 9068) keeps other tokens signed by the same service apart.
const tokenType = "at+jwt"

var ErrInvalidToken = errors.New("jwt: invalid token")

type Keyring interface {
	Active() (int64, []byte)
	Key(version int64) ([]byte, bool)
	Versions() []int64
}

type Signer struct {
	issuer string
	signer jose.Signer
	public map[string]ed25519.PublicKey
	keys   jose.JSONWebKeySet
}

type claims struct {
	josejwt.Claims
	Scope   string `json:"scope"`
	Version int64  `json:"ver"`
}

// New uses the address of the API as issuer and audience.
func New(keyring Keyring, issuer string) (*Signer, error) {
	if keyring == nil || issuer == "" {
		return nil, application.ErrInvalidDependencies
	}
	signer := &Signer{issuer: issuer, public: make(map[string]ed25519.PublicKey)}
	active, _ := keyring.Active()
	for _, version := range keyring.Versions() {
		seed, ok := keyring.Key(version)
		if !ok || len(seed) != ed25519.SeedSize {
			return nil, application.ErrInvalidDependencies
		}
		private := ed25519.NewKeyFromSeed(seed)
		public, keyID := private.Public().(ed25519.PublicKey), strconv.FormatInt(version, 10)
		signer.public[keyID] = public
		signer.keys.Keys = append(signer.keys.Keys, jose.JSONWebKey{Key: public, KeyID: keyID, Use: "sig", Algorithm: string(jose.EdDSA)})
		if version != active {
			continue
		}
		var err error
		signer.signer, err = jose.NewSigner(
			jose.SigningKey{Algorithm: jose.EdDSA, Key: private},
			(&jose.SignerOptions{}).WithType(tokenType).WithHeader("kid", keyID),
		)
		if err != nil {
			return nil, err
		}
	}
	if signer.signer == nil {
		return nil, application.ErrInvalidDependencies
	}
	return signer, nil
}

// PublicKeys is what other services need to check a token themselves.
func (signer *Signer) PublicKeys() jose.JSONWebKeySet { return signer.keys }

func (signer *Signer) Sign(token domain.Token) (string, error) {
	return josejwt.Signed(signer.signer).Claims(claims{
		Claims: josejwt.Claims{
			ID: token.ID, Issuer: signer.issuer, Audience: josejwt.Audience{signer.issuer}, Subject: token.UserID,
			IssuedAt: josejwt.NewNumericDate(token.IssuedAt), NotBefore: josejwt.NewNumericDate(token.IssuedAt),
			Expiry: josejwt.NewNumericDate(token.ExpiresAt),
		},
		Scope: strings.Join(token.Scopes, " "), Version: token.AuthorizationVersion,
	}).Serialize()
}

func (signer *Signer) Verify(raw string, now time.Time) (domain.Token, error) {
	parsed, err := josejwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil || len(parsed.Headers) != 1 {
		return domain.Token{}, ErrInvalidToken
	}
	header := parsed.Headers[0]
	key, known := signer.public[header.KeyID]
	if kind, _ := header.ExtraHeaders[jose.HeaderType].(string); !known || kind != tokenType {
		return domain.Token{}, ErrInvalidToken
	}
	var found claims
	if err := parsed.Claims(key, &found); err != nil {
		return domain.Token{}, ErrInvalidToken
	}
	if found.Expiry == nil || found.IssuedAt == nil || found.Subject == "" || found.Version < 1 || found.Scope == "" {
		return domain.Token{}, ErrInvalidToken
	}
	// This service set the times itself, so a few seconds between instances is enough.
	if err := found.ValidateWithLeeway(josejwt.Expected{
		Issuer: signer.issuer, AnyAudience: josejwt.Audience{signer.issuer}, Time: now,
	}, 5*time.Second); err != nil {
		return domain.Token{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	return domain.Token{
		ID: found.ID, UserID: found.Subject, AuthorizationVersion: found.Version, Scopes: strings.Fields(found.Scope),
		IssuedAt: found.IssuedAt.Time().UTC(), ExpiresAt: found.Expiry.Time().UTC(),
	}, nil
}

var (
	_ application.Signer   = (*Signer)(nil)
	_ application.Verifier = (*Signer)(nil)
)
