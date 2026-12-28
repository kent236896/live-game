package fulfillment

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"livegame/internal/douyin"
	p "livegame/internal/platform"
)

type Options struct {
	Follow bool
	Clock  Clock
	// 投递
	DeliveryTimeout  time.Duration
	ProcessTimeout   time.Duration
	DeliveryBackoff  time.Duration
	DeliveryMaxTries int
	DeliveryDeadline time.Duration
	// 上报
	ReportTimeout  time.Duration
	ReportLease    time.Duration
	ReportBackoff  time.Duration
	ReportMaxWait  time.Duration
	ReportMaxTries int
	BatchSize      int
	// OnGameChanged 在提交后通知普通快照通道。
	OnGameChanged func(gameKey string)
}

func (o Options) defaults() Options {
	if o.Clock == nil {
		o.Clock = SystemClock{}
	}
	d := func(v *time.Duration, def time.Duration) {
		if *v <= 0 {
			*v = def
		}
	}
	n := func(v *int, def int) {
		if *v <= 0 {
			*v = def
		}
	}
	d(&o.DeliveryTimeout, 3*time.Second)
	d(&o.ProcessTimeout, 30*time.Second)
	d(&o.DeliveryBackoff, 30*time.Second)
	n(&o.DeliveryMaxTries, 8)
	d(&o.DeliveryDeadline, 5*time.Minute)
	d(&o.ReportTimeout, 6*time.Second)
	d(&o.ReportLease, 20*time.Second)
	d(&o.ReportBackoff, time.Second)
	d(&o.ReportMaxWait, time.Minute)
	n(&o.ReportMaxTries, 8)
	n(&o.BatchSize, 50)
	return o
}

type Service struct {
	repo     Repo
	games    map[string]Game
	reporter Reporter
	opt      Options

	mu      sync.Mutex
	waiters map[string]chan struct{}
}

// NewService 的 games 以官方 app_id 为键。reporter 为 nil 时上游上报保持关闭。
func NewService(repo Repo, games map[string]Game, reporter Reporter, opt Options) (*Service, error) {
	if repo == nil || len(games) == 0 {
		return nil, fmt.Errorf("%w: 缺少存储或玩法", douyin.ErrConfig)
	}
	opt = opt.defaults()
	if opt.ReportLease <= opt.ReportTimeout {
		return nil, fmt.Errorf("%w: 上报租约须大于超时", douyin.ErrConfig)
	}
	for app, g := range games {
		if app == "" || g == nil {
			return nil, fmt.Errorf("%w: 玩法映射无效", douyin.ErrConfig)
		}
	}
	return &Service{repo: repo, games: games, reporter: reporter, opt: opt, waiters: map[string]chan struct{}{}}, nil
}

func (s *Service) now() int64 { return s.opt.Clock.Now().UnixMilli() }

func randomID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func backoff(base, limit time.Duration, attempt int) time.Duration {
	d := base
	for i := 1; i < attempt && d < limit; i++ {
		d *= 2
	}
	return min(d, limit)
}

// OpenSession 为已核实的直播会话签发客户端凭据，并结束同房间的旧会话。
func (s *Service) OpenSession(ctx context.Context, live douyin.Session, gameKey string) (string, string, error) {
	if !live.Active || live.RoomID == "" || gameKey == "" || len(gameKey) > 150 {
		return "", "", ErrSession
	}
	if _, ok := s.games[live.AppID]; !ok {
		return "", "", douyin.ErrApp
	}
	id, token := randomID(16), randomID(32)
	now := s.now()
	err := s.repo.Tx(ctx, func(tx Tx) error {
		room, err := tx.EnsureRoom(Room{ID: roomKey(live.AppID, live.RoomID), AppID: live.AppID, RoomID: live.RoomID})
		if err != nil {
			return err
		}
		if room.SessionID != "" {
			if err := s.endSession(tx, room.SessionID, now); err != nil {
				return err
			}
		}
		sess := Session{ID: id, RoomKey: room.ID, AppID: live.AppID, RoomID: live.RoomID, GameKey: gameKey,
			TokenHash: digest("token", token), Active: true, CreatedAt: now}
		if err := tx.SaveSession(sess); err != nil {
			return err
		}
		if s.opt.Follow {
			if live.AnchorOpenID == "" {
				return ErrSession
			}
			if err := tx.SaveFollow(FollowState{ID: digest("feed", id), Anchor: digest("anchor", live.AnchorOpenID)}); err != nil {
				return err
			}
		}
		room.SessionID = id
		return tx.SaveRoom(room)
	})
	if err != nil {
		return "", "", err
	}
	return id, token, nil
}

