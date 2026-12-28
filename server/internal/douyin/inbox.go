package douyin

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

type Inbox interface {
	Put(ev Event) (duplicate bool, err error)
	Get(appID, roomID, msgID string) (Event, bool)
}

type MemoryInbox struct {
	mu   sync.Mutex
	data map[string]Event
}

func NewMemoryInbox() *MemoryInbox {
	return &MemoryInbox{data: map[string]Event{}}
}

func inboxKey(appID, roomID, msgID string) string {
	return appID + "\x00" + roomID + "\x00" + msgID
}

func HashBody(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (m *MemoryInbox) Put(ev Event) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := inboxKey(ev.AppID, ev.RoomID, ev.MsgID)
	if old, ok := m.data[k]; ok {
		if old.BodyHash != ev.BodyHash || old.MsgType != ev.MsgType {
			return false, ErrConflict
		}
		return true, nil
	}
	m.data[k] = ev
	return false, nil
}

func (m *MemoryInbox) Get(appID, roomID, msgID string) (Event, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.data[inboxKey(appID, roomID, msgID)]
	return ev, ok
}

// FailInbox 用于验证存储失败时回调返回 5XX，便于平台重试。
type FailInbox struct{}

func (FailInbox) Put(Event) (bool, error) { return false, ErrStore }
func (FailInbox) Get(string, string, string) (Event, bool) {
	return Event{}, false
}
