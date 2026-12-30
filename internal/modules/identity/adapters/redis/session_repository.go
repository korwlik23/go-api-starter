// Package redis keeps identity sessions in Redis.
package redis

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
	goredis "github.com/redis/go-redis/v9"
)

const maximumPurgeBatch = 10_000

var ErrInvalidSessionRepository = errors.New("invalid redis session repository")

// SessionRepository stores one hash per session, removed by Redis when the
// session expires, and one sorted set of session hashes per user.
//
// The per-user set has no expiry on purpose: losing it early would hide live
// sessions from their owner. It is pruned on every sign-in.
type SessionRepository struct {
	client *redis.Client
}

func NewSessionRepository(client *redis.Client) (*SessionRepository, error) {
	if client == nil {
		return nil, ErrInvalidSessionRepository
	}
	return &SessionRepository{client: client}, nil
}

// Scripts make each change atomic. KEYS holds the two key prefixes, so they
// need a single Redis server, not a cluster.
const scriptHelpers = `
local sessions, users = KEYS[1], KEYS[2]
local function remove(hash)
  local user = redis.call('HGET', sessions .. hash, 'user')
  if user and user ~= '' then
    redis.call('ZREM', users .. user, hash)
  end
  return redis.call('DEL', sessions .. hash)
end
local function create(i)
  local hash, user, expires = ARGV[i], ARGV[i + 1], ARGV[i + 2]
  local key = sessions .. hash
  redis.call('HSET', key, 'user', user, 'id', ARGV[i + 4], 'csrf', ARGV[i + 5], 'state', ARGV[i + 6],
    'version', ARGV[i + 7], 'idle', ARGV[i + 8], 'absolute', ARGV[i + 9], 'created', ARGV[i + 10])
  redis.call('PEXPIREAT', key, expires)
  if user ~= '' then
    redis.call('ZREMRANGEBYSCORE', users .. user, '-inf', ARGV[i + 3])
    redis.call('ZADD', users .. user, expires, hash)
  end
end
`

var (
	createScript = goredis.NewScript(scriptHelpers + `
if redis.call('EXISTS', sessions .. ARGV[1]) == 1 then return 0 end
create(1)
return 1`)

	// ARGV: current hash, required state or '', replacement.
	replaceScript = goredis.NewScript(scriptHelpers + `
local state = redis.call('HGET', sessions .. ARGV[1], 'state')
if not state or (ARGV[2] ~= '' and state ~= ARGV[2]) then return 0 end
if redis.call('EXISTS', sessions .. ARGV[3]) == 1 then return 0 end
remove(ARGV[1])
create(3)
return 1`)

	revokeScript = goredis.NewScript(scriptHelpers + `return remove(ARGV[1])`)

	revokeOwnedScript = goredis.NewScript(scriptHelpers + `
for _, hash in ipairs(redis.call('ZRANGE', users .. ARGV[1], 0, -1)) do
  if redis.call('HGET', sessions .. hash, 'id') == ARGV[2] then return remove(hash) end
end
return 0`)

	revokeUserScript = goredis.NewScript(scriptHelpers + `
for _, hash in ipairs(redis.call('ZRANGE', users .. ARGV[1], 0, -1)) do
  redis.call('DEL', sessions .. hash)
end
return redis.call('DEL', users .. ARGV[1])`)

	replaceCSRFScript = goredis.NewScript(scriptHelpers + `
local key, now = sessions .. ARGV[1], tonumber(ARGV[3])
local expiry = redis.call('HMGET', key, 'idle', 'absolute')
if not expiry[1] or tonumber(expiry[1]) <= now or tonumber(expiry[2]) <= now then return 0 end
redis.call('HSET', key, 'csrf', ARGV[2])
return 1`)
)

func (repository *SessionRepository) sessionPrefix() string { return repository.client.Key("session:") }
func (repository *SessionRepository) userPrefix() string {
	return repository.client.Key("user-sessions:")
}

