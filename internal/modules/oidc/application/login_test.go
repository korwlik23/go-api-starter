package application

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	"github.com/stretchr/testify/require"
)

const issuer = "https://sso.example.com"

// world is an in-memory stand-in for everything around the use cases.
type world struct {
	now        time.Time
	attempts   map[[32]byte]ports.Attempt
	identities []domain.Identity
	users      map[string]User
	emails     map[string]string
	events     []LinkEvent
	signedIn   []string
	request    ports.AuthorizationRequest
	exchange   ports.CodeExchange
	claims     domain.Claims
	remoteErr  error
}

func newWorld() *world {
	return &world{
		now: time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC), attempts: map[[32]byte]ports.Attempt{},
		users:  map[string]User{"ann": {ID: "ann", Active: true}, "off": {ID: "off"}},
		emails: map[string]string{"ann@example.com": "ann", "off@example.com": "off"},
		claims: domain.Claims{Issuer: issuer, Subject: "p-1", Email: "ann@example.com", EmailVerified: true},
	}
}

func (world *world) Save(_ context.Context, attempt ports.Attempt, _ time.Time) error {
	world.attempts[attempt.StateHash] = attempt
	return nil
}

func (world *world) Consume(_ context.Context, hash [32]byte) (ports.Attempt, error) {
	attempt, ok := world.attempts[hash]
	if !ok {
		return ports.Attempt{}, ports.ErrNotFound
	}
	delete(world.attempts, hash)
	return attempt, nil
}

func (world *world) Find(_ context.Context, issuer, subject string) (domain.Identity, error) {
	for _, identity := range world.identities {
		if identity.Issuer == issuer && identity.Subject == subject {
			return identity, nil
		}
	}
	return domain.Identity{}, ports.ErrNotFound
}

func (world *world) ListForUser(context.Context, string) ([]domain.Identity, error) {
	return world.identities, nil
}

func (world *world) Create(_ context.Context, identity domain.Identity) error {
	for _, other := range world.identities {
		if other.UserID == identity.UserID && other.Provider == identity.Provider {
			return ports.ErrAlreadyLinked
		}
	}
	world.identities = append(world.identities, identity)
	return nil
}

func (world *world) Delete(_ context.Context, userID, id string) (domain.Identity, error) {
	for index, identity := range world.identities {
		if identity.ID == id && identity.UserID == userID {
			world.identities = append(world.identities[:index], world.identities[index+1:]...)
			return identity, nil
		}
	}
	return domain.Identity{}, ports.ErrNotFound
}

func (world *world) TouchLogin(context.Context, string, time.Time) error { return nil }

func (world *world) ByID(_ context.Context, id string) (User, error) {
	if user, ok := world.users[id]; ok {
		return user, nil
	}
	return User{}, ports.ErrUnknownUser
}

func (world *world) ByEmail(ctx context.Context, email string) (User, error) {
	return world.ByID(ctx, world.emails[email])
}

func (world *world) SignIn(_ context.Context, userID string, _ [32]byte) (SignedIn, error) {
	world.signedIn = append(world.signedIn, userID)
	return SignedIn{SessionToken: "session-" + userID, CSRFToken: "csrf"}, nil
}

func (world *world) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	return operation(ctx)
}

func (world *world) RecordLink(_ context.Context, event LinkEvent) error {
	world.events = append(world.events, event)
	return nil
}

func (world *world) AuthorizationURL(_ context.Context, request ports.AuthorizationRequest) (string, error) {
	world.request = request
	return issuer + "/auth?state=" + url.QueryEscape(request.State), world.remoteErr
}

func (world *world) Exchange(_ context.Context, exchange ports.CodeExchange) (domain.Claims, error) {
	world.exchange = exchange
	return world.claims, world.remoteErr
}

func newTestLogin(t *testing.T, world *world, linkByEmail bool) *Login {
	t.Helper()

	codec := func(domain string) *platformcrypto.TokenCodec {
		codec, err := platformcrypto.NewTokenCodec([]byte("0123456789abcdef0123456789abcdef"), domain)
		require.NoError(t, err)
		return codec
	}
	login, err := NewLogin(LoginDependencies{
		Providers: []Provider{{ID: "company", Issuer: issuer}, {ID: "other", Issuer: "https://other.example.com"}},
		Remote:    world, Attempts: world, Identities: world, Users: world, Sessions: world, Transactions: world, Auditor: world,
		States: codec("state"), Nonces: codec("nonce"), Verifiers: codec("verifier"),
		NewID: func() (string, error) { return "identity-1", nil }, Now: func() time.Time { return world.now },
		AdminOrigin: "https://admin.example.com", LinkByEmail: linkByEmail,
	})
	require.NoError(t, err)
	return login
}

var browser = [32]byte{1}

func start(t *testing.T, login *Login, world *world) CompleteCommand {
	t.Helper()

	_, err := login.Start(t.Context(), "company", browser)
	require.NoError(t, err)
	return CompleteCommand{Provider: "company", Code: "code", State: world.request.State, SessionHash: browser, RequestID: "r"}
}

func TestSignInLinksTheVerifiedAddressOnceAndThenFollowsTheSubject(t *testing.T) {
	world := newWorld()
	login := newTestLogin(t, world, true)
	command := start(t, login, world)
	require.Equal(t, "https://admin.example.com/login/oidc/company", world.request.RedirectURI)
	for hash, attempt := range world.attempts {
		require.NotContains(t, string(hash[:]), command.State)
		require.Equal(t, world.now.Add(AttemptTTL), attempt.ExpiresAt)
	}

	signedIn, err := login.Complete(t.Context(), command)
	require.NoError(t, err)
	require.Equal(t, "session-ann", signedIn.SessionToken)
	require.Equal(t, world.request.Nonce, world.exchange.Nonce)
	require.Len(t, world.exchange.CodeVerifier, 43)
	require.NotEqual(t, world.exchange.Nonce, world.exchange.CodeVerifier)
	require.Len(t, world.events, 1)
	require.Equal(t, LinkedByEmail, world.events[0].Method)

	world.claims.Email, world.claims.EmailVerified = "new@example.com", false
	_, err = login.Complete(t.Context(), start(t, login, world))
	require.NoError(t, err)
	require.Equal(t, []string{"ann", "ann"}, world.signedIn)
	require.Len(t, world.events, 1)
}

