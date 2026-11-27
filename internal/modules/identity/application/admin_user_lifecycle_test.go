package application

import (
	"context"
	"log/slog"
	"testing"
	"time"

	authdomain "github.com/korwlik23/go-api-starter/internal/modules/authorization/domain"
	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/mail"
	"github.com/stretchr/testify/require"
)

func TestAdminUserLifecycleCreatesInvitationWithCreatePermissionAndAtomicAudit(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	transaction := &lifecycleTransactionStub{}
	authorizer := &lifecycleAuthorizerStub{allowed: true}
	registration := &lifecycleRegistrationStub{}
	auditor := &lifecycleAuditorStub{transaction: transaction}
	sender := &lifecycleMailSenderStub{}
	service := newAdminUserLifecycleForTest(t, now, transaction, authorizer, registration,
		&lifecycleCommandRepositoryStub{}, auditor, sender)
	result, err := service.Create(context.Background(), CreateAdminUserCommand{
		ActorUserID: "actor-1", RequestID: "request-1", Email: " Person@Example.Test ",
		DisplayName: " Example Person ", Timezone: "Asia/Bangkok", PreferredLocale: "th",
	})
	require.NoError(t, err)
	require.Equal(t, identitydomain.UserStatusActive, result.User.Status)
	require.False(t, result.EmailVerified)
	require.Equal(t, "person@example.test", registration.command.User.Email)
	require.Equal(t, "Example Person", result.Profile.DisplayName)
	require.Equal(t, "Asia/Bangkok", result.Profile.Timezone)
	require.Equal(t, "th", result.Profile.PreferredLocale)
	require.Equal(t, identitydomain.OneTimeTokenPurposeUserActivation, registration.command.Token.Purpose)
	require.True(t, transaction.called)
	require.True(t, auditor.calledInTransaction)
	require.Equal(t, "identity.users.create.system", authorizer.permission.String())
	require.Equal(t, "person@example.test", sender.message.To)
	require.Contains(t, sender.message.Text, "/identity/activate?token=")
	require.NotContains(t, sender.message.Text, "password=")
}

func TestAdminUserLifecycleMapsDuplicateEmailWithoutSendingInvitation(t *testing.T) {
	now := time.Now().UTC()
	transaction := &lifecycleTransactionStub{}
	registration := &lifecycleRegistrationStub{createErr: ports.ErrActivationEmailConflict}
	sender := &lifecycleMailSenderStub{}
	service := newAdminUserLifecycleForTest(t, now, transaction,
		&lifecycleAuthorizerStub{allowed: true}, registration,
		&lifecycleCommandRepositoryStub{}, &lifecycleAuditorStub{}, sender)
	_, err := service.Create(context.Background(), CreateAdminUserCommand{
		ActorUserID: "actor-1", Email: "person@example.test",
	})
	require.ErrorIs(t, err, ErrAdminUserEmailConflict)
	require.Empty(t, sender.message.To)
}

func TestAdminUserLifecycleUpdateUsesUpdatePermissionAndAuditsTransaction(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	transaction := &lifecycleTransactionStub{}
	query := &lifecycleQueryStub{detail: lifecycleAdminUserDetail(now)}
	commands := &lifecycleCommandRepositoryStub{updatedUser: query.detail.User, updatedProfile: query.detail.Profile}
	authorizer := &lifecycleAuthorizerStub{allowed: true}
	auditor := &lifecycleAuditorStub{transaction: transaction}
	service := newAdminUserLifecycleForTest(t, now, transaction, authorizer,
		&lifecycleRegistrationStub{}, commands, auditor, &lifecycleMailSenderStub{},
		withLifecycleQuery(query))
	result, err := service.Update(context.Background(), UpdateAdminUserCommand{
		ActorUserID: "actor-1", RequestID: "request-1", UserID: query.detail.User.ID,
		ExpectedVersion: 1, ExpectedProfileVersion: 1, Status: identitydomain.UserStatusDisabled,
		DisplayName: " Updated Person ", Timezone: "Europe/Paris", PreferredLocale: "en",
	})
	require.NoError(t, err)
	require.Equal(t, "Updated Person", result.Profile.DisplayName)
	require.Equal(t, "identity.users.update.system", authorizer.permission.String())
	require.True(t, commands.updateCalled)
	require.True(t, auditor.calledInTransaction)
}

