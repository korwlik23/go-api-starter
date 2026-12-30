package app

import (
	"errors"

	accountsgorm "github.com/korwlik23/go-api-starter/internal/modules/accounts/adapters/gorm"
	identitygorm "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/gorm"
	identityredis "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/redis"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
	gormdb "gorm.io/gorm"
)

const redisSessionStore = "redis"

// sessionStorage is the one place sessions live. Repositories that change
// sessions inside a transaction get them from bind.
type sessionStorage struct {
	store ports.SessionStore
	bind  identitygorm.SessionBinder
}

func buildSessionStorage(
	cfg config.SessionConfig,
	db *gormdb.DB,
	client *redis.Client,
) (sessionStorage, error) {
	switch cfg.Store {
	case "", "database":
		store, err := identitygorm.NewSessionRepository(db)
		if err != nil {
			return sessionStorage{}, err
		}
		return sessionStorage{store: store, bind: identitygorm.DatabaseSessions}, nil
	case redisSessionStore:
		store, err := identityredis.NewSessionRepository(client)
		if err != nil {
			return sessionStorage{}, err
		}
		return sessionStorage{
			store: store,
			bind:  func(*gormdb.DB) ports.SessionWriter { return store },
		}, nil
	default:
		return sessionStorage{}, errors.New("session: unsupported store")
	}
}

func (storage sessionStorage) bindRevoker(tx *gormdb.DB) accountsgorm.SessionRevoker {
	return storage.bind(tx)
}
