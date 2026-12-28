package fulfillment

import (
	"context"
	"encoding/json"
	"sync"
)

// Conn 是一次客户端连接。同一会话重连会生成新的连接代次。
type Conn struct {
	sessionID  string
	roomKey    string
	generation int64
	mu         sync.Mutex
	replayed   bool
	cursor     int64
}

// Frame 是逐事件投递帧，与普通快照分开。
type Frame struct {
	Type        string  `json:"type"`
	BusinessID  string  `json:"business_id"`
	Seq         int64   `json:"seq"`
	Attempt     int     `json:"attempt"`
	Received    bool    `json:"received"`
	Business    string  `json:"business"`
	Reason      string  `json:"reason,omitempty"`
	GameVersion int64   `json:"game_version,omitempty"`
	Event       Payload `json:"event"`
}

type Receipt struct {
	BusinessID string `json:"business_id"`
	Stage      string `json:"stage"`
	// ClientTime 只原样转交上游，不参与服务端裁决。
	ClientTime int64 `json:"client_time"`
}

type ReceiptResult struct {
	BusinessID string `json:"business_id"`
	Stage      string `json:"stage"`
	Duplicate  bool   `json:"duplicate"`
}

// Connect 校验会话凭据并接管该会话的投递。
func (s *Service) Connect(ctx context.Context, token string) (*Conn, error) {
	if token == "" {
		return nil, ErrSession
	}
	var c *Conn
	err := s.repo.Tx(ctx, func(tx Tx) error {
		peek, ok, err := tx.SessionByToken(digest("token", token))
		if err != nil {
			return err
		}
		if !ok {
			return ErrSession
		}
		sess, err := activeSession(tx, peek.RoomKey, peek.ID)
		if err != nil {
			return err
		}
		sess.Generation++
		c = &Conn{sessionID: sess.ID, roomKey: sess.RoomKey, generation: sess.Generation}
		return tx.SaveSession(sess)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

func activeSession(tx Tx, room, id string) (Session, error) {
	r, ok, err := tx.Room(room)
	if err != nil {
		return Session{}, err
	}
	if !ok || r.SessionID != id {
		return Session{}, ErrSession
	}
	sess, ok, err := tx.Session(id)
	if err != nil {
		return Session{}, err
	}
	if !ok || !sess.Active {
		return Session{}, ErrSession
	}
	return sess, nil
}

func connSession(tx Tx, c *Conn) (Session, error) {
	if c == nil {
		return Session{}, ErrSession
	}
	sess, err := activeSession(tx, c.roomKey, c.sessionID)
	if err != nil {
		return Session{}, err
	}
	if sess.Generation != c.generation {
		return Session{}, ErrStaleConnection
	}
	return sess, nil
}

// Poll 返回当前应发送的事件。新连接首次调用补发全部未完成事件。
func (s *Service) Poll(ctx context.Context, c *Conn) ([]Frame, error) {
	if c == nil {
		return nil, ErrSession
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := s.now()
	var frames []Frame
	cursor, done := c.cursor, c.replayed
	err := s.repo.Tx(ctx, func(tx Tx) error {
		frames, cursor, done = nil, c.cursor, c.replayed
		sess, err := connSession(tx, c)
		if err != nil {
			return err
		}
		after, due := int64(0), now
		if !c.replayed {
			after, due = c.cursor, 0
		}
		list, err := tx.OpenDeliveries(sess.ID, after, due, s.opt.BatchSize)
		if err != nil {
			return err
		}
		if !c.replayed {
			if len(list) < s.opt.BatchSize {
				done = true
			} else {
				cursor = list[len(list)-1].Seq
			}
		}
		for _, d := range list {
			if d.DeadlineAt <= now {
				if err := s.expireDelivery(tx, d, sess.AppID, now); err != nil {
					return err
				}
				continue
			}
			if d.Attempts >= s.opt.DeliveryMaxTries {
				if err := s.expireDelivery(tx, d, sess.AppID, now); err != nil {
					return err
				}
				continue
			}
			e, ok, err := tx.Event(d.ID)
			if err != nil {
				return err
			}
			if !ok {
				return ErrNotFound
			}
			f := Frame{Type: "event", BusinessID: d.ID, Seq: d.Seq, Received: d.ReceivedAt != 0,
				Business: e.Business, Reason: e.Reason, GameVersion: e.GameVersion}
			if err := json.Unmarshal(e.Payload, &f.Event); err != nil {
				return err
			}
			d.Attempts++
			f.Attempt = d.Attempts
			base := s.opt.DeliveryTimeout
			if d.ReceivedAt != 0 {
				base = s.opt.ProcessTimeout
			}
			d.NextAt = now + backoff(base, max(base, s.opt.DeliveryBackoff), d.Attempts).Milliseconds()
			if err := tx.SaveDelivery(d); err != nil {
				return err
			}
			frames = append(frames, f)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	c.cursor, c.replayed = cursor, done
	return frames, nil
}

func (s *Service) expireDelivery(tx Tx, d Delivery, appID string, now int64) error {
	d.State = DeliveryReview
	if err := tx.SaveDelivery(d); err != nil {
		return err
	}
	detail := "客户端未确认接收"
	if d.ReceivedAt != 0 {
		detail = "客户端未确认处理完成"
	}
	return s.review(tx, d.ID, d.RoomKey, appID, FailDelivery, d.ID, detail, now)
}

// SweepDeliveries 把超过投递期限的事件转入人工核对。
func (s *Service) SweepDeliveries(ctx context.Context) (int, error) {
	now := s.now()
	var list []Delivery
	if err := s.repo.Tx(ctx, func(tx Tx) (err error) {
		list, err = tx.ExpiredDeliveries(now, s.opt.BatchSize)
		return err
	}); err != nil {
		return 0, err
	}
	n := 0
	for _, cand := range list {
		err := s.repo.Tx(ctx, func(tx Tx) error {
			if _, _, err := tx.Room(cand.RoomKey); err != nil {
				return err
			}
			d, ok, err := tx.Delivery(cand.ID)
			if err != nil || !ok || !openDelivery(d) || d.DeadlineAt > now {
				return err
			}
			sess, _, err := tx.Session(d.SessionID)
			if err != nil {
				return err
			}
			n++
			return s.expireDelivery(tx, d, sess.AppID, now)
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// Ack 记录客户端回执，并在同一事务内放行对应的上游上报。
func (s *Service) Ack(ctx context.Context, c *Conn, in Receipt) (ReceiptResult, error) {
	var ackType int64
	switch in.Stage {
	case StageReceived:
		ackType = AckReceived
	case StageProcessed:
		ackType = AckProcessed
	default:
		return ReceiptResult{}, ErrReceipt
	}
	if in.BusinessID == "" || in.ClientTime <= 0 {
		return ReceiptResult{}, ErrReceipt
	}
	now := s.now()
	res := ReceiptResult{BusinessID: in.BusinessID, Stage: in.Stage}
	err := s.repo.Tx(ctx, func(tx Tx) error {
		res.Duplicate = false
		sess, err := connSession(tx, c)
		if err != nil {
			return err
		}
		peek, ok, err := tx.PeekEvent(in.BusinessID)
		if err != nil {
			return err
		}
		if !ok || peek.SessionID != sess.ID || peek.AppID != sess.AppID || peek.RoomID != sess.RoomID {
			return ErrNotFound
		}
		d, ok, err := tx.Delivery(in.BusinessID)
		if err != nil {
			return err
		}
		if !ok || d.SessionID != sess.ID {
			return ErrNotFound
		}
		if d.Attempts == 0 {
			return ErrReceipt
		}
		if d.State == DeliveryClosed {
			return ErrReceipt
		}
		switch ackType {
		case AckReceived:
			if d.ReceivedAt != 0 {
				res.Duplicate = true
				return nil
			}
			d.ReceivedAt, d.ReceivedClientAt = now, in.ClientTime
			if d.State == DeliveryPending {
				d.State = DeliveryReceived
				d.Attempts = 1
				d.NextAt = now + s.opt.ProcessTimeout.Milliseconds()
			}
		case AckProcessed:
			if d.ReceivedAt == 0 {
				return ErrReceiptOrder
			}
			if d.ProcessedAt != 0 {
				res.Duplicate = true
				return nil
			}
			d.ProcessedAt, d.ProcessedClientAt = now, in.ClientTime
			if d.State == DeliveryReview {
				if err := closeReview(tx, d.ID+":"+FailDelivery, "late_receipt", "system", "客户端迟到回执", now); err != nil {
					return err
				}
			}
			d.State = DeliveryProcessed
		}
		if err := tx.SaveDelivery(d); err != nil {
			return err
		}
		r, ok, err := tx.Report(reportID(d.ID, ackType))
		if err != nil {
			return err
		}
		if !ok || r.State != ReportBlocked {
			return ErrReceipt
		}
		r.State, r.ClientTime, r.NextAt = ReportPending, in.ClientTime, now
		if ackType == AckProcessed {
			first, _, err := tx.Report(reportID(d.ID, AckReceived))
			if err != nil {
				return err
			}
			switch first.State {
			case ReportSucceeded:
			case ReportClosed:
				r.State = ReportClosed
			default:
				r.State = ReportWaiting
			}
		}
		return tx.SaveReport(r)
	})
	if err != nil {
		return ReceiptResult{}, err
	}
	return res, nil
}

func closeReview(tx Tx, id, resolution, operator, note string, now int64) error {
	r, ok, err := tx.Review(id)
	if err != nil || !ok || r.State != ReviewOpen {
		return err
	}
	r.State, r.Resolution, r.Operator, r.Note, r.ResolvedAt = ReviewResolved, resolution, operator, clip(note), now
	return tx.SaveReview(r)
}
