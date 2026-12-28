package douyin

import (
	"fmt"
	"strings"
	"unicode"
)

func (c AppConfig) Validate() error {
	if strings.TrimSpace(c.AppID) == "" {
		return fmt.Errorf("%w: 缺少应用 ID", ErrConfig)
	}
	if c.AppID != strings.TrimSpace(c.AppID) {
		return fmt.Errorf("%w: 应用 ID 含首尾空白", ErrConfig)
	}
	if err := validateSecret(c.PushSecret); err != nil {
		return err
	}
	if c.Caps.Follow {
		return fmt.Errorf("%w: 关注能力未确认，禁止开启", ErrConfig)
	}
	return nil
}

func validateSecret(secret string) error {
	if secret == "" {
		return fmt.Errorf("%w: 缺少推送签名密钥", ErrConfig)
	}
	if len(secret) >= 100 {
		return fmt.Errorf("%w: 推送签名密钥须为长度小于 100 的 ASCII 字符串", ErrConfig)
	}
	for _, r := range secret {
		if r > unicode.MaxASCII || r < 0x20 {
			return fmt.Errorf("%w: 推送签名密钥须为长度小于 100 的 ASCII 字符串", ErrConfig)
		}
	}
	return nil
}

func (c Capabilities) Allows(msgType string) bool {
	switch msgType {
	case MsgComment:
		return c.Comment
	case MsgGift:
		return c.Gift
	case MsgLike:
		return c.Like
	case MsgFansclub:
		return c.Fansclub
	default:
		return false
	}
}
