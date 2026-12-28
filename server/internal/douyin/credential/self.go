package credential

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type Options struct {
	LockTTL        time.Duration
	RefreshTimeout time.Duration
	WaitTimeout    time.Duration
	PollInterval   time.Duration
	// 提前刷新量在 [MinEarly, MaxEarly] 内随机，且不超过有效期的一半。
	MinEarly time.Duration
	MaxEarly time.Duration
	Now      func() time.Time
}

func (o Options) withDefaults() (Options, error) {
	def := func(v *time.Duration, d time.Duration) {
		if *v == 0 {
			*v = d
		}
	}
	def(&o.LockTTL, 15*time.Second)
	def(&o.RefreshTimeout, 8*time.Second)
	def(&o.WaitTimeout, 20*time.Second)
	def(&o.PollInterval, 50*time.Millisecond)
	def(&o.MinEarly, 5*time.Minute)
	def(&o.MaxEarly, 10*time.Minute)
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.RefreshTimeout <= 0 || o.LockTTL <= o.RefreshTimeout {
		return o, fmt.Errorf("%w: 锁时长须大于刷新超时", ErrConfig)
	}
	if o.MinEarly < 0 || o.MaxEarly < o.MinEarly || o.WaitTimeout <= 0 || o.PollInterval <= 0 {
		return o, fmt.Errorf("%w: 刷新参数无效", ErrConfig)
	}
	return o, nil
}

type flight struct {
	done chan struct{}
	cred Credential
	err  error
}

// SelfProvider 自管 Token：进程内合并请求，跨进程通过 Redis 缓存和刷新锁协调。
type SelfProvider struct {
	keys     map[Key]struct{}
	secrets  SecretSource
	upstream Upstream
	store    redisStore
	opt      Options

	mu      sync.Mutex
	flights map[Key]*flight
}

func NewSelfProvider(keys []Key, secrets SecretSource, upstream Upstream, rdb redis.UniversalClient, opt Options) (*SelfProvider, error) {
	set, err := keySet(keys)
	if err != nil {
		return nil, err
	}
	if secrets == nil || upstream == nil || rdb == nil {
		return nil, fmt.Errorf("%w: 自管模式缺少依赖", ErrConfig)
	}
	opt, err = opt.withDefaults()
	if err != nil {
		return nil, err
	}
	for k := range set {
		s, err := secrets.AppSecret(k)
		if err != nil || s.Empty() {
			return nil, fmt.Errorf("%w: 缺少应用密钥", ErrConfig)
		}
	}
	return &SelfProvider{keys: set, secrets: secrets, upstream: upstream, store: redisStore{rdb}, opt: opt, flights: map[Key]*flight{}}, nil
}

func (p *SelfProvider) Credential(ctx context.Context, key Key) (Credential, error) {
	if _, ok := p.keys[key]; !ok {
		return Credential{}, ErrUnknownApp
	}
	c, ok, err := p.store.load(ctx, key)
	if err != nil {
		if ctx.Err() != nil {
			return Credential{}, ctx.Err()
		}
		return Credential{}, err
	}
	if ok && p.fresh(c) {
		return c, nil
	}

	p.mu.Lock()
	f, running := p.flights[key]
	if !running {
		f = &flight{done: make(chan struct{})}
		p.flights[key] = f
		// 合并后的刷新不随单个调用方取消。
		go func() {
			bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.opt.WaitTimeout+p.opt.LockTTL)
			defer cancel()
			f.cred, f.err = p.refresh(bg, key)
			p.mu.Lock()
			delete(p.flights, key)
			p.mu.Unlock()
			close(f.done)
		}()
	}
	p.mu.Unlock()

	select {
	case <-f.done:
		return f.cred, f.err
	case <-ctx.Done():
		return Credential{}, ctx.Err()
	}
}

func (p *SelfProvider) fresh(c Credential) bool {
	now := p.opt.Now()
	return now.Before(c.RefreshAt) && now.Before(c.ExpiresAt)
}

