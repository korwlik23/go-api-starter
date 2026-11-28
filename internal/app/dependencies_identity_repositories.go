package app

import (
	identitygorm "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	gormdb "gorm.io/gorm"
)

// Identity repositories: GORM adapters for users, sessions, MFA and recovery.
type identityRepositories struct {
	users        *identitygorm.UserRepository
	passwords    *identitygorm.PasswordRepository
	sessions     *identitygorm.SessionRepository
	attempts     *identitygorm.AuthAttemptRepository
	mfa          *identitygorm.MFARepository
	oneTime      *identitygorm.OneTimeTokenRepository
	profiles     *identitygorm.ProfileRepository
	registration *identitygorm.RegistrationRepository
}

func newIdentityRepositories(
	db *gormdb.DB,
	transactions database.ConnectionProvider,
) (identityRepositories, error) {
	users, err := identitygorm.NewUserRepository(db)
	if err != nil {
		return identityRepositories{}, err
	}
	passwords, err := identitygorm.NewPasswordRepository(db)
	if err != nil {
		return identityRepositories{}, err
	}
	sessions, err := identitygorm.NewSessionRepository(db)
	if err != nil {
		return identityRepositories{}, err
	}
	attempts, err := identitygorm.NewAuthAttemptRepository(db)
	if err != nil {
		return identityRepositories{}, err
	}
	mfa, err := identitygorm.NewMFARepository(db)
	if err != nil {
		return identityRepositories{}, err
	}
	oneTime, err := identitygorm.NewOneTimeTokenRepository(db)
	if err != nil {
		return identityRepositories{}, err
	}
	profiles, err := identitygorm.NewProfileRepository(db)
	if err != nil {
		return identityRepositories{}, err
	}
	registration, err := identitygorm.NewRegistrationRepositoryWithDependencies(
		transactions, db.Dialector.Name(),
	)
	if err != nil {
		return identityRepositories{}, err
	}
	return identityRepositories{
		users: users, passwords: passwords, sessions: sessions,
		attempts: attempts, mfa: mfa, oneTime: oneTime, profiles: profiles,
		registration: registration,
	}, nil
}
