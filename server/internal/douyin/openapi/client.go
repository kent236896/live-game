package openapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/alibabacloud-go/tea/tea"
	sdk "github.com/bytedance/douyin-openapi-sdk-go/client"
	"github.com/redis/go-redis/v9"
	"livegame/internal/douyin"
	"livegame/internal/douyin/credential"
)

// Client 按凭据模式调用直播玩法 OpenAPI。
type Client struct {
	cfg      credential.Config
	provider credential.CredentialProvider
	api      sdkAPI
	http     *http.Client
	cloud    string
}

// New 仅在显式授权访问平台时创建。
func New(cfg credential.Config, provider credential.CredentialProvider, allowNetwork bool) (*Client, error) {
	if !allowNetwork {
		return nil, douyin.ErrUnauthorizedAPI
	}
	if provider == nil {
		return nil, credential.ErrConfig
	}
	c := &Client{cfg: cfg, provider: provider}
	switch cfg.Mode {
	case credential.ModeSelf:
		s, err := newSDK()
		if err != nil {
			return nil, err
		}
		c.api = s
	case credential.ModeManaged:
		c.cloud = cloudBase
		c.http = &http.Client{
			Timeout:       5 * time.Second,
			Transport:     &http.Transport{Proxy: nil},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	default:
		return nil, credential.ErrDisabled
	}
	return c, nil
}

// Open 按配置组装凭据提供者与调用客户端。托管模式不创建 Token 上游。
func Open(cfg credential.Config, rdb redis.UniversalClient, allowNetwork bool) (*Client, error) {
	if !allowNetwork {
		return nil, douyin.ErrUnauthorizedAPI
	}
	var upstream credential.Upstream
	if cfg.Mode == credential.ModeSelf {
		u, err := NewTokenUpstream(true)
		if err != nil {
			return nil, err
		}
		upstream = u
	}
	provider, err := credential.NewProvider(cfg, upstream, rdb, credential.Options{})
	if err != nil {
		return nil, err
	}
	return New(cfg, provider, true)
}

func (c *Client) cred(ctx context.Context, appID string) (credential.Credential, error) {
	key := c.cfg.Key(appID)
	cr, err := c.provider.Credential(ctx, key)
	if err != nil {
		return credential.Credential{}, err
	}
	if cr.Key != key {
		return credential.Credential{}, credential.ErrUnknownApp
	}
	switch c.cfg.Mode {
	case credential.ModeManaged:
		if !cr.Managed || !cr.Token.Empty() {
			return credential.Credential{}, credential.ErrConfig
		}
	case credential.ModeSelf:
		if cr.Managed || cr.Token.Empty() {
			return credential.Credential{}, credential.ErrConfig
		}
	}
	return cr, nil
}

func validTask(roomID, msgType string) bool {
	switch msgType {
	case douyin.MsgComment, douyin.MsgGift, douyin.MsgLike, douyin.MsgFollow, douyin.MsgFansclub:
		return roomID != ""
	}
	return false
}

func taskBody(appID, roomID, msgType string) map[string]string {
	return map[string]string{"appid": appID, "roomid": roomID, "msg_type": msgType}
}

func (c *Client) StartTask(ctx context.Context, appID, roomID, msgType string) (string, error) {
	if !validTask(roomID, msgType) {
		return "", douyin.ErrPayload
	}
	cr, err := c.cred(ctx, appID)
	if err != nil {
		return "", err
	}
	if cr.Managed {
		var out struct {
			TaskID string `json:"task_id"`
		}
		err := c.cloudCall(ctx, appID, http.MethodPost, "/api/live_data/task/start", nil, taskBody(appID, roomID, msgType), &out)
		return out.TaskID, err
	}
	resp, err := c.api.TaskStart(&sdk.TaskStartRequest{
		Appid: tea.String(appID), Roomid: tea.String(roomID), MsgType: tea.String(msgType),
		AccessToken: tea.String(cr.Token.Reveal()),
	})
	if err != nil {
		return "", sanitize(err)
	}
	if resp == nil || resp.Data == nil {
		return "", ErrUpstream
	}
	return tea.StringValue(resp.Data.TaskId), nil
}

// StopTask：SDK v1.0.3 没有停止任务的专用方法，自管模式走 SDK CommonOpenAPI。
func (c *Client) StopTask(ctx context.Context, appID, roomID, msgType string) error {
	if !validTask(roomID, msgType) {
		return douyin.ErrPayload
	}
	cr, err := c.cred(ctx, appID)
	if err != nil {
		return err
	}
	const path = "/api/live_data/task/stop"
	body := taskBody(appID, roomID, msgType)
	if cr.Managed {
		return c.cloudCall(ctx, appID, http.MethodPost, path, nil, body, nil)
	}
	resp, err := c.api.CommonOpenAPI(&sdk.CommonRequest{
		Host: tea.String(publicHost), Path: tea.String(path), Method: tea.String(http.MethodPost),
		Header: map[string]*string{
			"content-type": tea.String("application/json"),
			"access-token": tea.String(cr.Token.Reveal()),
		},
		Query: map[string]*string{},
		Body:  body,
	})
	if err != nil {
		return sanitize(err)
	}
	code, ok := resp["err_no"]
	if !ok {
		return ErrUpstream
	}
	s := fmt.Sprint(code)
	if s != "0" {
		if isDigits(s) {
			return &UpstreamError{Code: s}
		}
		return ErrUpstream
	}
	return nil
}

func (c *Client) TaskStatus(ctx context.Context, appID, roomID, msgType string) (int, error) {
	if !validTask(roomID, msgType) {
		return 0, douyin.ErrPayload
	}
	cr, err := c.cred(ctx, appID)
	if err != nil {
		return 0, err
	}
	if cr.Managed {
		q := url.Values{"appid": {appID}, "roomid": {roomID}, "msg_type": {msgType}}
		var out struct {
			Status int `json:"status"`
		}
		err := c.cloudCall(ctx, appID, http.MethodGet, "/api/live_data/task/get", q, nil, &out)
		return out.Status, err
	}
	resp, err := c.api.TaskGet(&sdk.TaskGetRequest{
		Appid: tea.String(appID), Roomid: tea.String(roomID), MsgType: tea.String(msgType),
		AccessToken: tea.String(cr.Token.Reveal()),
	})
	if err != nil {
		return 0, sanitize(err)
	}
	if resp == nil || resp.Data == nil || resp.Data.Status == nil {
		return 0, ErrUpstream
	}
	return *resp.Data.Status, nil
}

func (c *Client) Ack(ctx context.Context, appID, roomID string, ackType int64, data string) error {
	if roomID == "" || (ackType != 1 && ackType != 2) || !json.Valid([]byte(data)) {
		return douyin.ErrPayload
	}
	cr, err := c.cred(ctx, appID)
	if err != nil {
		return err
	}
	if cr.Managed {
		body := map[string]any{"app_id": appID, "room_id": roomID, "ack_type": ackType, "data": data}
		return c.cloudCall(ctx, appID, http.MethodPost, "/api/live_data/ack", nil, body, nil)
	}
	resp, err := c.api.LiveDataAck(&sdk.LiveDataAckRequest{
		AppId: tea.String(appID), RoomId: tea.String(roomID), AckType: tea.Int64(ackType), Data: tea.String(data),
		AccessToken: tea.String(cr.Token.Reveal()),
	})
	if err != nil {
		return sanitize(err)
	}
	if resp == nil || resp.ErrNo == nil {
		return ErrUpstream
	}
	if *resp.ErrNo != 0 {
		return &UpstreamError{Code: strconv.Itoa(int(*resp.ErrNo))}
	}
	return nil
}

// LiveInfo 用客户端启动 token 换取直播间信息。
func (c *Client) LiveInfo(ctx context.Context, appID string, launch credential.Secret) (douyin.Session, error) {
	if launch.Empty() {
		return douyin.Session{}, douyin.ErrPayload
	}
	cr, err := c.cred(ctx, appID)
	if err != nil {
		return douyin.Session{}, err
	}
	var room, anchor string
	if cr.Managed {
		var out struct {
			Info struct {
				RoomID json.Number `json:"room_id"`
				Anchor string      `json:"anchor_open_id"`
			} `json:"info"`
		}
		if err := c.cloudCall(ctx, appID, http.MethodPost, "/api/webcastmate/info", nil, map[string]string{"token": launch.Reveal()}, &out); err != nil {
			return douyin.Session{}, err
		}
		room, anchor = out.Info.RoomID.String(), out.Info.Anchor
	} else {
		resp, err := c.api.WebcastmateInfo(&sdk.WebcastmateInfoRequest{
			Token: tea.String(launch.Reveal()), AccessToken: tea.String(cr.Token.Reveal()),
		})
		if err != nil {
			return douyin.Session{}, sanitize(err)
		}
		if resp == nil || resp.Data == nil || resp.Data.Info == nil {
			return douyin.Session{}, ErrUpstream
		}
		if id := tea.Int64Value(resp.Data.Info.RoomId); id > 0 {
			room = strconv.FormatInt(id, 10)
		}
		anchor = tea.StringValue(resp.Data.Info.AnchorOpenId)
	}
	if room == "" || room == "0" || anchor == "" {
		return douyin.Session{}, ErrUpstream
	}
	return douyin.Session{AppID: appID, RoomID: room, AnchorOpenID: anchor, Active: true}, nil
}

func (c *Client) cloudCall(ctx context.Context, appID, method, path string, q url.Values, body, out any) error {
	target := c.cloud + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return douyin.ErrPayload
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return ErrUpstream
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.CloudServiceID != "" {
		req.Header.Set("X-DYC-FROM-APP", appID)
		req.Header.Set("X-DYC-SERVICE", c.cfg.CloudServiceID)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUpstream
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &UpstreamError{Code: strconv.Itoa(resp.StatusCode)}
	}
	var env struct {
		ErrNo   *int64          `json:"err_no"`
		Errcode *int64          `json:"errcode"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&env); err != nil {
		return ErrUpstream
	}
	for _, code := range []*int64{env.ErrNo, env.Errcode} {
		if code != nil && *code != 0 {
			return &UpstreamError{Code: strconv.FormatInt(*code, 10)}
		}
	}
	if env.ErrNo == nil && env.Errcode == nil && path != "/api/webcastmate/info" {
		return ErrUpstream
	}
	if path == "/api/live_data/ack" && env.ErrNo == nil {
		return ErrUpstream
	}
	if out != nil {
		if len(env.Data) == 0 || json.Unmarshal(env.Data, out) != nil {
			return ErrUpstream
		}
	}
	return nil
}
