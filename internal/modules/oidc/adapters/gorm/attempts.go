// Package gorm stores started sign-ins and links between users and providers.
package gorm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	gormdb "gorm.io/gorm"
)

var ErrInvalidRepository = errors.New("oidc: invalid repository")

type Attempts struct{ connections database.ConnectionProvider }

type attemptRecord struct {
	SessionHash []byte    `gorm:"column:session_hash"`
	Provider    string    `gorm:"column:provider"`
	ExpiresAt   time.Time `gorm:"column:expires_at"`
}

func (attemptRecord) TableName() string { return "oidc_login_attempts" }

func NewAttempts(connections database.ConnectionProvider) (*Attempts, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &Attempts{connections: connections}, nil
}

func (attempts *Attempts) Save(ctx context.Context, attempt ports.Attempt, now time.Time) error {
	db, err := attempts.connections.Connection(ctx)
	if err != nil {
		return err
	}
	if err := db.Exec("DELETE FROM oidc_login_attempts WHERE expires_at <= ?", now).Error; err != nil {
		return fmt.Errorf("remove expired oidc attempts: %w", err)
	}
	err = db.Table("oidc_login_attempts").Create(map[string]any{
		"state_hash": attempt.StateHash[:], "session_hash": attempt.SessionHash[:],
		"provider": attempt.Provider, "expires_at": attempt.ExpiresAt,
	}).Error
	if err != nil {
		return fmt.Errorf("save oidc attempt: %w", err)
	}
	return nil
}

func (attempts *Attempts) Consume(ctx context.Context, stateHash [32]byte) (ports.Attempt, error) {
	db, err := attempts.connections.Connection(ctx)
	if err != nil {
		return ports.Attempt{}, err
	}
	var record attemptRecord
	err = db.Where("state_hash = ?", stateHash[:]).Take(&record).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return ports.Attempt{}, ports.ErrNotFound
	}
	if err != nil {
		return ports.Attempt{}, fmt.Errorf("find oidc attempt: %w", err)
	}
	// Of two requests with the same state, only the one that deletes the row goes on.
	deleted := db.Exec("DELETE FROM oidc_login_attempts WHERE state_hash = ?", stateHash[:])
	if deleted.Error != nil {
		return ports.Attempt{}, fmt.Errorf("consume oidc attempt: %w", deleted.Error)
	}
	if deleted.RowsAffected != 1 || len(record.SessionHash) != 32 {
		return ports.Attempt{}, ports.ErrNotFound
	}
	return ports.Attempt{
		StateHash: stateHash, SessionHash: [32]byte(record.SessionHash),
		Provider: record.Provider, ExpiresAt: record.ExpiresAt.UTC(),
	}, nil
}

var _ ports.Attempts = (*Attempts)(nil)
