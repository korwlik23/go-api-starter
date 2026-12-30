package app

import (
	"context"
	"database/sql"
	"errors"

	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	mfaapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/mfa"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	operationsgorm "github.com/korwlik23/go-api-starter/internal/modules/operations/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
)

// watchStorage reports the connection pool and the job backlog.
func watchStorage(
	metrics *telemetry.Metrics,
	db *sql.DB,
	connections database.ConnectionProvider,
) error {
	jobs, err := operationsgorm.NewJobRepositoryWithDependencies(connections)
	if err != nil {
		return err
	}
	metrics.WatchDatabase(db)
	metrics.WatchJobs(jobs.CountUnfinished)
	return nil
}

type passwordAuthenticator interface {
	Authenticate(ctx context.Context, email, password, clientIP string) (identitydomain.User, error)
}

type countedPasswordLogin struct {
	next    passwordAuthenticator
	metrics *telemetry.Metrics
}

func (login countedPasswordLogin) Authenticate(
	ctx context.Context, email, password, clientIP string,
) (identitydomain.User, error) {
	user, err := login.next.Authenticate(ctx, email, password, clientIP)
	if errors.Is(err, authapp.ErrInvalidCredentials) {
		login.metrics.AuthFailure(telemetry.AuthPassword)
	}
	return user, err
}

type totpVerifier interface {
	VerifyTOTP(context.Context, mfaapp.VerifyTOTPCommand) (mfaapp.VerificationResult, error)
}

type recoveryCodeVerifier interface {
	VerifyRecoveryCode(context.Context, mfaapp.VerifyRecoveryCodeCommand) (mfaapp.VerificationResult, error)
}

type countedMFA struct {
	totp     totpVerifier
	recovery recoveryCodeVerifier
	metrics  *telemetry.Metrics
}

func (mfa countedMFA) VerifyTOTP(
	ctx context.Context, command mfaapp.VerifyTOTPCommand,
) (mfaapp.VerificationResult, error) {
	result, err := mfa.totp.VerifyTOTP(ctx, command)
	return result, mfa.count(telemetry.AuthTOTP, err)
}

func (mfa countedMFA) VerifyRecoveryCode(
	ctx context.Context, command mfaapp.VerifyRecoveryCodeCommand,
) (mfaapp.VerificationResult, error) {
	result, err := mfa.recovery.VerifyRecoveryCode(ctx, command)
	return result, mfa.count(telemetry.AuthRecoveryCode, err)
}

func (mfa countedMFA) count(method telemetry.AuthMethod, err error) error {
	if errors.Is(err, mfaapp.ErrInvalidMFAVerification) {
		mfa.metrics.AuthFailure(method)
	}
	return err
}