func TestAdminUserLifecyclePasswordResetRequiresVerifiedActiveUserAndInvalidatesTransactionally(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	transaction := &lifecycleTransactionStub{}
	query := &lifecycleQueryStub{detail: lifecycleAdminUserDetail(now)}
	commands := &lifecycleCommandRepositoryStub{}
	authorizer := &lifecycleAuthorizerStub{allowed: true}
	auditor := &lifecycleAuditorStub{transaction: transaction}
	sender := &lifecycleMailSenderStub{}
	service := newAdminUserLifecycleForTest(t, now, transaction, authorizer,
		&lifecycleRegistrationStub{}, commands, auditor, sender, withLifecycleQuery(query))
	err := service.RequestPasswordReset(context.Background(), RequestAdminUserPasswordResetCommand{
		ActorUserID: "actor-1", RequestID: "request-1", UserID: query.detail.User.ID,
	})
	require.NoError(t, err)
	require.Equal(t, "identity.users.password_reset.system", authorizer.permission.String())
	require.True(t, commands.resetCalled)
	require.True(t, commands.resetInvalidatedSessions)
	require.True(t, auditor.calledInTransaction)
	require.Contains(t, sender.message.Text, "/identity/reset-password?token=")
	require.NotContains(t, sender.message.Text, "activation")
	require.NotContains(t, auditor.event.Action, "token")
}

func TestAdminUserLifecyclePasswordResetRejectsUnverifiedUser(t *testing.T) {
	now := time.Now().UTC()
	detail := lifecycleAdminUserDetail(now)
	detail.EmailVerified = false
	commands := &lifecycleCommandRepositoryStub{}
	service := newAdminUserLifecycleForTest(t, now, &lifecycleTransactionStub{},
		&lifecycleAuthorizerStub{allowed: true}, &lifecycleRegistrationStub{}, commands,
		&lifecycleAuditorStub{}, &lifecycleMailSenderStub{},
		withLifecycleQuery(&lifecycleQueryStub{detail: detail}))
	err := service.RequestPasswordReset(context.Background(), RequestAdminUserPasswordResetCommand{
		ActorUserID: "actor-1", UserID: detail.User.ID,
	})
	require.ErrorIs(t, err, ErrAdminUserPasswordResetConflict)
	require.False(t, commands.resetCalled)
}

func TestAdminUserLifecycleDeniedActorCannotMutate(t *testing.T) {
	registration := &lifecycleRegistrationStub{}
	service := newAdminUserLifecycleForTest(t, time.Now().UTC(), &lifecycleTransactionStub{},
		&lifecycleAuthorizerStub{allowed: false}, registration,
		&lifecycleCommandRepositoryStub{}, &lifecycleAuditorStub{}, &lifecycleMailSenderStub{})
	_, err := service.Create(context.Background(), CreateAdminUserCommand{
		ActorUserID: "actor-1", Email: "person@example.test",
	})
	require.ErrorIs(t, err, ErrAdminUserLifecycleDenied)
	require.Empty(t, registration.command.User.ID)
}

func TestAdminUserLifecycleUpdatePropagatesVersionConflict(t *testing.T) {
	now := time.Now().UTC()
	query := &lifecycleQueryStub{detail: lifecycleAdminUserDetail(now)}
	commands := &lifecycleCommandRepositoryStub{updateErr: ports.ErrAdminUserConflict}
	service := newAdminUserLifecycleForTest(t, now, &lifecycleTransactionStub{},
		&lifecycleAuthorizerStub{allowed: true}, &lifecycleRegistrationStub{}, commands,
		&lifecycleAuditorStub{}, &lifecycleMailSenderStub{}, withLifecycleQuery(query))
	_, err := service.Update(context.Background(), UpdateAdminUserCommand{
		ActorUserID: "actor-1", UserID: query.detail.User.ID,
		ExpectedVersion: 2, ExpectedProfileVersion: 1,
		Status: identitydomain.UserStatusActive, Timezone: "UTC",
	})
	require.ErrorIs(t, err, ports.ErrAdminUserConflict)
}

type lifecycleTestOption func(*AdminUserLifecycleDependencies)

