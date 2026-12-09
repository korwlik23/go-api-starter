package application

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/crypto"
)

var testNow = time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)

type memoryRepository struct {
	keys      map[string]domain.APIKey
	takenOnce map[string]bool
	touched   []string
	touchErr  error
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{keys: map[string]domain.APIKey{}, takenOnce: map[string]bool{}}
}

func (repository *memoryRepository) Create(_ context.Context, key domain.APIKey) error {
	if repository.takenOnce[key.Prefix] {
		delete(repository.takenOnce, key.Prefix)
		return ports.ErrPrefixTaken
	}
	for _, existing := range repository.keys {
		if existing.Prefix == key.Prefix {
			return ports.ErrPrefixTaken
		}
	}
	repository.keys[key.ID] = key
	return nil
}

func (repository *memoryRepository) ListForOwner(_ context.Context, accountID, ownerUserID string) ([]domain.APIKey, error) {
	var result []domain.APIKey
	for _, key := range repository.keys {
		if key.AccountID == accountID && key.OwnerUserID == ownerUserID {
			result = append(result, key)
		}
	}
	return result, nil
}

func (repository *memoryRepository) FindForOwner(_ context.Context, accountID, ownerUserID, id string) (domain.APIKey, error) {
	key, ok := repository.keys[id]
	if !ok || key.AccountID != accountID || key.OwnerUserID != ownerUserID {
		return domain.APIKey{}, ports.ErrNotFound
	}
	return key, nil
}

func (repository *memoryRepository) Revoke(ctx context.Context, accountID, ownerUserID, id string, at time.Time) (domain.APIKey, error) {
	key, err := repository.FindForOwner(ctx, accountID, ownerUserID, id)
	if err != nil {
		return domain.APIKey{}, err
	}
	key = key.Revoke(at)
	repository.keys[id] = key
	return key, nil
}

func (repository *memoryRepository) FindByPrefix(_ context.Context, prefix string) (domain.APIKey, error) {
	for _, key := range repository.keys {
		if key.Prefix == prefix {
			return key, nil
		}
	}
	return domain.APIKey{}, ports.ErrNotFound
}

func (repository *memoryRepository) TouchLastUsed(_ context.Context, id string, _ time.Time) error {
	repository.touched = append(repository.touched, id)
	return repository.touchErr
}

type immediateTransactions struct{}

func (immediateTransactions) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	return operation(ctx)
}

type grantedStub []string

func (stub grantedStub) GrantedPermissions(context.Context, string, string) ([]string, error) {
	return stub, nil
}

type recordingAuditor struct {
	events []KeyAuditEvent
	err    error
}

func (auditor *recordingAuditor) RecordKeyEvent(_ context.Context, event KeyAuditEvent) error {
	if auditor.err != nil {
		return auditor.err
	}
	auditor.events = append(auditor.events, event)
	return nil
}

type ownersStub struct {
	accountID string
	active    bool
	err       error
}

func (stub ownersStub) CurrentAccount(context.Context, string) (string, bool, error) {
	return stub.accountID, stub.active, stub.err
}

func secretCodec() *crypto.TokenCodec {
	codec, err := crypto.NewTokenCodec([]byte("0123456789abcdef0123456789abcdef"), "api_keys.secret.v1")
	if err != nil {
		panic(err)
	}
	return codec
}

func sequence(values ...string) func() (string, error) {
	index := 0
	return func() (string, error) {
		if index >= len(values) {
			return "", errors.New("exhausted")
		}
		index++
		return values[index-1], nil
	}
}

func containsAll(haystack []string, needles ...string) bool {
	for _, needle := range needles {
		if !slices.Contains(haystack, needle) {
			return false
		}
	}
	return true
}
