package credential

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/redis/go-redis/v9"
)

type Mode string

const (
	ModeDisabled Mode = "disabled"
	ModeManaged  Mode = "managed"
	ModeSelf     Mode = "self"
)

// Config 只由服务端进程环境加载。
type Config struct {
	Mode           Mode
	Environment    string
	AppIDs         []string
	CloudServiceID string
	secrets        staticSecrets
}

func (c Config) Keys() []Key {
	out := make([]Key, 0, len(c.AppIDs))
	for _, id := range c.AppIDs {
		out = append(out, Key{Environment: c.Environment, Platform: PlatformDouyin, AppID: id})
	}
	return out
}

func (c Config) Key(appID string) Key {
	return Key{Environment: c.Environment, Platform: PlatformDouyin, AppID: appID}
}

type staticSecrets map[Key]Secret

func (s staticSecrets) AppSecret(k Key) (Secret, error) {
	v, ok := s[k]
	if !ok || v.Empty() {
		return Secret{}, ErrUnknownApp
	}
	return v, nil
}

// LoadConfig 从服务端环境变量读取。lookup 为空时使用 os.Getenv。
func LoadConfig(lookup func(string) string) (Config, error) {
	if lookup == nil {
		lookup = os.Getenv
	}
	mode := Mode(lookup("DOUYIN_CREDENTIAL_MODE"))
	if mode == "" || mode == ModeDisabled {
		return Config{Mode: ModeDisabled}, nil
	}
	if mode != ModeManaged && mode != ModeSelf {
		return Config{}, fmt.Errorf("%w: DOUYIN_CREDENTIAL_MODE 只能是 disabled、managed 或 self", ErrConfig)
	}
	c := Config{Mode: mode, Environment: lookup("DOUYIN_ENVIRONMENT")}
	for _, id := range strings.Split(lookup("DOUYIN_APP_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			c.AppIDs = append(c.AppIDs, id)
		}
	}
	if _, err := keySet(c.Keys()); err != nil {
		return Config{}, err
	}
	file := lookup("DOUYIN_SECRETS_FILE")
	inline := lookup("DOUYIN_APP_SECRET")
	service := lookup("DOUYIN_CLOUD_SERVICE_ID")

	if mode == ModeManaged {
		if file != "" || inline != "" {
			return Config{}, fmt.Errorf("%w: 平台托管模式不应配置 AppSecret", ErrConfig)
		}
		if len(c.AppIDs) > 1 && service == "" {
			return Config{}, fmt.Errorf("%w: 多应用托管需要 DOUYIN_CLOUD_SERVICE_ID", ErrConfig)
		}
		c.CloudServiceID = service
		return c, nil
	}

	if service != "" {
		return Config{}, fmt.Errorf("%w: 自管模式不使用 DOUYIN_CLOUD_SERVICE_ID", ErrConfig)
	}
	raw := map[string]string{}
	switch {
	case lookup("LG_APP_SOURCE") == "admin":
		if file != "" || inline != "" {
			return Config{}, fmt.Errorf("%w: 后台托管密钥时不要再配置密钥文件", ErrConfig)
		}
		return c, nil
	case file != "" && inline != "":
		return Config{}, fmt.Errorf("%w: 密钥来源只能选一种", ErrConfig)
	case file != "":
		b, err := os.ReadFile(file)
		if err != nil {
			return Config{}, fmt.Errorf("%w: 无法读取 DOUYIN_SECRETS_FILE", ErrConfig)
		}
		if json.Unmarshal(b, &raw) != nil {
			return Config{}, fmt.Errorf("%w: DOUYIN_SECRETS_FILE 格式无效", ErrConfig)
		}
	case inline != "":
		if len(c.AppIDs) != 1 {
			return Config{}, fmt.Errorf("%w: DOUYIN_APP_SECRET 仅用于单应用", ErrConfig)
		}
		raw[c.AppIDs[0]] = inline
	default:
		return Config{}, fmt.Errorf("%w: 自管模式缺少密钥来源", ErrConfig)
	}
	c.secrets = staticSecrets{}
	for _, k := range c.Keys() {
		if raw[k.AppID] == "" {
			return Config{}, fmt.Errorf("%w: 缺少应用密钥", ErrConfig)
		}
		c.secrets[k] = NewSecret(raw[k.AppID])
	}
	return c, nil
}

// SetAppSecrets 用后台保存的 AppSecret 覆盖自管模式密钥。
func (c *Config) SetAppSecrets(raw map[string]string) error {
	if c.Mode != ModeSelf {
		return nil
	}
	c.secrets = staticSecrets{}
	for _, k := range c.Keys() {
		if raw[k.AppID] == "" {
			return fmt.Errorf("%w: 缺少应用密钥", ErrConfig)
		}
		c.secrets[k] = NewSecret(raw[k.AppID])
	}
	return nil
}

// NewProvider 按模式构造凭据提供者。托管模式不会使用 upstream 和 rdb。
func NewProvider(c Config, upstream Upstream, rdb redis.UniversalClient, opt Options) (CredentialProvider, error) {
	switch c.Mode {
	case ModeDisabled, "":
		return DisabledProvider{}, nil
	case ModeManaged:
		return NewManagedProvider(c.Keys())
	case ModeSelf:
		return NewSelfProvider(c.Keys(), c.secrets, upstream, rdb, opt)
	default:
		return nil, ErrConfig
	}
}
