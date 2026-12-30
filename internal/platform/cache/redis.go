package cache

import (
	"context"
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/redis"
	goredis "github.com/redis/go-redis/v9"
)

var ErrInvalidRedisOptions = errors.New("cache: invalid redis options")

const (
	entryFormat         = 1
	entryHeaderSize     = 1 + 3*8
	invalidationBatch   = 500
	invalidationTimeout = 5 * time.Second
)

type RedisOptions struct {
	MaxEntryBytes       int64
	DefaultTTL          time.Duration
	DefaultStaleIfError time.Duration
	Now                 func() time.Time
	Metrics             MetricsHook
	// OnFailure receives Redis failures, which callers of the cache never see.
	OnFailure func(operation string, err error)
}

// Redis is a cache shared by every API instance, so an invalidation on one
// instance reaches all of them.
//
// A Redis failure is a miss, never an error: invalidation runs after the
// database commit, and failing there would report a saved change as lost. An
// invalidation missed during an outage leaves entries until they expire.
type Redis struct {
	client   *redis.Client
	options  RedisOptions
	indexKey string
}

func NewRedis(client *redis.Client, options RedisOptions) (*Redis, error) {
	if client == nil || options.MaxEntryBytes < 1 || options.DefaultTTL <= 0 ||
		options.DefaultStaleIfError < 0 || options.Now == nil || options.OnFailure == nil {
		return nil, ErrInvalidRedisOptions
	}
	return &Redis{client: client, options: options, indexKey: client.Key("cache:index")}, nil
}

func (shared *Redis) Get(ctx context.Context, key Key) (Lookup, error) {
	if err := shared.check(ctx, key.Validate); err != nil {
		return Lookup{}, err
	}
	payload, err := shared.client.Commands().Get(ctx, shared.entryKey(key.Canonical())).Bytes()
	if ctx.Err() != nil {
		return Lookup{}, ctx.Err()
	}
	if err != nil && !errors.Is(err, goredis.Nil) {
		shared.fail("get", err)
	}
	lookup, ok := decodeEntry(payload)
	now := shared.options.Now().UTC()
	if err != nil || !ok || !now.Before(lookup.StaleUntil) {
		shared.record(metricMiss, key, 1)
		return Lookup{}, nil
	}
	lookup.Stale = !now.Before(lookup.ExpiresAt)
	if lookup.Stale {
		shared.record(metricStale, key, 1)
	} else {
		shared.record(metricHit, key, 1)
	}
	return lookup, nil
}

func (shared *Redis) Set(ctx context.Context, key Key, value []byte, options SetOptions) error {
	if err := shared.check(ctx, key.Validate); err != nil {
		return err
	}
	options, err := options.resolve(shared.options.DefaultTTL, shared.options.DefaultStaleIfError)
	if err != nil || len(value) == 0 {
		return ErrInvalidCacheOptions
	}
	if int64(len(value)) > shared.options.MaxEntryBytes {
		return ErrCacheEntryTooLarge
	}
	now := shared.options.Now().UTC()
	entry := Lookup{
		Value: value, StoredAt: now, ExpiresAt: now.Add(options.TTL),
		StaleUntil: now.Add(options.TTL + options.StaleIfError),
	}
	canonical := key.Canonical()
	// The index lets Invalidate visit cache entries only, not every key in a
	// Redis that also serves other data. Expired members are dropped on write.
	_, err = shared.client.Commands().TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.Set(ctx, shared.entryKey(canonical), encodeEntry(entry), options.TTL+options.StaleIfError)
		pipe.ZAdd(ctx, shared.indexKey, goredis.Z{
			Score: float64(entry.StaleUntil.UnixMilli()), Member: canonical,
		})
		pipe.ZRemRangeByScore(ctx, shared.indexKey, "-inf", strconv.FormatInt(now.UnixMilli(), 10))
		return nil
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		shared.fail("set", err)
	}
	return nil
}

