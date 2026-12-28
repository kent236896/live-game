package douyin

import (
	"fmt"
	"net/http"
)

type Registry struct {
	apps     map[string]AppConfig
	sessions SessionStore
	inbox    Inbox
}

func NewRegistry(apps []AppConfig, sessions SessionStore, inbox Inbox) (*Registry, error) {
	if sessions == nil || inbox == nil {
		return nil, fmt.Errorf("%w: 缺少会话或收件箱", ErrConfig)
	}
	r := &Registry{apps: map[string]AppConfig{}, sessions: sessions, inbox: inbox}
	for _, app := range apps {
		if err := app.Validate(); err != nil {
			return nil, err
		}
		if _, ok := r.apps[app.AppID]; ok {
			return nil, fmt.Errorf("%w: 应用重复", ErrConfig)
		}
		r.apps[app.AppID] = app
	}
	if len(r.apps) == 0 {
		return nil, fmt.Errorf("%w: 至少配置一个应用", ErrConfig)
	}
	return r, nil
}

func (r *Registry) App(appID string) (AppConfig, bool) {
	app, ok := r.apps[appID]
	return app, ok
}

type PushRequest struct {
	AppID  string
	Header http.Header
	Body   []byte
}

func (r *Registry) Ingest(req PushRequest) (InboxResult, []Event, error) {
	app, ok := r.apps[req.AppID]
	if !ok {
		return InboxResult{}, nil, ErrApp
	}
	if err := VerifyPushSignature(req.Header, req.Body, app.PushSecret); err != nil {
		return InboxResult{}, nil, err
	}
	return r.accept(app, req)
}

// IngestVerified 供调用方已完成来源校验的内网回调使用。
func (r *Registry) IngestVerified(req PushRequest) (InboxResult, []Event, error) {
	app, ok := r.apps[req.AppID]
	if !ok {
		return InboxResult{}, nil, ErrApp
	}
	return r.accept(app, req)
}

func (r *Registry) accept(app AppConfig, req PushRequest) (InboxResult, []Event, error) {
	roomID := req.Header.Get("x-roomid")
	msgType := req.Header.Get("x-msg-type")
	if roomID == "" || msgType == "" {
		return InboxResult{}, nil, ErrPayload
	}
	sess, ok := r.sessions.Lookup(app.AppID, roomID)
	if !ok || !sess.Active || sess.AppID != app.AppID || sess.RoomID != roomID {
		return InboxResult{}, nil, ErrSession
	}
	events, err := ParsePayload(msgType, req.Body, app.Caps)
	if err != nil {
		return InboxResult{}, nil, err
	}
	hash := HashBody(req.Body)
	var result InboxResult
	for i := range events {
		events[i].AppID = app.AppID
		events[i].RoomID = roomID
		events[i].BodyHash = hash
		dup, err := r.inbox.Put(events[i])
		if err != nil {
			return result, events, err
		}
		if dup {
			result.Duplicate++
		} else {
			result.Accepted++
		}
	}
	return result, events, nil
}
