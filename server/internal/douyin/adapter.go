package douyin

import "net/http"

// Platform 预留官方 OpenAPI。本阶段测试适配器不访问外网。
type Platform interface {
	StartTask(appID, roomID, msgType string) error
	StopTask(appID, roomID, msgType string) error
	Ack(appID, roomID string, ackType int, data string) error
	LiveInfo(launchToken string) (Session, error)
}

// OfflinePlatform 拒绝任何真实平台调用。
type OfflinePlatform struct{}

func (OfflinePlatform) StartTask(string, string, string) error { return ErrUnauthorizedAPI }
func (OfflinePlatform) StopTask(string, string, string) error  { return ErrUnauthorizedAPI }
func (OfflinePlatform) Ack(string, string, int, string) error  { return ErrUnauthorizedAPI }
func (OfflinePlatform) LiveInfo(string) (Session, error) {
	return Session{}, ErrUnauthorizedAPI
}

// Sample 是脱敏推送样例，字段来自直播玩法官方 payload，ID 为虚构值。
type Sample struct {
	AppID   string
	RoomID  string
	MsgType string
	Nonce   string
	Stamp   string
	Secret  string
	Body    string
}

func (s Sample) Header() http.Header {
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	h.Set("x-nonce-str", s.Nonce)
	h.Set("x-timestamp", s.Stamp)
	h.Set("x-roomid", s.RoomID)
	h.Set("x-msg-type", s.MsgType)
	h.Set("x-signature", PushSignature(map[string]string{
		"x-nonce-str": s.Nonce,
		"x-timestamp": s.Stamp,
		"x-roomid":    s.RoomID,
		"x-msg-type":  s.MsgType,
	}, s.Body, s.Secret))
	return h
}

func OfficialSignExample() (map[string]string, string, string, string) {
	return map[string]string{
		"x-nonce-str": "123456",
		"x-timestamp": "456789",
		"x-roomid":    "268",
		"x-msg-type":  "live_gift",
	}, "abc123你好", "123abc", "PDcKhdlsrKEJif6uMKD2dw=="
}
