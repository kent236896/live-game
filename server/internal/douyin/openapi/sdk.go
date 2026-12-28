// Package openapi 封装官方抖音 OpenAPI Go SDK 与抖音云云调用。
package openapi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/alibabacloud-go/tea/tea"
	sdkcred "github.com/bytedance/douyin-openapi-credential-go/client"
	sdk "github.com/bytedance/douyin-openapi-sdk-go/client"
	"livegame/internal/douyin"
	"livegame/internal/douyin/credential"
)

const (
	publicHost = "webcast.bytedance.com"
	cloudBase  = "http://webcast-bytedance-com.openapi.dyc.ivolces.com"
)

var ErrUpstream = errors.New("抖音 OpenAPI 调用失败")

// UpstreamError 只保留错误码，不携带上游报文。
type UpstreamError struct{ Code string }

func (e *UpstreamError) Error() string { return ErrUpstream.Error() + " code=" + e.Code }
func (e *UpstreamError) Unwrap() error { return ErrUpstream }

func sanitize(err error) error {
	var se *tea.SDKError
	if errors.As(err, &se) {
		if code := tea.StringValue(se.Code); isDigits(code) {
			return &UpstreamError{Code: code}
		}
	}
	return ErrUpstream
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}

// blockedCredential 替换 SDK 自带的单实例凭据，防止绕过统一刷新。
type blockedCredential struct{}

func (blockedCredential) GetClientKey() *string    { return nil }
func (blockedCredential) GetClientSecret() *string { return nil }
func (blockedCredential) GetClientToken() (*sdkcred.Token, error) {
	return nil, douyin.ErrUnauthorizedAPI
}
func (blockedCredential) GetAccessToken() (*sdkcred.Token, error) {
	return nil, douyin.ErrUnauthorizedAPI
}

func newSDK() (*sdk.Client, error) {
	for _, flag := range strings.Split(os.Getenv("DEBUG"), ",") {
		if flag == "tea" {
			return nil, fmt.Errorf("%w: DEBUG=tea 会输出请求头，禁止启用 SDK", credential.ErrConfig)
		}
	}
	c, err := sdk.NewClient(&sdkcred.Config{})
	if err != nil {
		return nil, ErrUpstream
	}
	c.Credential = blockedCredential{}
	c.IgnoreSSL = tea.Bool(false)
	c.Autoretry = tea.Bool(false)
	c.MaxAttempts = tea.Int(1)
	c.ConnectTimeout = tea.Int(2000)
	c.ReadTimeout = tea.Int(5000)
	return c, nil
}

type sdkAPI interface {
	V2Token(*sdk.V2TokenRequest) (*sdk.V2TokenResponse, error)
	TaskStart(*sdk.TaskStartRequest) (*sdk.TaskStartResponse, error)
	TaskGet(*sdk.TaskGetRequest) (*sdk.TaskGetResponse, error)
	LiveDataAck(*sdk.LiveDataAckRequest) (*sdk.LiveDataAckResponse, error)
	WebcastmateInfo(*sdk.WebcastmateInfoRequest) (*sdk.WebcastmateInfoResponse, error)
	CommonOpenAPI(*sdk.CommonRequest) (map[string]interface{}, error)
}

// TokenUpstream 通过 SDK V2Token 调用 /api/apps/v2/token。
type TokenUpstream struct {
	api sdkAPI
}

// NewTokenUpstream 仅在显式授权访问平台时创建。
func NewTokenUpstream(allowNetwork bool) (*TokenUpstream, error) {
	if !allowNetwork {
		return nil, douyin.ErrUnauthorizedAPI
	}
	c, err := newSDK()
	if err != nil {
		return nil, err
	}
	return &TokenUpstream{api: c}, nil
}

func (u *TokenUpstream) Issue(ctx context.Context, key credential.Key, appSecret credential.Secret) (credential.Issued, error) {
	if err := ctx.Err(); err != nil {
		return credential.Issued{}, err
	}
	if key.Platform != credential.PlatformDouyin || appSecret.Empty() {
		return credential.Issued{}, credential.ErrConfig
	}
	resp, err := u.api.V2Token(&sdk.V2TokenRequest{
		Appid:     tea.String(key.AppID),
		Secret:    tea.String(appSecret.Reveal()),
		GrantType: tea.String("client_credential"),
	})
	if err != nil {
		return credential.Issued{}, sanitize(err)
	}
	if resp == nil || resp.Data == nil || tea.IntValue(resp.ErrNo) != 0 {
		return credential.Issued{}, ErrUpstream
	}
	token, ttl := tea.StringValue(resp.Data.AccessToken), tea.Int64Value(resp.Data.ExpiresIn)
	if token == "" || ttl <= 0 {
		return credential.Issued{}, ErrUpstream
	}
	return credential.Issued{Token: credential.NewSecret(token), ExpiresIn: time.Duration(ttl) * time.Second}, nil
}
