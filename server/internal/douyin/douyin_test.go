package douyin

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	p "livegame/internal/platform"
)

const (
	testApp    = "tt_demo_app_1"
	testSecret = "demoPushSecret_01"
	testRoom   = "7214015683695250235"
)

func liveCaps() Capabilities {
	return Capabilities{Comment: true, Gift: true, Like: true}
}

func setup(t *testing.T, caps Capabilities) (*Registry, *MemorySessions, *MemoryInbox) {
	t.Helper()
	sessions := NewMemorySessions()
	inbox := NewMemoryInbox()
	reg, err := NewRegistry([]AppConfig{{AppID: testApp, PushSecret: testSecret, Caps: caps}}, sessions, inbox)
	if err != nil {
		t.Fatal(err)
	}
	if err := BindLiveSession(sessions, AppConfig{AppID: testApp, PushSecret: testSecret, Caps: caps}, testRoom, "anchor_demo"); err != nil {
		t.Fatal(err)
	}
	return reg, sessions, inbox
}

func sample(msgType, file string) Sample {
	body, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		panic(err)
	}
	return Sample{AppID: testApp, RoomID: testRoom, MsgType: msgType, Nonce: "n-1", Stamp: "1700000000000", Secret: testSecret, Body: string(body)}
}

func post(t *testing.T, h http.Handler, app string, s Sample, mutate func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/douyin/apps/"+app+"/live_data", bytes.NewBufferString(s.Body))
	req.Header = s.Header()
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestOfficialSignatureExample(t *testing.T) {
	header, body, secret, want := OfficialSignExample()
	if got := PushSignature(header, body, secret); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestConfigAllowsExplicitFollow(t *testing.T) {
	if err := (AppConfig{AppID: testApp, PushSecret: testSecret, Caps: Capabilities{Follow: true}}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (AppConfig{AppID: "", PushSecret: testSecret}).Validate(); err == nil {
		t.Fatal("空应用应失败")
	}
	if err := (AppConfig{AppID: testApp, PushSecret: "含中文secret"}).Validate(); err == nil {
		t.Fatal("非 ASCII 密钥应失败")
	}
}

func TestIngestGiftKeepsOfficialID(t *testing.T) {
	reg, _, inbox := setup(t, liveCaps())
	s := sample(MsgGift, "gift.json")
	rec := post(t, reg.Handler(), testApp, s, nil)
	if rec.Code != 200 {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	ev, ok := inbox.Get(testApp, testRoom, "gift-10002")
	if !ok {
		t.Fatal("礼物未入库")
	}
	wantID := "IkkadLfz7O/a5UR45p/OOCCG6ewAWVbsuzR/Z+v1v76CBU+mTG/wPjqdpfg="
	if ev.SecGiftID != wantID || ev.SecOpenID != "openid_demo_user_1" || ev.GiftNum != 2 || ev.Timestamp != 1649068964000 {
		t.Fatalf("%+v", ev)
	}
	if ev.SecGiftID != wantID || p.ID.MatchString(ev.SecGiftID) {
		t.Fatal("官方礼物 ID 必须保持原串，不能改写成或套用本地模拟 ID 规则")
	}
	if ev.AvatarURL != "" {
		t.Fatal("头像能力默认关闭，不应保留 avatar_url")
	}
}

func TestIngestLikeAndComment(t *testing.T) {
	reg, _, inbox := setup(t, liveCaps())
	h := reg.Handler()
	if rec := post(t, h, testApp, sample(MsgLike, "like.json"), nil); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := post(t, h, testApp, sample(MsgComment, "comment.json"), nil); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	like, ok := inbox.Get(testApp, testRoom, "like-10003")
	if !ok || like.LikeNum != 15 || like.Count != 15 || like.SecOpenID != "openid_demo_user_1" {
		t.Fatalf("点赞解析异常: %+v", like)
	}
	cmt, ok := inbox.Get(testApp, testRoom, "cmt-10001")
	if !ok || cmt.Content != "红" || cmt.Count != 1 || cmt.Timestamp != 1649068964000 {
		t.Fatalf("评论解析异常: %+v", cmt)
	}
}

func TestDuplicateRetryIsIdempotent(t *testing.T) {
	reg, _, inbox := setup(t, liveCaps())
	s := sample(MsgComment, "comment.json")
	h := reg.Handler()
	if rec := post(t, h, testApp, s, nil); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	rec := post(t, h, testApp, s, nil)
	if rec.Code != 200 {
		t.Fatalf("重复推送应 2XX，得到 %d", rec.Code)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["duplicate"].(float64) != 1 || out["accepted"].(float64) != 0 {
		t.Fatalf("%v", out)
	}
	if _, ok := inbox.Get(testApp, testRoom, "cmt-10001"); !ok {
		t.Fatal("首次记录丢失")
	}
}

func TestTamperedBodyRejected(t *testing.T) {
	reg, _, inbox := setup(t, liveCaps())
	s := sample(MsgLike, "like.json")
	rec := post(t, reg.Handler(), testApp, s, func(req *http.Request) {
		req.Body = io.NopCloser(bytes.NewBufferString(s.Body + " "))
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("篡改后应 401，得到 %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := inbox.Get(testApp, testRoom, "like-10003"); ok {
		t.Fatal("篡改请求不应入库")
	}
}

func TestWrongAppRejected(t *testing.T) {
	reg, _, _ := setup(t, liveCaps())
	s := sample(MsgComment, "comment.json")
	rec := post(t, reg.Handler(), "tt_other_app", s, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("错误应用应 403，得到 %d", rec.Code)
	}
}

func TestEmptyFieldsRejected(t *testing.T) {
	reg, _, _ := setup(t, liveCaps())
	s := sample(MsgGift, "gift.json")
	s.Body = `[{"msg_id":"","sec_openid":"openid_demo_user_1","sec_gift_id":"x","gift_num":1,"timestamp":1}]`
	s = resign(s)
	rec := post(t, reg.Handler(), testApp, s, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("空字段应 400，得到 %d %s", rec.Code, rec.Body.String())
	}
}

func TestInactiveSessionRejected(t *testing.T) {
	reg, sessions, _ := setup(t, liveCaps())
	sessions.CloseRoom(testApp, testRoom)
	rec := post(t, reg.Handler(), testApp, sample(MsgComment, "comment.json"), nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("失效会话应 403，得到 %d", rec.Code)
	}
}

func TestFansclubAndFollowDisabledByDefault(t *testing.T) {
	reg, _, _ := setup(t, liveCaps())
	rec := post(t, reg.Handler(), testApp, sample(MsgFansclub, "fansclub.json"), nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("粉丝团默认关闭，得到 %d", rec.Code)
	}
	s := sample(MsgComment, "comment.json")
	s.MsgType = "live_follow"
	s = resign(s)
	rec = post(t, reg.Handler(), testApp, s, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("关注类型应拒绝，得到 %d", rec.Code)
	}
}

func TestOutOfOrderAccepted(t *testing.T) {
	reg, _, inbox := setup(t, liveCaps())
	later := sample(MsgLike, "like.json")
	earlier := sample(MsgComment, "comment.json")
	h := reg.Handler()
	if rec := post(t, h, testApp, later, nil); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := post(t, h, testApp, earlier, nil); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if _, ok := inbox.Get(testApp, testRoom, "like-10003"); !ok {
		t.Fatal("后到的较早业务不应被时序丢弃")
	}
}

func TestSameIDDifferentBodyConflict(t *testing.T) {
	reg, _, _ := setup(t, liveCaps())
	s := sample(MsgComment, "comment.json")
	h := reg.Handler()
	if rec := post(t, h, testApp, s, nil); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	s.Body = `[{"msg_id":"cmt-10001","sec_openid":"openid_demo_user_1","content":"蓝","nickname":"脱敏观众","timestamp":1649068964000}]`
	s = resign(s)
	rec := post(t, h, testApp, s, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("同 ID 不同内容应 409，得到 %d %s", rec.Code, rec.Body.String())
	}
}

func TestStoreFailureReturns5xx(t *testing.T) {
	sessions := NewMemorySessions()
	app := AppConfig{AppID: testApp, PushSecret: testSecret, Caps: liveCaps()}
	reg, err := NewRegistry([]AppConfig{app}, sessions, FailInbox{})
	if err != nil {
		t.Fatal(err)
	}
	if err := BindLiveSession(sessions, app, testRoom, "anchor_demo"); err != nil {
		t.Fatal(err)
	}
	rec := post(t, reg.Handler(), testApp, sample(MsgComment, "comment.json"), nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("存储失败应 503 以便平台重试，得到 %d", rec.Code)
	}
}

func TestOfflinePlatformDoesNotCallNetwork(t *testing.T) {
	var api Platform = OfflinePlatform{}
	if err := api.StartTask(testApp, testRoom, MsgGift); !errors.Is(err, ErrUnauthorizedAPI) {
		t.Fatal(err)
	}
}

func TestLocalEventIDRuleNotApplied(t *testing.T) {
	id := "IkkadLfz7O/a5UR45p/OOCCG6ewAWVbsuzR/Z+v1v76CBU+mTG/wPjqdpfg="
	if p.ID.MatchString(id) {
		t.Fatal("官方礼物 ID 不应匹配本地模拟规则")
	}
}

func resign(s Sample) Sample {
	return s
}

func TestFollowPush(t *testing.T) {
	reg, _, inbox := setup(t, Capabilities{Follow: true})
	s := Sample{AppID: testApp, RoomID: testRoom, MsgType: MsgFollow, Nonce: "n", Stamp: "1700000000000", Secret: testSecret,
		Body: `[{"msg_id":"f1","sec_openid":"viewer","nickname":"路人","follow_sec_openid":"anchor_demo","user_follow_action":1,"timestamp":1700000000000}]`}
	if got := post(t, reg.Handler(), testApp, s, nil); got.Code != 200 {
		t.Fatal(got.Code)
	}
	ev, ok := inbox.Get(testApp, testRoom, "f1")
	if !ok || ev.FollowTarget != "anchor_demo" || ev.FollowAction != 1 {
		t.Fatal("关注字段错误")
	}
	s.Body = `[{"msg_id":"f2","sec_openid":"viewer","follow_sec_openid":"anchor_demo","user_follow_action":4,"timestamp":1700000000001}]`
	if got := post(t, reg.Handler(), testApp, s, nil); got.Code != 400 {
		t.Fatal(got.Code)
	}
}
