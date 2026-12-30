package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	mfaapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/mfa"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
	"github.com/stretchr/testify/require"
)

type failingAuth struct{ err error }

func (auth failingAuth) Authenticate(context.Context, string, string, string) (identitydomain.User, error) {
	return identitydomain.User{}, auth.err
}

func (auth failingAuth) VerifyTOTP(context.Context, mfaapp.VerifyTOTPCommand) (mfaapp.VerificationResult, error) {
	return mfaapp.VerificationResult{}, auth.err
}

func (auth failingAuth) VerifyRecoveryCode(context.Context, mfaapp.VerifyRecoveryCodeCommand) (mfaapp.VerificationResult, error) {
	return mfaapp.VerificationResult{}, auth.err
}

func TestOnlyWrongCredentialsCountAsAuthFailures(t *testing.T) {
	t.Parallel()

	metrics, ctx := telemetry.NewMetrics(), context.Background()
	for _, err := range []error{nil, errors.New("database down"), authapp.ErrInvalidCredentials} {
		_, got := countedPasswordLogin{next: failingAuth{err}, metrics: metrics}.Authenticate(ctx, "", "", "")
		require.Equal(t, err, got)
	}
	for _, err := range []error{nil, errors.New("database down"), mfaapp.ErrInvalidMFAVerification} {
		mfa := countedMFA{totp: failingAuth{err}, recovery: failingAuth{err}, metrics: metrics}
		_, got := mfa.VerifyTOTP(ctx, mfaapp.VerifyTOTPCommand{})
		require.Equal(t, err, got)
		_, got = mfa.VerifyRecoveryCode(ctx, mfaapp.VerifyRecoveryCodeCommand{})
		require.Equal(t, err, got)
	}

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, method := range []string{"password", "totp", "recovery_code"} {
		require.Contains(t, recorder.Body.String(), `auth_failures_total{method="`+method+`"} 1`)
	}
}