func (p *SelfProvider) refresh(ctx context.Context, key Key) (Credential, error) {
	deadline := time.Now().Add(p.opt.WaitTimeout)
	for {
		c, ok, err := p.store.load(ctx, key)
		if err != nil {
			return Credential{}, err
		}
		if ok && p.fresh(c) {
			return c, nil
		}
		owner, err := newOwner()
		if err != nil {
			return Credential{}, ErrRefresh
		}
		acquiredAt := time.Now()
		locked, err := p.store.acquire(ctx, key, owner, p.opt.LockTTL)
		if err != nil {
			return Credential{}, err
		}
		if locked {
			return p.hold(ctx, key, owner, acquiredAt)
		}
		if time.Now().After(deadline) {
			return Credential{}, ErrWaitTimeout
		}
		select {
		case <-ctx.Done():
			return Credential{}, ErrWaitTimeout
		case <-time.After(p.opt.PollInterval):
		}
	}
}

func (p *SelfProvider) hold(ctx context.Context, key Key, owner string, acquiredAt time.Time) (Credential, error) {
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		p.store.release(rctx, key, owner)
	}()

	expected, err := p.store.version(ctx, key)
	if err != nil {
		return Credential{}, err
	}
	// 拿锁后二次检查，其他实例可能已经刷新。
	c, ok, err := p.store.load(ctx, key)
	if err != nil {
		return Credential{}, err
	}
	if ok && p.fresh(c) {
		return c, nil
	}

	secret, err := p.secrets.AppSecret(key)
	if err != nil || secret.Empty() {
		return Credential{}, ErrRefresh
	}
	issuedAt := p.opt.Now()
	rctx, cancel := context.WithTimeout(ctx, p.opt.RefreshTimeout)
	defer cancel()
	issued, err := p.issue(rctx, key, secret)
	if err != nil {
		return Credential{}, err
	}
	if issued.Token.Empty() || issued.ExpiresIn <= 0 {
		return Credential{}, ErrRefresh
	}
	if rctx.Err() != nil || time.Since(acquiredAt) >= p.opt.LockTTL {
		return Credential{}, ErrLockLost
	}

	expires := issuedAt.Add(issued.ExpiresIn)
	next := Credential{
		Key:       key,
		Token:     issued.Token,
		ExpiresAt: time.UnixMilli(expires.UnixMilli()),
		RefreshAt: time.UnixMilli(expires.Add(-p.early(issued.ExpiresIn)).UnixMilli()),
	}
	ttl := next.ExpiresAt.Sub(p.opt.Now())
	if ttl <= 0 {
		return Credential{}, ErrRefresh
	}
	v, err := p.store.commit(ctx, key, owner, expected, next, ttl)
	if errors.Is(err, ErrLockLost) {
		// 旧持有者丢弃自己的结果，改用新版本。
		if cur, ok, lerr := p.store.load(ctx, key); lerr == nil && ok && p.fresh(cur) {
			return cur, nil
		}
		return Credential{}, ErrLockLost
	}
	if err != nil {
		return Credential{}, err
	}
	next.Version = v
	return next, nil
}

// issue 在上游不响应取消时也能按时返回；上游错误原文不外传。
func (p *SelfProvider) issue(ctx context.Context, key Key, secret Secret) (Issued, error) {
	type result struct {
		issued Issued
		err    error
	}
	ch := make(chan result, 1)
	go func() {
		issued, err := p.upstream.Issue(ctx, key, secret)
		ch <- result{issued, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return Issued{}, ErrRefresh
		}
		return r.issued, nil
	case <-ctx.Done():
		return Issued{}, ErrRefresh
	}
}

func (p *SelfProvider) early(ttl time.Duration) time.Duration {
	lo, hi := p.opt.MinEarly, p.opt.MaxEarly
	limit := ttl / 2
	if hi > limit {
		hi = limit
		lo = min(lo, hi/2)
	}
	if hi <= lo {
		return lo
	}
	return lo + time.Duration(mrand.Int64N(int64(hi-lo)+1))
}

func newOwner() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