func TestAnAnswerThatDoesNotBelongToTheBrowserIsRefused(t *testing.T) {
	for name, change := range map[string]func(*world, *CompleteCommand){
		"another browser":  func(_ *world, command *CompleteCommand) { command.SessionHash = [32]byte{2} },
		"another provider": func(_ *world, command *CompleteCommand) { command.Provider = "other" },
		"another state":    func(_ *world, command *CompleteCommand) { command.State = "guess" },
		"no code":          func(_ *world, command *CompleteCommand) { command.Code = "" },
		"too late":         func(world *world, _ *CompleteCommand) { world.now = world.now.Add(AttemptTTL) },
		"token rejected":   func(world *world, _ *CompleteCommand) { world.remoteErr = ports.ErrRejected },
		"another issuer":   func(world *world, _ *CompleteCommand) { world.claims.Issuer = "https://evil.example.com" },
		"no subject":       func(world *world, _ *CompleteCommand) { world.claims.Subject = "" },
	} {
		t.Run(name, func(t *testing.T) {
			world := newWorld()
			login := newTestLogin(t, world, true)
			command := start(t, login, world)
			change(world, &command)
			_, err := login.Complete(t.Context(), command)
			require.ErrorIs(t, err, ErrInvalidLogin)
			require.Empty(t, world.signedIn)
		})
	}
}

func TestAStateWorksOnceEvenAfterAFailure(t *testing.T) {
	world := newWorld()
	login := newTestLogin(t, world, true)
	command := start(t, login, world)
	world.remoteErr = ports.ErrProviderUnavailable
	_, err := login.Complete(t.Context(), command)
	require.ErrorIs(t, err, ports.ErrProviderUnavailable)
	world.remoteErr = nil
	_, err = login.Complete(t.Context(), command)
	require.ErrorIs(t, err, ErrInvalidLogin)
}

func TestNoAccountIsCreatedOrTakenOver(t *testing.T) {
	for name, test := range map[string]struct {
		change      func(*world)
		noEmailLink bool
	}{
		"unverified address": {change: func(world *world) { world.claims.EmailVerified = false }},
		"unknown address":    {change: func(world *world) { world.claims.Email = "who@example.com" }},
		"disabled account":   {change: func(world *world) { world.claims.Email = "off@example.com" }},
		"disabled later": {change: func(world *world) {
			world.identities = []domain.Identity{{ID: "i", UserID: "off", Provider: "company", Issuer: issuer, Subject: "p-1"}}
		}},
		"address of somebody linked already": {change: func(world *world) {
			world.identities = []domain.Identity{{ID: "i", UserID: "ann", Provider: "company", Issuer: issuer, Subject: "p-0"}}
		}},
		"linking by address is off": {change: func(*world) {}, noEmailLink: true},
	} {
		t.Run(name, func(t *testing.T) {
			world := newWorld()
			test.change(world)
			login := newTestLogin(t, world, !test.noEmailLink)
			_, err := login.Complete(t.Context(), start(t, login, world))
			require.ErrorIs(t, err, ErrNoAccount)
			require.Empty(t, world.signedIn)
			require.Empty(t, world.events)
		})
	}
}

func TestAdministratorsLinkAndUnlinkWithAnAuditEvent(t *testing.T) {
	world := newWorld()
	links, err := NewLinks(LinksDependencies{
		Providers: []Provider{{ID: "company", Issuer: issuer}}, Identities: world, Users: world, Transactions: world, Auditor: world,
		NewID: func() (string, error) { return "identity-1", nil }, Now: func() time.Time { return world.now },
	})
	require.NoError(t, err)
	command := LinkCommand{ActorUserID: "admin", UserID: "ann", Provider: "company", Subject: "p-9"}
	for want, change := range map[error]func(*LinkCommand){
		domain.ErrInvalidSubject: func(command *LinkCommand) { command.Subject = "with space" },
		ErrUnknownProvider:       func(command *LinkCommand) { command.Provider = "nope" },
		ports.ErrUnknownUser:     func(command *LinkCommand) { command.UserID = "nobody" },
	} {
		wrong := command
		change(&wrong)
		_, err := links.Link(t.Context(), wrong)
		require.ErrorIs(t, err, want)
	}
	identity, err := links.Link(t.Context(), command)
	require.NoError(t, err)
	require.Equal(t, issuer, identity.Issuer)
	_, err = links.Link(t.Context(), command)
	require.ErrorIs(t, err, ports.ErrAlreadyLinked)
	require.ErrorIs(t, links.Unlink(t.Context(), UnlinkCommand{ActorUserID: "admin", UserID: "off", IdentityID: identity.ID}), ports.ErrNotFound)
	require.NoError(t, links.Unlink(t.Context(), UnlinkCommand{ActorUserID: "admin", UserID: "ann", IdentityID: identity.ID}))
	require.Len(t, world.events, 2)
	require.True(t, world.events[0].Linked)
	require.False(t, world.events[1].Linked)
	require.Equal(t, "admin", world.events[1].ActorUserID)
	require.False(t, errors.Is(err, ErrUnknownProvider))
}
