package openapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alibabacloud-go/tea/tea"
	sdk "github.com/bytedance/douyin-openapi-sdk-go/client"
	util "github.com/bytedance/douyin-openapi-util-go/client"
	"livegame/internal/douyin"
	"livegame/internal/douyin/credential"
)

func randomHex() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type fakeSDK struct {
	token  string
	err    error
	tokens []string
	paths  []string
}

func (f *fakeSDK) V2Token(r *sdk.V2TokenRequest) (*sdk.V2TokenResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	if tea.StringValue(r.GrantType) != "client_credential" {
		return nil, errors.New("grant")
	}
	return &sdk.V2TokenResponse{ErrNo: tea.Int(0), Data: &sdk.V2TokenResponseData{AccessToken: tea.String(f.token), ExpiresIn: tea.Int64(7200)}}, nil
}
func (f *fakeSDK) TaskStart(r *sdk.TaskStartRequest) (*sdk.TaskStartResponse, error) {
	f.tokens = append(f.tokens, tea.StringValue(r.AccessToken))
	if f.err != nil {
		return nil, f.err
	}
	return &sdk.TaskStartResponse{Data: &sdk.TaskStartResponseData{TaskId: tea.String("t1")}}, nil
}
func (f *fakeSDK) TaskGet(r *sdk.TaskGetRequest) (*sdk.TaskGetResponse, error) {
	f.tokens = append(f.tokens, tea.StringValue(r.AccessToken))
	return &sdk.TaskGetResponse{Data: &sdk.TaskGetResponseData{Status: tea.Int(3)}}, nil
}
func (f *fakeSDK) LiveDataAck(r *sdk.LiveDataAckRequest) (*sdk.LiveDataAckResponse, error) {
	f.tokens = append(f.tokens, tea.StringValue(r.AccessToken))
	return &sdk.LiveDataAckResponse{ErrNo: tea.Int32(0)}, nil
}
func (f *fakeSDK) WebcastmateInfo(r *sdk.WebcastmateInfoRequest) (*sdk.WebcastmateInfoResponse, error) {
	f.tokens = append(f.tokens, tea.StringValue(r.AccessToken))
	return &sdk.WebcastmateInfoResponse{Data: &sdk.WebcastmateInfoResponseData{Info: &sdk.WebcastmateInfoResponseDataInfo{
		RoomId: tea.Int64(7214015683695250235), AnchorOpenId: tea.String("anchor"),
	}}}, nil
}
func (f *fakeSDK) CommonOpenAPI(r *sdk.CommonRequest) (map[string]interface{}, error) {
	if err := tea.Validate(r); err != nil {
		return nil, err
	}
	f.tokens = append(f.tokens, tea.StringValue(r.Header["access-token"]))
	f.paths = append(f.paths, tea.StringValue(r.Path))
	return map[string]interface{}{"err_no": 0}, nil
}

type fixed struct{ token credential.Secret }

func (f fixed) Credential(_ context.Context, k credential.Key) (credential.Credential, error) {
	return credential.Credential{Key: k, Token: f.token, Version: 1}, nil
}

func TestNetworkRequiresOptIn(t *testing.T) {
	if _, err := Open(credential.Config{Mode: credential.ModeSelf}, nil, false); !errors.Is(err, douyin.ErrUnauthorizedAPI) {
		t.Fatal("未授权不应创建客户端")
	}
	if _, err := NewTokenUpstream(false); !errors.Is(err, douyin.ErrUnauthorizedAPI) {
		t.Fatal("未授权不应创建 Token 上游")
	}
}

func TestSDKHardening(t *testing.T) {
	t.Setenv("DEBUG", "")
	c, err := newSDK()
	if err != nil {
		t.Fatal(err)
	}
	if tea.BoolValue(c.IgnoreSSL) || tea.BoolValue(c.Autoretry) {
		t.Fatal("SDK 应校验证书并关闭自动重试")
	}
	if _, err := c.Credential.GetAccessToken(); err == nil {
		t.Fatal("SDK 自带凭据应被禁用")
	}
	t.Setenv("DEBUG", "x,tea")
	if _, err := newSDK(); err == nil {
		t.Fatal("DEBUG=tea 时应拒绝")
	}
}

func TestSDKConversionKeepsRoomID(t *testing.T) {
	var resp *sdk.WebcastmateInfoResponse
	in, err := util.AssertAsMap(util.ParseJSON(tea.String(`{"data":{"info":{"room_id":7214015683695250235}}}`)))
	if err != nil {
		t.Fatal(err)
	}
	if err := tea.Convert(tea.ToMap(in), &resp); err != nil {
		t.Fatal(err)
	}
	if tea.Int64Value(resp.Data.Info.RoomId) != 7214015683695250235 {
		t.Fatal("room_id 精度丢失")
	}
	tok, _ := util.AssertAsMap(util.ParseJSON(tea.String(`{"err_no":0,"err_tips":"success","data":{"access_token":"x","expires_in":7200}}`)))
	var tr *sdk.V2TokenResponse
	if err := tea.Convert(tea.ToMap(tok), &tr); err != nil || tea.Int64Value(tr.Data.ExpiresIn) != 7200 {
		t.Fatal("expires_in 解析异常")
	}
}

// loopbackSDK 把真实 SDK 的 CommonOpenAPI 改指向回环测试服务。
type loopbackSDK struct {
	fakeSDK
	real *sdk.Client
	host string
}

func (l *loopbackSDK) CommonOpenAPI(r *sdk.CommonRequest) (map[string]interface{}, error) {
	r.Host = tea.String(l.host)
	return l.real.CommonOpenAPI(r)
}