func withLifecycleQuery(query ports.AdminUserQueryRepository) lifecycleTestOption {
	return func(dependencies *AdminUserLifecycleDependencies) { dependencies.Query = query }
}

func newAdminUserLifecycleForTest(
	t *testing.T,
	now time.Time,
	transaction *lifecycleTransactionStub,
	authorizer *lifecycleAuthorizerStub,
	registration *lifecycleRegistrationStub,
	commands *lifecycleCommandRepositoryStub,
	auditor *lifecycleAuditorStub,
	sender *lifecycleMailSenderStub,
	options ...lifecycleTestOption,
) *AdminUserLifecycleService {
	t.Helper()
	dependencies := AdminUserLifecycleDependencies{
		Transactions: transaction, Authorizer: authorizer,
		Query:        &lifecycleQueryStub{detail: lifecycleAdminUserDetail(now)},
		Registration: registration, Commands: commands, Auditor: auditor,
		Activations:    lifecycleActivationPreparer{now: now},
		PasswordResets: lifecyclePasswordResetPreparer{now: now},
		Sender:         sender, NewID: func() (string, error) { return "018f1f64-7b2a-7c10-8bf2-3c40d5f67586", nil },
		Now: func() time.Time { return now }, Origin: "https://site.example.test",
		Logger: slog.New(slog.NewTextHandler(ioDiscardWriter{}, nil)),
	}
	for _, option := range options {
		option(&dependencies)
	}
	service, err := NewAdminUserLifecycleService(dependencies)
	require.NoError(t, err)
	return service
}

func lifecycleAdminUserDetail(now time.Time) ports.AdminUserDetail {
	return ports.AdminUserDetail{
		User: identitydomain.User{ID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", Email: "person@example.test",
			Status: identitydomain.UserStatusActive, AuthorizationVersion: 1, CreatedAt: now.Add(-time.Hour), UpdatedAt: now},
		Profile: identitydomain.Profile{UserID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", DisplayName: "Person",
			Timezone: "UTC", Version: 1, CreatedAt: now.Add(-time.Hour), UpdatedAt: now},
		EmailVerified: true,
	}
}

type lifecycleTransactionStub struct {
	called bool
	inCall bool
}

func (stub *lifecycleTransactionStub) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	stub.called = true
	stub.inCall = true
	defer func() { stub.inCall = false }()
	return operation(ctx)
}

type lifecycleAuthorizerStub struct {
	allowed    bool
	permission authdomain.PermissionKey
}

func (stub *lifecycleAuthorizerStub) Allowed(_ context.Context, _ string, permission authdomain.PermissionKey) (bool, error) {
	stub.permission = permission
	return stub.allowed, nil
}

type lifecycleRegistrationStub struct {
	command   ports.CreateUnverifiedUserCommand
	createErr error
}

func (stub *lifecycleRegistrationStub) CreateUnverifiedUser(_ context.Context, command ports.CreateUnverifiedUserCommand) error {
	stub.command = command
	return stub.createErr
}
func (*lifecycleRegistrationStub) FindPendingUserByEmail(context.Context, string) (identitydomain.User, error) {
	return identitydomain.User{}, ports.ErrActivationUserNotFound
}
func (*lifecycleRegistrationStub) IssueActivation(context.Context, string, identitydomain.OneTimeToken, identitydomain.EncryptedTokenDelivery) error {
	return nil
}
func (*lifecycleRegistrationStub) MarkActivationDelivered(context.Context, string, time.Time) error {
	return nil
}
func (*lifecycleRegistrationStub) FindActivationToken(context.Context, string) (ports.ActivationTokenMetadata, error) {
	return ports.ActivationTokenMetadata{}, ports.ErrActivationTokenNotFound
}
func (*lifecycleRegistrationStub) CompleteActivation(context.Context, ports.CompleteActivationCommand) error {
	return nil
}

type lifecycleQueryStub struct{ detail ports.AdminUserDetail }

func (*lifecycleQueryStub) ListAdminUsers(context.Context, ports.AdminUserListFilter) (ports.AdminUserPage, error) {
	return ports.AdminUserPage{}, nil
}
func (stub *lifecycleQueryStub) FindAdminUser(context.Context, string) (ports.AdminUserDetail, error) {
	return stub.detail, nil
}