func (s *Service) CloseSession(ctx context.Context, appID, roomID, sessionID string) error {
	now := s.now()
	return s.repo.Tx(ctx, func(tx Tx) error {
		room, ok, err := tx.Room(roomKey(appID, roomID))
		if err != nil {
			return err
		}
		if !ok || room.SessionID != sessionID {
			return ErrSession
		}
		if err := s.endSession(tx, sessionID, now); err != nil {
			return err
		}
		room.SessionID = ""
		return tx.SaveRoom(room)
	})
}

func (s *Service) endSession(tx Tx, id string, now int64) error {
	sess, ok, err := tx.Session(id)
	if err != nil || !ok || !sess.Active {
		return err
	}
	sess.Active, sess.ClosedAt = false, now
	if err := tx.SaveSession(sess); err != nil {
		return err
	}
	reports, err := tx.BlockedReports(id)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, r := range reports {
		r.State = ReportClosed
		if err := tx.SaveReport(r); err != nil {
			return err
		}
		if seen[r.EventID] {
			continue
		}
		seen[r.EventID] = true
		d, ok, err := tx.Delivery(r.EventID)
		if err != nil {
			return err
		}
		if ok && d.State != DeliveryProcessed {
			d.State = DeliveryClosed
			if err := tx.SaveDelivery(d); err != nil {
				return err
			}
			if err := s.review(tx, d.ID, d.RoomKey, sess.AppID, FailSessionEnded, d.ID, "会话结束前未完成客户端回执", now); err != nil {
				return err
			}
		}
	}
	return nil
}

// Put 实现 douyin.Inbox，在同一事务内完成去重、入账、投递与上报记录。
func (s *Service) Put(ev douyin.Event) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.Ingest(ctx, ev)
}

func (s *Service) Get(appID, roomID, msgID string) (douyin.Event, bool) {
	var out douyin.Event
	found := false
	_ = s.repo.Tx(context.Background(), func(tx Tx) error {
		for _, t := range []string{douyin.MsgGift, douyin.MsgComment, douyin.MsgLike, douyin.MsgFollow} {
			e, ok, err := tx.PeekEvent(BusinessID(appID, roomID, t, msgID))
			if err != nil {
				return err
			}
			if ok {
				var pl Payload
				_ = json.Unmarshal(e.Payload, &pl)
				out = douyin.Event{AppID: e.AppID, RoomID: e.RoomID, MsgType: e.MsgType, MsgID: e.MsgID,
					FollowAction: pl.FollowAction, FollowName: pl.FollowName, FollowTarget: pl.FollowTarget, SecOpenID: pl.SecOpenID, Nickname: pl.Nickname, Content: pl.Content, SecGiftID: pl.SecGiftID,
					MagicGiftID: pl.MagicGiftID, GiftNum: pl.GiftNum, GiftValue: pl.GiftValue, LikeNum: pl.LikeNum,
					Timestamp: pl.Timestamp, Test: pl.Test, AudienceOpen: pl.AudienceOpen}
				found = true
				return nil
			}
		}
		return nil
	})
	return out, found
}