func TestStopTaskWithRealSDKOnLoopback(t *testing.T) {
	t.Setenv("DEBUG", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("https_proxy", "")
	token := randomHex()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/api/live_data/task/stop" || r.Header.Get("access-token") != token || body["roomid"] != "1" {
			_, _ = io.WriteString(w, `{"err_no":40001}`)
			return
		}
		_, _ = io.WriteString(w, `{"err_no":0,"err_msg":"ok"}`)
	}))
	defer srv.Close()
	real, err := newSDK()
	if err != nil {
		t.Fatal(err)
	}
	real.IgnoreSSL = tea.Bool(true) // 仅测试回环自签证书
	api := &loopbackSDK{real: real, host: strings.TrimPrefix(srv.URL, "https://")}
	c := &Client{cfg: credential.Config{Mode: credential.ModeSelf, Environment: "test"}, provider: fixed{credential.NewSecret(token)}, api: api}
	if err := c.StopTask(context.Background(), "ttA", "1", douyin.MsgGift); err != nil {
		t.Fatal(err)
	}
	if err := c.StopTask(context.Background(), "ttA", "2", douyin.MsgGift); !errors.Is(err, ErrUpstream) {
		t.Fatal("业务错误码应失败")
	}
}

func TestTokenUpstream(t *testing.T) {
	f := &fakeSDK{token: randomHex()}
	u := &TokenUpstream{api: f}
	k := credential.Key{Environment: "test", Platform: credential.PlatformDouyin, AppID: "ttA"}
	got, err := u.Issue(context.Background(), k, credential.NewSecret(randomHex()))
	if err != nil || got.ExpiresIn != 2*time.Hour || got.Token.Reveal() != f.token {
		t.Fatal("Token 上游解析异常")
	}
	f.err = tea.NewSDKError(map[string]interface{}{"message": f.token, "code": "40017"})
	_, err = u.Issue(context.Background(), k, credential.NewSecret(randomHex()))
	if err == nil || strings.Contains(err.Error(), f.token) || !strings.Contains(err.Error(), "40017") {
		t.Fatal("上游错误应只保留错误码")
	}
}

func TestSelfModeUsesInjectedProvider(t *testing.T) {
	token := randomHex()
	f := &fakeSDK{}
	c := &Client{cfg: credential.Config{Mode: credential.ModeSelf, Environment: "test"}, provider: fixed{credential.NewSecret(token)}, api: f}
	ctx := context.Background()
	if id, err := c.StartTask(ctx, "ttA", "1", douyin.MsgGift); err != nil || id != "t1" {
		t.Fatal(err)
	}
	if err := c.StopTask(ctx, "ttA", "1", douyin.MsgGift); err != nil {
		t.Fatal(err)
	}
	if s, err := c.TaskStatus(ctx, "ttA", "1", douyin.MsgGift); err != nil || s != 3 {
		t.Fatal(err)
	}
	if err := c.Ack(ctx, "ttA", "1", 1, "[]"); err != nil {
		t.Fatal(err)
	}
	s, err := c.LiveInfo(ctx, "ttA", credential.NewSecret(randomHex()))
	if err != nil || s.RoomID != "7214015683695250235" {
		t.Fatal("直播信息解析异常")
	}
	for _, got := range f.tokens {
		if got != token {
			t.Fatal("应使用注入的凭据")
		}
	}
	if len(f.tokens) != 5 || f.paths[0] != "/api/live_data/task/stop" {
		t.Fatal("调用路径异常")
	}
}

func TestManagedModeCloudCall(t *testing.T) {
	cfg, err := credential.LoadConfig(func(k string) string {
		return map[string]string{"DOUYIN_CREDENTIAL_MODE": "managed", "DOUYIN_ENVIRONMENT": "dev", "DOUYIN_APP_IDS": "ttA,ttB", "DOUYIN_CLOUD_SERVICE_ID": "svc"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Open(cfg, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if c.cloud != cloudBase || c.api != nil {
		t.Fatal("托管模式应只走云调用")
	}
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("access-token") != "" || r.Header.Get("x-token") != "" {
			t.Error("托管模式不应携带 Token")
		}
		if r.Header.Get("X-DYC-FROM-APP") != "ttB" || r.Header.Get("X-DYC-SERVICE") != "svc" {
			t.Error("缺少资源复用头")
		}
		seen = append(seen, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/api/webcastmate/info":
			_, _ = io.WriteString(w, `{"data":{"info":{"room_id":7214015683695250235,"anchor_open_id":"a"}}}`)
		case "/api/live_data/task/get":
			_, _ = io.WriteString(w, `{"err_no":40022,"err_msg":"bad"}`)
		default:
			_, _ = io.WriteString(w, `{"err_no":0,"err_msg":"ok","data":{"task_id":"t"}}`)
		}
	}))
	defer srv.Close()
	c.cloud = srv.URL
	ctx := context.Background()
	if id, err := c.StartTask(ctx, "ttB", "1", douyin.MsgLike); err != nil || id != "t" {
		t.Fatal(err)
	}
	if err := c.StopTask(ctx, "ttB", "1", douyin.MsgLike); err != nil {
		t.Fatal(err)
	}
	if _, err := c.TaskStatus(ctx, "ttB", "1", douyin.MsgLike); !errors.Is(err, ErrUpstream) {
		t.Fatal("业务错误码应失败")
	}
	s, err := c.LiveInfo(ctx, "ttB", credential.NewSecret(randomHex()))
	if err != nil || s.RoomID != "7214015683695250235" {
		t.Fatal("托管模式直播信息异常")
	}
	if _, err := c.StartTask(ctx, "ttC", "1", douyin.MsgLike); !errors.Is(err, credential.ErrUnknownApp) {
		t.Fatal("未配置应用应拒绝")
	}
	if len(seen) != 4 {
		t.Fatalf("调用次数 %d", len(seen))
	}
}
