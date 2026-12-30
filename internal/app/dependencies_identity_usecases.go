package app

import (
	"crypto/rand"
	"log/slog"
	"time"

	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	mfaapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/mfa"
	sessionapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/session"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/mail"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
)

// Identity use cases: application services composed from repositories and security.
type identityUseCases struct {
	createAnonymous    *sessionapp.CreateAnonymous
	reissueCSRF        *sessionapp.ReissueCSRF
	login              *authapp.LoginFlow
	revoke             *sessionapp.Revoke
	enrollMFA          *mfaapp.Enroller
	confirmMFA         *mfaapp.Confirmer
	verifyMFA          *mfaapp.Verifier
	verifyRecovery     *mfaapp.RecoveryVerifier
	requestRecovery    *authapp.RequestRecovery
	resetPassword      *authapp.ResetPassword
	registration       *authapp.Registration
	resendVerification *authapp.ResendVerification
	emailActivation    *authapp.EmailActivation
	activationFactory  *authapp.ActivationTokenFactory
}

func newIdentityUseCases(
	cfg config.Config,
	repositories identityRepositories,
	security identitySecurity,
	transactions database.Transactor,
	mailSender mail.Sender,
	logger *slog.Logger,
	metrics *telemetry.Metrics,
) (identityUseCases, error) {
	attempts, err := authapp.NewAttemptPolicy(authapp.AttemptPolicyDependencies{
		Repository:           repositories.attempts,
		SubjectFingerprinter: security.attemptSubject,
		IPFingerprinter:      security.attemptIP,
		Now:                  time.Now,
		Config: ports.AuthAttemptPolicy{
			Threshold:    cfg.Authentication.Attempts.Threshold,
			Window:       cfg.Authentication.Attempts.Window,
			LockDuration: cfg.Authentication.Attempts.LockDuration,
		},
	})
	if err != nil {
		return identityUseCases{}, err
	}
	passwordLogin, err := authapp.NewPasswordLogin(authapp.PasswordLoginDependencies{
		Users: repositories.users, Passwords: repositories.passwords,
		Verifier: security.passwords, Attempts: attempts,
		DummyHash: security.dummyHash,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	createAnonymous, err := sessionapp.NewCreateAnonymous(sessionapp.CreateAnonymousDependencies{
		Repository: repositories.sessions, SessionTokens: security.sessionTokens,
		CSRFTokens: security.csrfTokens, NewID: newRuntimeID, Now: time.Now,
		IdleTTL: cfg.Session.IdleTimeout, AbsoluteTTL: cfg.Session.AbsoluteTimeout,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	reissueCSRF, err := sessionapp.NewReissueCSRF(sessionapp.ReissueCSRFDependencies{
		Repository: repositories.sessions, SessionTokens: security.sessionTokens,
		CSRFTokens: security.csrfTokens, Now: time.Now,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	rotator, err := sessionapp.NewRotator(sessionapp.RotatorDependencies{
		Repository: repositories.sessions, SessionTokens: security.sessionTokens,
		CSRFTokens: security.csrfTokens, NewID: newRuntimeID, Now: time.Now,
		IdleTTL: cfg.Session.IdleTimeout, AbsoluteTTL: cfg.Session.AbsoluteTimeout,
		MFAPendingIdleTTL:     mfaPendingIdleTTL,
		MFAPendingAbsoluteTTL: mfaPendingAbsoluteTTL,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	login, err := authapp.NewLoginFlow(
		countedPasswordLogin{next: passwordLogin, metrics: metrics}, repositories.mfa, rotator,
	)
	if err != nil {
		return identityUseCases{}, err
	}
	revoke, err := sessionapp.NewRevoke(sessionapp.RevokeDependencies{
		Repository: repositories.sessions, Tokens: security.sessionTokens, Now: time.Now,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	enrollMFA, err := mfaapp.NewEnroller(mfaapp.EnrollerDependencies{
		Repository: repositories.mfa, Cipher: security.totpCipher,
		Random: rand.Reader, NewID: newRuntimeID, Now: time.Now,
		PendingTTL: mfaEnrollmentTTL, Issuer: cfg.App.Name,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	confirmMFA, err := mfaapp.NewConfirmer(mfaapp.ConfirmerDependencies{
		Repository: repositories.mfa, Cipher: security.totpCipher,
		Codes: security.recoveryCodes, Now: time.Now,
		CodeCount: mfaapp.DefaultRecoveryCodeCount,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	verifyMFA, err := mfaapp.NewVerifier(mfaapp.VerifierDependencies{
		Repository: repositories.mfa, Cipher: security.totpCipher,
		SessionTokens: security.sessionTokens, CSRFTokens: security.csrfTokens,
		NewID: newRuntimeID, Now: time.Now,
		IdleTTL: cfg.Session.IdleTimeout, AbsoluteTTL: cfg.Session.AbsoluteTimeout,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	verifyRecovery, err := mfaapp.NewRecoveryVerifier(mfaapp.RecoveryVerifierDependencies{
		Repository: repositories.mfa, Codes: security.recoveryCodes,
		SessionTokens: security.sessionTokens, CSRFTokens: security.csrfTokens,
		NewID: newRuntimeID, Now: time.Now,
		IdleTTL: cfg.Session.IdleTimeout, AbsoluteTTL: cfg.Session.AbsoluteTimeout,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	requestRecovery, err := authapp.NewRequestRecovery(authapp.RequestRecoveryDependencies{
		Users: repositories.users, Tokens: security.recoveryTokens,
		Delivery: security.recoveryDelivery, Repository: repositories.oneTime,
		NewID: newRuntimeID, Now: time.Now, TTL: passwordRecoveryTTL,
		Sender: mailSender, Origin: cfg.Origins.Admin.String(), Logger: logger,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	resetPassword, err := authapp.NewResetPassword(authapp.ResetPasswordDependencies{
		Repository: repositories.oneTime, Tokens: security.recoveryTokens,
		Passwords: security.passwords, SessionTokens: security.sessionTokens,
		CSRFTokens: security.csrfTokens, NewID: newRuntimeID, Now: time.Now,
		IdleTTL: cfg.Session.IdleTimeout, AbsoluteTTL: cfg.Session.AbsoluteTimeout,
		MFAIdleTTL: mfaPendingIdleTTL, MFAAbsoluteTTL: mfaPendingAbsoluteTTL,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	activationFactory, err := authapp.NewActivationTokenFactory(authapp.ActivationFactoryDependencies{
		Tokens: security.recoveryTokens, Delivery: security.recoveryDelivery,
		NewID: newRuntimeID, Now: time.Now, TTL: userActivationTTL,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	var registration *authapp.Registration
	var resendVerification *authapp.ResendVerification
	if cfg.Identity.RegistrationEnabled {
		registration, err = authapp.NewRegistration(authapp.RegistrationDependencies{
			Transactions: transactions, Repository: repositories.registration,
			Activations: activationFactory, Sender: mailSender,
			NewID: newRuntimeID, Now: time.Now, Origin: cfg.Origins.Admin.String(), Logger: logger,
		})
		if err != nil {
			return identityUseCases{}, err
		}
		resendVerification, err = authapp.NewResendVerification(authapp.ResendVerificationDependencies{
			Transactions: transactions, Repository: repositories.registration,
			Activations: activationFactory, Sender: mailSender,
			Now: time.Now, Origin: cfg.Origins.Admin.String(), Logger: logger,
		})
		if err != nil {
			return identityUseCases{}, err
		}
	}
	emailActivation, err := authapp.NewEmailActivation(authapp.EmailActivationDependencies{
		Repository: repositories.registration, Tokens: security.recoveryTokens,
		Passwords: security.passwords, Now: time.Now,
	})
	if err != nil {
		return identityUseCases{}, err
	}
	return identityUseCases{
		createAnonymous: createAnonymous, reissueCSRF: reissueCSRF, login: login, revoke: revoke,
		enrollMFA: enrollMFA, confirmMFA: confirmMFA,
		verifyMFA: verifyMFA, verifyRecovery: verifyRecovery,
		requestRecovery: requestRecovery, resetPassword: resetPassword,
		registration: registration, resendVerification: resendVerification,
		emailActivation: emailActivation, activationFactory: activationFactory,
	}, nil
}
