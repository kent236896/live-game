package fulfillment

import (
	"context"
	"time"

	"livegame/internal/douyin"
)

// Authenticate 校验客户端会话凭据，不改变投递连接代次。
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrSession
	}
	var out Session
	err := s.repo.Tx(ctx, func(tx Tx) error {
		peek, ok, err := tx.SessionByToken(digest("token", token))
		if err != nil {
			return err
		}
		if !ok {
			return ErrSession
		}
		out, err = activeSession(tx, peek.RoomKey, peek.ID)
		return err
	})
	return out, err
}

// Generation 返回连接代次，供无状态 HTTP 投递使用。
func (c *Conn) Generation() int64 { return c.generation }

// Resume 恢复一个已有代次的连接。replay 为真时补发全部未完成事件。
func Resume(sess Session, generation int64, replay bool) *Conn {
	return &Conn{sessionID: sess.ID, roomKey: sess.RoomKey, generation: generation, replayed: !replay}
}

// ResumeAt 从指定序号之后继续补发。
func ResumeAt(sess Session, generation, after int64) *Conn {
	return &Conn{sessionID: sess.ID, roomKey: sess.RoomKey, generation: generation, cursor: after}
}

// ReplayCursor 返回尚未完成的补发游标。
func (c *Conn) ReplayCursor() (int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cursor, !c.replayed
}

// LiveSessions 以履约会话表作为回调的会话来源。
type LiveSessions struct{ S *Service }

func (l LiveSessions) Lookup(appID, roomID string) (douyin.Session, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	found := false
	err := l.S.repo.Tx(ctx, func(tx Tx) error {
		room, ok, err := tx.Room(roomKey(appID, roomID))
		if err != nil || !ok || room.SessionID == "" {
			return err
		}
		sess, ok, err := tx.Session(room.SessionID)
		found = err == nil && ok && sess.Active
		return err
	})
	if err != nil {
		// 交给 Ingest 在事务内复核，存储故障以 5xx 返回。
		found = true
	}
	return douyin.Session{AppID: appID, RoomID: roomID, Active: found}, found
}

func (LiveSessions) Bind(douyin.Session)      {}
func (LiveSessions) CloseRoom(string, string) {}
