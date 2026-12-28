// Package credential 管理抖音直播玩法服务端调用凭据。
package credential

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

const PlatformDouyin = "douyin"

const redacted = "[redacted]"

var (
	ErrConfig      = errors.New("凭据配置无效")
	ErrUnknownApp  = errors.New("应用未配置凭据")
	ErrDisabled    = errors.New("凭据未启用")
	ErrCache       = errors.New("凭据缓存不可用")
	ErrRefresh     = errors.New("凭据刷新失败")
	ErrLockLost    = errors.New("刷新锁已失效")
	ErrWaitTimeout = errors.New("等待凭据刷新超时")
)

// Secret 包装敏感字符串。格式化、JSON 和结构化日志只输出占位符。
type Secret struct {
	value *string
}

func NewSecret(v string) Secret { return Secret{value: &v} }

func (s Secret) Empty() bool { return s.value == nil || *s.value == "" }

// Reveal 仅供服务端向上游发请求时取用，调用方不得记录或外传返回值。
func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

func (s Secret) String() string               { return redacted }
func (s Secret) GoString() string             { return redacted }
func (s Secret) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, redacted) }
func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
func (s Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }
func (s Secret) LogValue() slog.Value         { return slog.StringValue(redacted) }

// Key 是凭据隔离键。
type Key struct {
	Environment string
	Platform    string
	AppID       string
}

func (k Key) Validate() error {
	for _, part := range []string{k.Environment, k.Platform, k.AppID} {
		if part == "" || part != strings.TrimSpace(part) {
			return fmt.Errorf("%w: 隔离键不完整", ErrConfig)
		}
	}
	return nil
}

// ID 用长度前缀消除拼接歧义，再取摘要作为 Redis 键片段。
func (k Key) ID() string {
	h := sha256.New()
	for _, part := range []string{k.Environment, k.Platform, k.AppID} {
		_, _ = io.WriteString(h, strconv.Itoa(len(part))+":"+part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Credential 是一次调用可用的凭据。Managed 为真时由抖音云免鉴权，不携带 Token。
type Credential struct {
	Key       Key
	Managed   bool
	Token     Secret
	Version   int64
	ExpiresAt time.Time
	RefreshAt time.Time
}

// CredentialProvider 由调用方注入。
type CredentialProvider interface {
	Credential(ctx context.Context, key Key) (Credential, error)
}

// SecretSource 只从服务端安全配置提供 AppSecret。
type SecretSource interface {
	AppSecret(key Key) (Secret, error)
}

// Issued 是上游签发的 Token。
type Issued struct {
	Token     Secret
	ExpiresIn time.Duration
}

// Upstream 向上游申请新 Token。
type Upstream interface {
	Issue(ctx context.Context, key Key, appSecret Secret) (Issued, error)
}

// DisabledProvider 是默认实现，不产生任何凭据。
type DisabledProvider struct{}

func (DisabledProvider) Credential(context.Context, Key) (Credential, error) {
	return Credential{}, ErrDisabled
}

// ManagedProvider 用于抖音云托管：不申请、不缓存、不刷新 Token。
type ManagedProvider struct {
	keys map[Key]struct{}
}

func NewManagedProvider(keys []Key) (*ManagedProvider, error) {
	set, err := keySet(keys)
	if err != nil {
		return nil, err
	}
	return &ManagedProvider{keys: set}, nil
}

func (p *ManagedProvider) Credential(_ context.Context, key Key) (Credential, error) {
	if _, ok := p.keys[key]; !ok {
		return Credential{}, ErrUnknownApp
	}
	return Credential{Key: key, Managed: true}, nil
}

func keySet(keys []Key) (map[Key]struct{}, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: 至少配置一个应用", ErrConfig)
	}
	set := make(map[Key]struct{}, len(keys))
	for _, k := range keys {
		if err := k.Validate(); err != nil {
			return nil, err
		}
		if _, dup := set[k]; dup {
			return nil, fmt.Errorf("%w: 应用重复", ErrConfig)
		}
		set[k] = struct{}{}
	}
	return set, nil
}
