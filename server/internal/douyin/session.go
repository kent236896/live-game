package douyin

import "sync"

type SessionStore interface {
	Lookup(appID, roomID string) (Session, bool)
	Bind(s Session)
	CloseRoom(appID, roomID string)
}

type MemorySessions struct {
	mu   sync.Mutex
	data map[string]Session
}

func NewMemorySessions() *MemorySessions {
	return &MemorySessions{data: map[string]Session{}}
}

func sessionKey(appID, roomID string) string { return appID + "\x00" + roomID }

func (m *MemorySessions) Lookup(appID, roomID string) (Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.data[sessionKey(appID, roomID)]
	return s, ok
}

func (m *MemorySessions) Bind(s Session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[sessionKey(s.AppID, s.RoomID)] = s
}

func (m *MemorySessions) CloseRoom(appID, roomID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := sessionKey(appID, roomID)
	s, ok := m.data[k]
	if !ok {
		return
	}
	s.Active = false
	m.data[k] = s
}

func BindLiveSession(store SessionStore, app AppConfig, roomID, anchorOpenID string) error {
	if err := app.Validate(); err != nil {
		return err
	}
	if roomID == "" {
		return ErrSession
	}
	store.Bind(Session{AppID: app.AppID, RoomID: roomID, AnchorOpenID: anchorOpenID, Active: true})
	return nil
}