func (repository *SessionRepository) run(
	ctx context.Context, action string, script *goredis.Script, arguments ...any,
) (bool, error) {
	changed, err := script.Run(ctx, repository.client.Commands(),
		[]string{repository.sessionPrefix(), repository.userPrefix()}, arguments...).Int64()
	if err != nil {
		return false, fmt.Errorf("%s: %w", action, redis.Error(err))
	}
	return changed > 0, nil
}

func (repository *SessionRepository) Create(ctx context.Context, session identitydomain.Session) error {
	created, err := repository.run(ctx, "create session", createScript, encodeSession(session)...)
	if err != nil {
		return err
	}
	if !created {
		return errors.New("create session: token hash already exists")
	}
	return nil
}

func (repository *SessionRepository) FindByTokenHash(
	ctx context.Context, hash identitydomain.TokenHash,
) (identitydomain.Session, error) {
	fields, err := repository.client.Commands().HGetAll(ctx, repository.sessionPrefix()+encodeHash(hash)).Result()
	if err != nil {
		return identitydomain.Session{}, fmt.Errorf("find session: %w", redis.Error(err))
	}
	if len(fields) == 0 {
		return identitydomain.Session{}, ports.ErrSessionNotFound
	}
	return decodeSession(hash, fields)
}

// RevokeByTokenHash deletes the session, so later lookups do not find it.
func (repository *SessionRepository) RevokeByTokenHash(
	ctx context.Context, hash identitydomain.TokenHash, _ time.Time,
) (bool, error) {
	return repository.run(ctx, "revoke session", revokeScript, encodeHash(hash))
}

func (repository *SessionRepository) RevokeOwnedByID(
	ctx context.Context, userID, sessionID string, _ time.Time,
) (bool, error) {
	return repository.run(ctx, "revoke owned session", revokeOwnedScript, canonicalID(userID), canonicalID(sessionID))
}

func (repository *SessionRepository) RevokeByUser(ctx context.Context, userID string, _ time.Time) error {
	_, err := repository.run(ctx, "revoke user sessions", revokeUserScript, canonicalID(userID))
	return err
}

func (repository *SessionRepository) Rotate(
	ctx context.Context, currentHash identitydomain.TokenHash, replacement identitydomain.Session,
) error {
	replaced, err := repository.replace(ctx, "rotate session", currentHash, "", replacement)
	if err == nil && !replaced {
		return fmt.Errorf("rotate session: %w", ports.ErrSessionRotationConflict)
	}
	return err
}

func (repository *SessionRepository) ReplacePending(
	ctx context.Context, pendingHash identitydomain.TokenHash, replacement identitydomain.Session,
) (bool, error) {
	return repository.replace(ctx, "replace pending session", pendingHash,
		identitydomain.SessionStateMFAPending, replacement)
}

func (repository *SessionRepository) replace(
	ctx context.Context, action string, current identitydomain.TokenHash,
	required identitydomain.SessionState, replacement identitydomain.Session,
) (bool, error) {
	arguments := append([]any{encodeHash(current), string(required)}, encodeSession(replacement)...)
	return repository.run(ctx, action, replaceScript, arguments...)
}

func (repository *SessionRepository) ReplaceCSRFTokenHash(
	ctx context.Context, sessionHash, csrfHash identitydomain.TokenHash, now time.Time,
) (bool, error) {
	return repository.run(ctx, "replace session csrf token", replaceCSRFScript,
		encodeHash(sessionHash), encodeHash(csrfHash), now.UnixMicro())
}

