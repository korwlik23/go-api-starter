package app

import (
	"context"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modular"
	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

func TestBootstrapCreatesDynamicPermissionDrivenFoundationOnce(t *testing.T) {
	t.Parallel()

	store := &bootstrapStoreFake{
		state: BootstrapState{Status: BootstrapAbsent},
	}
	auditor := &bootstrapAuditorFake{}
	bootstrap := newBootstrapForTest(t, store, auditor)

	result, err := bootstrap.Execute(context.Background(), BootstrapCommand{
		Email:           "Owner@Example.Test",
		Password:        "correct horse battery staple",
		AccountSlug:     "personal",
		AccountRoleName: "Account Manager",
		SystemRoleName:  "System Manager",
	})

	require.NoError(t, err)
	require.True(t, result.Created)
	require.True(t, store.created)
	// Optional module permissions are granted too; they take effect only once the module is enabled.
	require.Len(t, store.record.Permissions, 54)
	require.NotEmpty(t, store.record.AccountRoleID)
	require.NotEmpty(t, store.record.SystemRoleID)
	require.NotEmpty(t, store.record.MembershipRoleAssignmentID)
	require.NotEmpty(t, store.record.SystemRoleAssignmentID)
	require.NotEqual(t, store.record.AccountRoleID, store.record.SystemRoleID)
	require.Equal(t, "owner@example.test", store.record.Email)
	require.Equal(t, "hashed-password", store.record.PasswordHash)
	require.Equal(t, 1, auditor.calls)
	require.Equal(t, auditdomain.ScopeSystem, auditor.command.Scope)
	require.Equal(t, "bootstrap.foundation.created", auditor.command.Action)
}

func TestBootstrapUsesOptionalDeterministicIDsForLocalSeed(t *testing.T) {
	t.Parallel()

	store := &bootstrapStoreFake{state: BootstrapState{Status: BootstrapAbsent}}
	bootstrap := newBootstrapForTest(t, store, &bootstrapAuditorFake{})

	command := BootstrapCommand{
		Email:           "owner@example.test",
		Password:        "correct horse battery staple",
		AccountSlug:     "personal",
		AccountRoleName: "Account Manager",
		SystemRoleName:  "System Manager",
		AccountID:       "018f1f64-7b2a-7c10-8bf2-3c40d5f67590",
		UserID:          "018f1f64-7b2a-7c10-8bf2-3c40d5f67591",
		MembershipID:    "018f1f64-7b2a-7c10-8bf2-3c40d5f67592",
		AccountRoleID:   "018f1f64-7b2a-7c10-8bf2-3c40d5f67593",
		SystemRoleID:    "018f1f64-7b2a-7c10-8bf2-3c40d5f67594",
	}
	_, err := bootstrap.Execute(context.Background(), command)

	require.NoError(t, err)
	require.Equal(t, "018f1f64-7b2a-7c10-8bf2-3c40d5f67590", store.record.AccountID)
	require.Equal(t, "018f1f64-7b2a-7c10-8bf2-3c40d5f67591", store.record.UserID)
	require.Equal(t, "018f1f64-7b2a-7c10-8bf2-3c40d5f67592", store.record.MembershipID)
	second, err := bootstrap.Execute(context.Background(), command)
	require.NoError(t, err)
	require.False(t, second.Created)
}

func TestBootstrapRerunVerifiesIDsAndMappingsWithoutAuditing(t *testing.T) {
	t.Parallel()

	store := &bootstrapStoreFake{
		state: BootstrapState{
			Status:    BootstrapPresent,
			AccountID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67585",
			UserID:    "018f1f64-7b2a-7c10-8bf2-3c40d5f67586",
		},
	}
	auditor := &bootstrapAuditorFake{}
	bootstrap := newBootstrapForTest(t, store, auditor)

	result, err := bootstrap.Execute(context.Background(), BootstrapCommand{
		Email:           "owner@example.test",
		Password:        "correct horse battery staple",
		AccountSlug:     "personal",
		AccountRoleName: "Renamed Account Role",
		SystemRoleName:  "Renamed System Role",
	})

	require.NoError(t, err)
	require.False(t, result.Created)
	require.True(t, store.verified)
	require.False(t, store.created)
	require.Zero(t, auditor.calls)
}

func TestBootstrapRejectsPartialExistingFoundation(t *testing.T) {
	t.Parallel()

	store := &bootstrapStoreFake{
		state: BootstrapState{Status: BootstrapPartial},
	}
	bootstrap := newBootstrapForTest(t, store, &bootstrapAuditorFake{})

	_, err := bootstrap.Execute(context.Background(), BootstrapCommand{
		Email:           "owner@example.test",
		Password:        "correct horse battery staple",
		AccountSlug:     "personal",
		AccountRoleName: "Account Manager",
		SystemRoleName:  "System Manager",
	})

	require.ErrorIs(t, err, ErrBootstrapConflict)
	require.False(t, store.created)
}

type bootstrapStoreFake struct {
	state    BootstrapState
	record   BootstrapRecord
	created  bool
	verified bool
}

func (store *bootstrapStoreFake) WithinBootstrap(
	ctx context.Context,
	operation func(context.Context, BootstrapSession) error,
) error {
	return operation(ctx, store)
}

func (store *bootstrapStoreFake) Inspect(
	context.Context,
	string,
	string,
) (BootstrapState, error) {
	return store.state, nil
}

func (store *bootstrapStoreFake) Create(
	_ context.Context,
	record BootstrapRecord,
) error {
	store.created = true
	store.record = record
	store.state = BootstrapState{Status: BootstrapPresent, AccountID: record.AccountID, UserID: record.UserID}
	return nil
}

func (store *bootstrapStoreFake) Verify(
	_ context.Context,
	record BootstrapRecord,
) error {
	store.verified = true
	store.record = record
	return nil
}

type bootstrapAuditorFake struct {
	command auditapp.AppendCommand
	calls   int
}

func (auditor *bootstrapAuditorFake) Execute(
	_ context.Context,
	command auditapp.AppendCommand,
) (auditdomain.Event, error) {
	auditor.calls++
	auditor.command = command
	return auditdomain.Event{}, nil
}

type discardEvents struct{}

func (discardEvents) Publish(context.Context, events.Event) error { return nil }

type bootstrapPasswordHasherFake struct{}

func (bootstrapPasswordHasherFake) Hash(string) (string, error) {
	return "hashed-password", nil
}

func newBootstrapForTest(
	t *testing.T,
	store BootstrapStore,
	auditor bootstrapAuditor,
) *Bootstrap {
	t.Helper()

	sequence := 0
	bootstrap, err := NewBootstrap(BootstrapDependencies{
		Store:     store,
		Auditor:   auditor,
		Events:    discardEvents{},
		Passwords: bootstrapPasswordHasherFake{},
		Modules: func() (*modular.Registry, error) {
			return Modules()
		},
		NewID: func() (string, error) {
			sequence++
			return []string{
				"018f1f64-7b2a-7c10-8bf2-3c40d5f67585",
				"018f1f64-7b2a-7c10-8bf2-3c40d5f67586",
				"018f1f64-7b2a-7c10-8bf2-3c40d5f67587",
				"018f1f64-7b2a-7c10-8bf2-3c40d5f67588",
				"018f1f64-7b2a-7c10-8bf2-3c40d5f67589",
			}[sequence-1], nil
		},
	})
	require.NoError(t, err)
	return bootstrap
}

func TestBootstrapPermissionCatalogMarksOptionalModulePermissions(t *testing.T) {
	t.Parallel()

	migrations := []modular.Migration{{Dialect: "postgres"}, {Dialect: "mariadb"}, {Dialect: "mysql"}}
	registry, err := modular.NewRegistry([]modular.Manifest{
		{
			ID: "core_base", Tier: modular.TierCore, Migrations: migrations,
			Permissions: []modular.Permission{{Key: "core_base.items.read.system", Scope: modular.ScopeSystem, Tier: modular.TierCore}},
		},
		{
			ID: "optional_keys", Tier: modular.TierOptional, Disableable: true,
			Dependencies: []string{"core_base"}, Migrations: migrations,
			Permissions: []modular.Permission{{Key: "optional_keys.keys.manage.own", Scope: modular.ScopeOwn, Tier: modular.TierOptional}},
		},
	})
	require.NoError(t, err)
	optional := map[string]bool{}
	for _, permission := range bootstrapPermissionCatalog(registry) {
		optional[permission.Key] = permission.Optional
	}
	require.True(t, optional["optional_keys.keys.manage.own"])
	require.False(t, optional["core_base.items.read.system"])
}

func TestBootstrapPermissionUsability(t *testing.T) {
	t.Parallel()

	core := BootstrapPermission{Key: "settings.global.read.system", Scope: modular.ScopeSystem}
	optional := BootstrapPermission{Key: "optional_keys.keys.read.own", Scope: modular.ScopeOwn, Optional: true}
	require.True(t, bootstrapPermissionUsable(core, bootstrapPermissionRecord{Key: core.Key, Scope: "system", Active: true}))
	require.False(t, bootstrapPermissionUsable(core, bootstrapPermissionRecord{Key: core.Key, Scope: "system", Active: false}))
	require.True(t, bootstrapPermissionUsable(optional, bootstrapPermissionRecord{Key: optional.Key, Scope: "own", Active: false}))
	require.False(t, bootstrapPermissionUsable(optional, bootstrapPermissionRecord{Key: optional.Key, Scope: "any", Active: false}))
	require.False(t, bootstrapPermissionUsable(optional, bootstrapPermissionRecord{Key: "other.key.read.own", Scope: "own", Active: true}))
}