type lifecycleCommandRepositoryStub struct {
	updatedUser              identitydomain.User
	updatedProfile           identitydomain.Profile
	updateErr                error
	updateCalled             bool
	updateCommand            ports.UpdateAdminUserCommand
	resetCalled              bool
	resetInvalidatedSessions bool
}

func (*lifecycleCommandRepositoryStub) UpdateUserStatus(context.Context, string, int64, identitydomain.UserStatus, time.Time) (identitydomain.User, error) {
	return identitydomain.User{}, nil
}
func (stub *lifecycleCommandRepositoryStub) UpdateAdminUser(_ context.Context, command ports.UpdateAdminUserCommand) (identitydomain.User, identitydomain.Profile, error) {
	stub.updateCalled = true
	stub.updateCommand = command
	if stub.updateErr != nil {
		return identitydomain.User{}, identitydomain.Profile{}, stub.updateErr
	}
	return stub.updatedUser, command.Profile, nil
}
func (stub *lifecycleCommandRepositoryStub) IssueAdminPasswordReset(context.Context, ports.IssueAdminPasswordResetCommand) error {
	stub.resetCalled = true
	stub.resetInvalidatedSessions = true
	return nil
}

type lifecycleAuditorStub struct {
	transaction         *lifecycleTransactionStub
	calledInTransaction bool
	event               AdminUserLifecycleAuditEvent
}

func (*lifecycleAuditorStub) RecordUserStatusChange(context.Context, AdminUserAuditEvent) error {
	return nil
}
func (stub *lifecycleAuditorStub) RecordAdminUserLifecycle(ctx context.Context, event AdminUserLifecycleAuditEvent) error {
	stub.calledInTransaction = stub.transaction == nil || stub.transaction.inCall
	stub.event = event
	return nil
}

type lifecycleActivationPreparer struct{ now time.Time }

func (stub lifecycleActivationPreparer) Prepare(userID, email, origin string) (authapp.PreparedActivation, error) {
	return lifecycleActivationFixture(stub.now, userID, email, origin), nil
}

type lifecyclePasswordResetPreparer struct{ now time.Time }

func (stub lifecyclePasswordResetPreparer) Prepare(userID, email, origin string) (authapp.PreparedPasswordReset, error) {
	return authapp.PreparedPasswordReset{
		Token: identitydomain.OneTimeToken{ID: "reset-1", UserID: userID, Purpose: identitydomain.OneTimeTokenPurposePasswordReset,
			TokenHash: identitydomain.TokenHash{1}, HashVersion: 1, HashKeyVersion: 1,
			CreatedAt: stub.now, ExpiresAt: stub.now.Add(time.Hour)},
		Delivery: identitydomain.EncryptedTokenDelivery{TokenID: "reset-1", KeyVersion: 1, Nonce: make([]byte, 12), Ciphertext: make([]byte, 32), CreatedAt: stub.now, ExpiresAt: stub.now.Add(time.Hour)},
		Message:  mail.Message{To: email, Subject: "Reset your password", Text: origin + "/identity/reset-password?token=reset-secret"},
	}, nil
}

func lifecycleActivationFixture(now time.Time, userID, email, origin string) authapp.PreparedActivation {
	return authapp.PreparedActivation{
		Token: identitydomain.OneTimeToken{ID: "activation-1", UserID: userID, Purpose: identitydomain.OneTimeTokenPurposeUserActivation,
			TokenHash: identitydomain.TokenHash{1}, HashVersion: 1, HashKeyVersion: 1,
			CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
		Delivery: identitydomain.EncryptedTokenDelivery{TokenID: "activation-1", KeyVersion: 1, Nonce: make([]byte, 12), Ciphertext: make([]byte, 32), CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
		Message:  mail.Message{To: email, Subject: "Set your password", Text: origin + "/identity/activate?token=activation-secret"},
	}
}

type lifecycleMailSenderStub struct{ message mail.Message }

func (stub *lifecycleMailSenderStub) Send(_ context.Context, message mail.Message) error {
	stub.message = message
	return nil
}

type ioDiscardWriter struct{}

func (ioDiscardWriter) Write(data []byte) (int, error) { return len(data), nil }

var _ database.Transactor = (*lifecycleTransactionStub)(nil)
