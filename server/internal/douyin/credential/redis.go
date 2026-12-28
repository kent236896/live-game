package credential

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// 同一隔离键的三个键共用 hash tag，保证 Lua 在集群模式下可用。
type redisKeys struct {
	token, lock, version string
}

func keysFor(k Key) redisKeys {
	base := "lg:cred:v1:{" + k.ID() + "}:"
	return redisKeys{token: base + "token", lock: base + "lock", version: base + "version"}
}

// 只有当前锁持有者且版本未变时才能写入，写入后释放锁。
var commitScript = redis.NewScript(`
if redis.call('GET', KEYS[2]) ~= ARGV[1] then return -1 end
local current = tonumber(redis.call('GET', KEYS[3]) or '0')
if current ~= tonumber(ARGV[2]) then return -2 end
local nextv = redis.call('INCR', KEYS[3])
redis.call('DEL', KEYS[1])
redis.call('HSET', KEYS[1], 'token', ARGV[3], 'expires', ARGV[4], 'refresh', ARGV[5], 'version', nextv)
redis.call('PEXPIRE', KEYS[1], ARGV[6])
redis.call('DEL', KEYS[2])
return nextv
`)

var releaseScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) end
return 0
`)

type redisStore struct {
	rdb redis.UniversalClient
}

func (s redisStore) load(ctx context.Context, k Key) (Credential, bool, error) {
	m, err := s.rdb.HGetAll(ctx, keysFor(k).token).Result()
	if err != nil {
		return Credential{}, false, ErrCache
	}
	if len(m) == 0 {
		return Credential{}, false, nil
	}
	expires, e1 := strconv.ParseInt(m["expires"], 10, 64)
	refresh, e2 := strconv.ParseInt(m["refresh"], 10, 64)
	version, e3 := strconv.ParseInt(m["version"], 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || m["token"] == "" {
		return Credential{}, false, nil
	}
	return Credential{
		Key:       k,
		Token:     NewSecret(m["token"]),
		Version:   version,
		ExpiresAt: time.UnixMilli(expires),
		RefreshAt: time.UnixMilli(refresh),
	}, true, nil
}

func (s redisStore) version(ctx context.Context, k Key) (int64, error) {
	v, err := s.rdb.Get(ctx, keysFor(k).version).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, ErrCache
	}
	return v, nil
}

func (s redisStore) acquire(ctx context.Context, k Key, owner string, ttl time.Duration) (bool, error) {
	ok, err := s.rdb.SetNX(ctx, keysFor(k).lock, owner, ttl).Result()
	if err != nil {
		return false, ErrCache
	}
	return ok, nil
}

func (s redisStore) release(ctx context.Context, k Key, owner string) {
	_ = releaseScript.Run(ctx, s.rdb, []string{keysFor(k).lock}, owner).Err()
}

func (s redisStore) commit(ctx context.Context, k Key, owner string, expected int64, c Credential, ttl time.Duration) (int64, error) {
	ks := keysFor(k)
	ms := max(ttl.Milliseconds(), 1)
	v, err := commitScript.Run(ctx, s.rdb, []string{ks.token, ks.lock, ks.version},
		owner, expected, c.Token.Reveal(), c.ExpiresAt.UnixMilli(), c.RefreshAt.UnixMilli(), ms).Int64()
	if err != nil {
		return 0, ErrCache
	}
	if v < 0 {
		return 0, ErrLockLost
	}
	return v, nil
}