func (repository *SessionRepository) ListActiveByUser(
	ctx context.Context, userID string, now time.Time,
) ([]identitydomain.Session, error) {
	commands := repository.client.Commands()
	hashes, err := commands.ZRange(ctx, repository.userPrefix()+canonicalID(userID), 0, -1).Result()
	if err != nil {
		return nil, fmt.Errorf("list active sessions: %w", redis.Error(err))
	}
	sessions := make([]identitydomain.Session, 0, len(hashes))
	if len(hashes) == 0 {
		return sessions, nil
	}
	pipeline := commands.Pipeline()
	replies := make([]*goredis.MapStringStringCmd, len(hashes))
	for index, hash := range hashes {
		replies[index] = pipeline.HGetAll(ctx, repository.sessionPrefix()+hash)
	}
	if _, err := pipeline.Exec(ctx); err != nil {
		return nil, fmt.Errorf("list active sessions: %w", redis.Error(err))
	}
	for index, reply := range replies {
		if len(reply.Val()) == 0 {
			continue
		}
		hash, err := decodeHash(hashes[index])
		if err != nil {
			return nil, err
		}
		session, err := decodeSession(hash, reply.Val())
		if err != nil {
			return nil, err
		}
		if session.ValidateAt(now) == nil {
			sessions = append(sessions, session)
		}
	}
	sort.SliceStable(sessions, func(i, j int) bool { return sessions[i].CreatedAt.After(sessions[j].CreatedAt) })
	return sessions, nil
}

// PurgeExpired has nothing to delete: Redis expires sessions itself.
func (repository *SessionRepository) PurgeExpired(_ context.Context, _ time.Time, limit int) (int64, error) {
	if limit < 1 || limit > maximumPurgeBatch {
		return 0, ports.ErrInvalidPurgeLimit
	}
	return 0, nil
}

// encodeSession lists the arguments in the order the create helper reads them.
func encodeSession(session identitydomain.Session) []any {
	user, version := "", ""
	if session.UserID != nil {
		user = canonicalID(*session.UserID)
	}
	if session.AuthorizationVersion != nil {
		version = strconv.FormatInt(*session.AuthorizationVersion, 10)
	}
	expires := session.AbsoluteExpiresAt
	if session.IdleExpiresAt.Before(expires) {
		expires = session.IdleExpiresAt
	}
	return []any{
		encodeHash(session.TokenHash), user, expires.UnixMilli(), session.CreatedAt.UnixMilli(),
		canonicalID(session.ID), encodeHash(session.CSRFTokenHash), string(session.State), version,
		session.IdleExpiresAt.UnixMicro(), session.AbsoluteExpiresAt.UnixMicro(), session.CreatedAt.UnixMicro(),
	}
}

func decodeSession(hash identitydomain.TokenHash, fields map[string]string) (identitydomain.Session, error) {
	csrf, err := decodeHash(fields["csrf"])
	if err != nil {
		return identitydomain.Session{}, err
	}
	session := identitydomain.Session{
		ID: fields["id"], TokenHash: hash, CSRFTokenHash: csrf, State: identitydomain.SessionState(fields["state"]),
	}
	for name, target := range map[string]*time.Time{
		"idle": &session.IdleExpiresAt, "absolute": &session.AbsoluteExpiresAt, "created": &session.CreatedAt,
	} {
		micros, err := strconv.ParseInt(fields[name], 10, 64)
		if err != nil {
			return identitydomain.Session{}, fmt.Errorf("decode session %s time: %w", name, ErrInvalidSessionRepository)
		}
		*target = time.UnixMicro(micros).UTC()
	}
	if user := fields["user"]; user != "" {
		session.UserID = &user
	}
	if value := fields["version"]; value != "" {
		version, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return identitydomain.Session{}, fmt.Errorf("decode session version: %w", ErrInvalidSessionRepository)
		}
		session.AuthorizationVersion = &version
	}
	return session, nil
}

func encodeHash(hash identitydomain.TokenHash) string { return hex.EncodeToString(hash[:]) }

func decodeHash(value string) (identitydomain.TokenHash, error) {
	decoded, err := hex.DecodeString(value)
	if err != nil {
		return identitydomain.TokenHash{}, fmt.Errorf("decode session hash: %w", ErrInvalidSessionRepository)
	}
	return identitydomain.NewTokenHash(decoded)
}

func canonicalID(id string) string { return strings.ToLower(id) }

var _ ports.SessionStore = (*SessionRepository)(nil)