func (s *Service) Ingest(ctx context.Context, ev douyin.Event) (bool, error) {
	if !Supported(ev.MsgType) && !(ev.MsgType == douyin.MsgFollow && s.opt.Follow) {
		return false, fmt.Errorf("%w: %s 缺少履约依据", douyin.ErrDisabled, ev.MsgType)
	}
	game, ok := s.games[ev.AppID]
	if !ok {
		return false, douyin.ErrApp
	}
	if ev.RoomID == "" || ev.MsgID == "" || ev.SecOpenID == "" {
		return false, douyin.ErrPayload
	}
	id := BusinessID(ev.AppID, ev.RoomID, ev.MsgType, ev.MsgID)
	fp, payload := fingerprint(payloadOf(ev))
	now := s.now()
	var dup bool
	var changed, sessionID string
	err := s.repo.Tx(ctx, func(tx Tx) error {
		dup, changed, sessionID = false, "", ""
		room, ok, err := tx.Room(roomKey(ev.AppID, ev.RoomID))
		if err != nil {
			return err
		}
		if !ok || room.SessionID == "" {
			return douyin.ErrSession
		}
		sess, ok, err := tx.Session(room.SessionID)
		if err != nil {
			return err
		}
		if !ok || !sess.Active {
			return douyin.ErrSession
		}
		old, exists, err := tx.Event(id)
		if err != nil {
			return err
		}
		if exists {
			if old.Fingerprint != fp {
				return douyin.ErrConflict
			}
			dup = true
			return nil
		}

		if ev.MsgType == douyin.MsgFollow {
			return ingestFollow(tx, sess, ev, Event{ID: id, RoomKey: room.ID, SessionID: sess.ID, AppID: ev.AppID, RoomID: ev.RoomID, MsgType: ev.MsgType, MsgID: ev.MsgID, Fingerprint: fp, Payload: payload, ReceivedAt: now})
		}
		snap, hasGame, err := tx.Game(sess.GameKey)
		if err != nil {
			return err
		}
		at := max(now, snap.At)
		elapsed := at - snap.At
		if snap.At == 0 {
			elapsed = 0
		}
		var state json.RawMessage
		if hasGame {
			state = snap.State
		}
		out, err := game.Apply(state, id, ev, elapsed)
		if err != nil {
			return err
		}
		rec := Event{ID: id, RoomKey: room.ID, SessionID: sess.ID, AppID: ev.AppID, RoomID: ev.RoomID,
			MsgType: ev.MsgType, MsgID: ev.MsgID, Fingerprint: fp, Payload: payload,
			Business: out.Business, Reason: clip(out.Reason), ReceivedAt: now}
		switch out.Business {
		case BizApplied:
			if !hasGame {
				return errors.New("玩法房间不存在")
			}
			snap.Version++
			snap.At = at
			snap.State = out.Result.State
			snap.Due = 0
			if out.Result.Wait > 0 {
				snap.Due = at + out.Result.Wait
			}
			body, _ := json.Marshal(out.Command)
			if err := tx.SaveGame(snap, p.Event{Room: snap.Key, ID: out.Command.ID, Body: body, At: at, Kind: out.Command.Kind, Version: snap.Version}); err != nil {
				return err
			}
			rec.GameVersion = snap.Version
			changed = snap.Key
		case BizIgnored, BizRejected:
		default:
			return errors.New("未知入账结果")
		}
		if err := tx.InsertEvent(rec); err != nil {
			return err
		}

		reportState := ReportBlocked
		if out.Business == BizRejected {
			reportState = ReportReview
			if err := s.review(tx, id, room.ID, ev.AppID, FailBusiness, id, out.Reason, now); err != nil {
				return err
			}
		} else {
			sess.Seq++
			if err := tx.SaveSession(sess); err != nil {
				return err
			}
			d := Delivery{ID: id, RoomKey: room.ID, SessionID: sess.ID, Seq: sess.Seq, State: DeliveryPending,
				NextAt: now, DeadlineAt: now + s.opt.DeliveryDeadline.Milliseconds()}
			if err := tx.SaveDelivery(d); err != nil {
				return err
			}
			sessionID = sess.ID
		}
		for _, ack := range []int64{AckReceived, AckProcessed} {
			r := Report{ID: reportID(id, ack), EventID: id, RoomKey: room.ID, SessionID: sess.ID, AckType: ack, State: reportState}
			if err := tx.SaveReport(r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		switch {
		case errors.Is(err, douyin.ErrPayload), errors.Is(err, douyin.ErrSession), errors.Is(err, douyin.ErrConflict):
			return false, err
		}
		return false, fmt.Errorf("%w: %v", douyin.ErrStore, err)
	}
	if changed != "" && s.opt.OnGameChanged != nil {
		s.opt.OnGameChanged(changed)
	}
	if sessionID != "" {
		s.wake(sessionID)
	}
	return dup, nil
}

func clip(v string) string {
	r := []rune(v)
	if len(r) > 255 {
		return string(r[:255])
	}
	return v
}

func (s *Service) review(tx Tx, eventID, room, appID, category, subject, detail string, now int64) error {
	id := subject + ":" + category
	old, ok, err := tx.Review(id)
	if err != nil {
		return err
	}
	if ok && old.State == ReviewOpen {
		return nil
	}
	return tx.SaveReview(Review{ID: id, EventID: eventID, RoomKey: room, AppID: appID, Category: category,
		Subject: subject, Detail: clip(detail), State: ReviewOpen, CreatedAt: now})
}

func (s *Service) Status(ctx context.Context, id string) (Status, error) {
	var st Status
	err := s.repo.Tx(ctx, func(tx Tx) error {
		peek, ok, err := tx.PeekEvent(id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		if _, _, err := tx.Room(peek.RoomKey); err != nil {
			return err
		}
		e, ok, err := tx.Event(id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		st = Status{BusinessID: id, PlatformReceived: true, Business: e.Business}
		d, ok, err := tx.Delivery(id)
		if err != nil {
			return err
		}
		if ok {
			st.ClientReceived = d.ReceivedAt != 0
			st.VisualProcessed = d.ProcessedAt != 0
		}
		r1, _, err := tx.Report(reportID(id, AckReceived))
		if err != nil {
			return err
		}
		r2, _, err := tx.Report(reportID(id, AckProcessed))
		if err != nil {
			return err
		}
		st.UpstreamReceived, st.UpstreamProcessed = r1.State, r2.State
		st.Fulfilled = r1.State == ReportSucceeded && r2.State == ReportSucceeded
		return nil
	})
	return st, err
}

func (s *Service) wake(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch, ok := s.waiters[sessionID]; ok {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
