package app

import (
	"bytes"
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	oidcgorm "github.com/korwlik23/go-api-starter/internal/modules/oidc/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	operationsgorm "github.com/korwlik23/go-api-starter/internal/modules/operations/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const oidcTestIssuer = "https://sso.example.com"

// oidcRemote stands in for the provider; everything else is real.
type oidcRemote struct {
	claims domain.Claims
	state  string
}

func (remote *oidcRemote) AuthorizationURL(_ context.Context, request ports.AuthorizationRequest) (string, error) {
	remote.state = request.State
	return oidcTestIssuer + "/auth", nil
}

func (remote *oidcRemote) Exchange(context.Context, ports.CodeExchange) (domain.Claims, error) {
	return remote.claims, nil
}

// startOIDC returns an administrator of the real API, and the address of a
// server with the same database whose provider is a stand-in.
func startOIDC(t *testing.T) (*cmsClient, string, *oidcRemote, *gorm.DB) {
	t.Helper()

	for key, value := range map[string]string{
		"OIDC_PROVIDERS": "company", "OIDC_ISSUERS": "company=" + oidcTestIssuer, "OIDC_CLIENT_IDS": "company=client",
		"OIDC_CLIENT_SECRETS": "company=secret", "OIDC_DISPLAY_NAMES": "company=Company", "RATE_LIMIT_LOGIN_CAPACITY": "100",
	} {
		t.Setenv(key, value)
	}
	admin, db := startCMS(t, "oidc")
	clean := func() {
		for _, table := range []string{"oidc_identities", "oidc_login_attempts", "mfa_totp_credentials"} {
			require.NoError(t, db.Exec("DELETE FROM "+table).Error)
		}
	}
	clean()
	t.Cleanup(clean)

	cfg, err := config.Load(matrixLookup(t, bootstrapIntegrationLookup(t), []string{"oidc"}))
	require.NoError(t, err)
	logger, metrics := slog.New(slog.DiscardHandler), telemetry.NewMetrics()
	sessions, err := buildSessionStorage(cfg.Session, db, nil)
	require.NoError(t, err)
	states, err := operationsgorm.NewModuleStateRepository(db, cfg.Database.MigrationLockTimeout)
	require.NoError(t, err)
	authorization, err := buildAuthorizationRuntime(db, states, sessions)
	require.NoError(t, err)
	limits, err := buildRateLimiting(cfg, nil, logger)
	require.NoError(t, err)
	sender, err := buildMailSender(cfg.Mail)
	require.NoError(t, err)
	identity, err := buildIdentityRuntime(db, cfg, config.TrustedProxySet{}, limits, sessions, metrics, logger, sender, authorization)
	require.NoError(t, err)
	configured, err := config.ParseOIDCProviders(cfg.OIDC)
	require.NoError(t, err)
	remote := &oidcRemote{claims: domain.Claims{Issuer: oidcTestIssuer, Subject: "p-1", Email: "Owner@Example.test", EmailVerified: true}}
	oidc, err := newOIDCRuntime(cfg, configured, remote, authorization, identity, metrics, logger)
	require.NoError(t, err)
	router := gin.New()
	router.Use(platformmiddleware.RequestID(nil))
	RegisterIdentityRoutes(router.Group("/api/v1"), identity)
	RegisterOIDCRoutes(router.Group("/api/v1"), oidc, identity)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return admin, strings.TrimPrefix(server.URL, "http://"), remote, db
}

func newBrowser(t *testing.T, address string) *cmsClient {
	t.Helper()

	browser := &cmsClient{address: address, cookies: map[string]string{}}
	browser.do(t, http.MethodGet, "/auth/csrf", nil, http.StatusOK, nil)
	browser.do(t, http.MethodPost, "/auth/oidc/company/start", nil, http.StatusOK, nil)
	return browser
}

func TestSigningInThroughAProviderEndsInARealSession(t *testing.T) {
	admin, address, remote, db := startOIDC(t)
	answer := func() map[string]any { return map[string]any{"code": "code", "state": remote.state} }

	// The address belongs to the owner but the provider did not verify it.
	remote.claims.EmailVerified = false
	browser := newBrowser(t, address)
	browser.do(t, http.MethodPost, "/auth/oidc/company/callback", answer(), http.StatusForbidden, nil)
	remote.claims.EmailVerified = true

	// A stolen answer is useless in another browser, and is used up by the try.
	victim := newBrowser(t, address)
	stolen := answer()
	thief := newBrowser(t, address)
	thief.do(t, http.MethodPost, "/auth/oidc/company/callback", stolen, http.StatusUnauthorized, nil)
	victim.do(t, http.MethodPost, "/auth/oidc/company/callback", stolen, http.StatusUnauthorized, nil)

	browser = newBrowser(t, address)
	before := maps.Clone(browser.cookies)
	first := answer()
	browser.do(t, http.MethodPost, "/auth/oidc/company/callback", first, http.StatusOK, nil)
	require.NotEqual(t, before, browser.cookies, "the session is rotated")
	var session struct {
		Principal struct{ ID, Email string } `json:"principal"`
	}
	browser.do(t, http.MethodGet, "/auth/session", nil, http.StatusOK, &session)
	require.Equal(t, "owner@example.test", session.Principal.Email)
	browser.do(t, http.MethodPost, "/auth/oidc/company/callback", first, http.StatusUnauthorized, nil)

	links := "/users/" + session.Principal.ID + "/oidc-identities"
	var listed struct {
		Items []struct {
			ID        string     `json:"id"`
			Subject   string     `json:"subject"`
			LastLogin *time.Time `json:"last_login_at"`
		} `json:"items"`
	}
	admin.do(t, http.MethodGet, links, nil, http.StatusOK, &listed)
	require.Len(t, listed.Items, 1)
	require.Equal(t, "p-1", listed.Items[0].Subject)
	require.NotNil(t, listed.Items[0].LastLogin)

	// Somebody else at the provider now has the address: no takeover.
	remote.claims.Subject = "p-2"
	newBrowser(t, address).do(t, http.MethodPost, "/auth/oidc/company/callback", answer(), http.StatusForbidden, nil)
	admin.do(t, http.MethodPost, links, map[string]any{"provider": "company", "subject": "p-2"}, http.StatusConflict, nil)
	admin.do(t, http.MethodDelete, links+"/"+listed.Items[0].ID, nil, http.StatusNoContent, nil)
	admin.do(t, http.MethodPost, links, map[string]any{"provider": "company", "subject": "p-2"}, http.StatusCreated, nil)
	admin.do(t, http.MethodPost, links, map[string]any{"provider": "nope", "subject": "p-3"}, http.StatusNotFound, nil)
	remote.claims.Email, remote.claims.EmailVerified = "", false
	newBrowser(t, address).do(t, http.MethodPost, "/auth/oidc/company/callback", answer(), http.StatusOK, nil)

	// An account with MFA gets a session that is only good for passing it.
	user, err := databaseid.Encode(db.Dialector.Name(), session.Principal.ID)
	require.NoError(t, err)
	now := time.Now().UTC()
	require.NoError(t, db.Table("mfa_totp_credentials").Create(map[string]any{
		"user_id": user, "enrollment_id": user, "secret_envelope_version": 1, "secret_key_version": 1,
		"secret_nonce": bytes.Repeat([]byte{1}, 12), "secret_ciphertext": bytes.Repeat([]byte{1}, 32),
		"confirmed_at": now, "last_used_step": 1, "created_at": now.Add(-time.Minute), "updated_at": now,
	}).Error)
	browser = newBrowser(t, address)
	browser.do(t, http.MethodPost, "/auth/oidc/company/callback", answer(), http.StatusAccepted, nil)
	browser.do(t, http.MethodGet, "/auth/session", nil, http.StatusUnauthorized, nil)

	var actions []string
	require.NoError(t, db.Table("audit_events").Where("action LIKE ?", "oidc.%").Order("occurred_at DESC, id DESC").Limit(3).Pluck("action", &actions).Error)
	require.Equal(t, []string{"oidc.identity.linked", "oidc.identity.unlinked", "oidc.identity.linked"}, actions)
}

func TestTheRealAPIListsProvidersAndNeverCallsThemAtStart(t *testing.T) {
	admin, _, _, _ := startOIDC(t)
	var providers struct {
		Items []map[string]string `json:"items"`
	}
	admin.do(t, http.MethodGet, "/auth/oidc/providers", nil, http.StatusOK, &providers)
	require.Equal(t, []map[string]string{{"id": "company", "name": "Company"}}, providers.Items)
	// Somebody who is signed in has nothing to start.
	admin.do(t, http.MethodPost, "/auth/oidc/company/start", nil, http.StatusUnauthorized, nil)
}

func TestAStateIsConsumedByOneRequestOnly(t *testing.T) {
	_, _, _, db := startOIDC(t)
	transactions, err := database.NewTransactionManager(db)
	require.NoError(t, err)
	attempts, err := oidcgorm.NewAttempts(transactions)
	require.NoError(t, err)
	now := time.Now().UTC()
	old := ports.Attempt{StateHash: [32]byte{1}, Provider: "company", ExpiresAt: now.Add(-time.Second)}
	require.NoError(t, attempts.Save(t.Context(), old, now.Add(-time.Hour)))
	current := ports.Attempt{StateHash: [32]byte{2}, SessionHash: [32]byte{3}, Provider: "company", ExpiresAt: now.Add(time.Minute)}
	require.NoError(t, attempts.Save(t.Context(), current, now))
	_, err = attempts.Consume(t.Context(), old.StateHash)
	require.ErrorIs(t, err, ports.ErrNotFound, "expired attempts are removed")

	var won atomic.Int32
	done := make(chan error, 10)
	for range 10 {
		go func() {
			found, err := attempts.Consume(t.Context(), current.StateHash)
			if err == nil && found.SessionHash == current.SessionHash {
				won.Add(1)
			}
			done <- err
		}()
	}
	for range 10 {
		if err := <-done; err != nil {
			require.ErrorIs(t, err, ports.ErrNotFound)
		}
	}
	require.Equal(t, int32(1), won.Load())
}