func (shared *Redis) Invalidate(ctx context.Context, invalidation Invalidation) (int, error) {
	if err := shared.check(ctx, invalidation.Validate); err != nil {
		return 0, err
	}
	// The change is already committed, so a client that disconnects now must
	// not leave the old version cached.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), invalidationTimeout)
	defer cancel()

	removed, cursor := 0, uint64(0)
	for {
		found, next, err := shared.client.Commands().
			ZScan(ctx, shared.indexKey, cursor, invalidation.pattern(), invalidationBatch).Result()
		if err == nil {
			var count int
			count, err = shared.remove(ctx, found)
			removed += count
		}
		if err != nil {
			shared.fail("invalidate", err)
			break
		}
		if next == 0 {
			break
		}
		cursor = next
	}
	shared.record(metricInvalidation, Key{}, removed)
	return removed, nil
}

// remove deletes one ZSCAN page, which alternates members and scores.
func (shared *Redis) remove(ctx context.Context, page []string) (int, error) {
	if len(page) == 0 {
		return 0, nil
	}
	keys, members := make([]string, 0, len(page)/2), make([]any, 0, len(page)/2)
	for index := 0; index < len(page); index += 2 {
		keys = append(keys, shared.entryKey(page[index]))
		members = append(members, page[index])
	}
	var deleted *goredis.IntCmd
	_, err := shared.client.Commands().TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		deleted = pipe.Del(ctx, keys...)
		pipe.ZRem(ctx, shared.indexKey, members...)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return int(deleted.Val()), nil
}

func (shared *Redis) check(ctx context.Context, validate func() error) error {
	if shared == nil || shared.client == nil {
		return ErrInvalidCache
	}
	if err := validateContext(ctx); err != nil {
		return err
	}
	return validate()
}

func (shared *Redis) entryKey(canonical string) string {
	return shared.client.Key(canonical)
}

func (shared *Redis) fail(operation string, err error) {
	shared.options.OnFailure(operation, redis.Error(err))
}

func (shared *Redis) record(name string, key Key, count int) {
	if shared.options.Metrics != nil && count > 0 {
		shared.options.Metrics.Record(Metric{Name: name, Key: key, Count: count})
	}
}

func encodeEntry(entry Lookup) []byte {
	payload := make([]byte, 0, entryHeaderSize+len(entry.Value))
	payload = append(payload, entryFormat)
	for _, moment := range []time.Time{entry.StoredAt, entry.ExpiresAt, entry.StaleUntil} {
		payload = binary.BigEndian.AppendUint64(payload, uint64(moment.UnixNano())) //nolint:gosec // bit pattern, restored by decodeEntry
	}
	return append(payload, entry.Value...)
}

func decodeEntry(payload []byte) (Lookup, bool) {
	if len(payload) <= entryHeaderSize || payload[0] != entryFormat {
		return Lookup{}, false
	}
	moment := func(index int) time.Time {
		raw := binary.BigEndian.Uint64(payload[1+index*8:])
		return time.Unix(0, int64(raw)).UTC() //nolint:gosec // bit pattern written by encodeEntry
	}
	return Lookup{
		Found: true, Value: payload[entryHeaderSize:],
		StoredAt: moment(0), ExpiresAt: moment(1), StaleUntil: moment(2),
	}, true
}

// pattern is the Redis glob for the selector. Canonical escapes separators and
// glob characters inside segments, so a wildcard cannot span two segments.
func (invalidation Invalidation) pattern() string {
	segments := []string{
		invalidation.Namespace, invalidation.AccountID, invalidation.ContentID,
		invalidation.Locale, invalidation.Path,
	}
	for index, segment := range segments {
		if segment == "" {
			segments[index] = "*"
		} else {
			segments[index] = escapeSegment(segment)
		}
	}
	return "cache:v*:" + strings.Join(segments, ":")
}
