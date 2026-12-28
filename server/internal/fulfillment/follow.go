package fulfillment

import (
	"context"
	"strings"

	"livegame/internal/douyin"
)

// 关系按应用、房间、主播和观众隔离。当前提示独立于游戏局，不产生礼物履约或积分。
type FollowState struct {
	ID            string `gorm:"primaryKey"`
	Anchor        string
	Stamp, Action int64
	Notice        string
	Shown         int64
}

func (FollowState) TableName() string { return "lg_follow_state" }

func (t *sqlTx) Follow(id string) (FollowState, bool, error) { return lockOne[FollowState](t.db, id) }

func (t *sqlTx) SaveFollow(f FollowState) error { return upsert(t.db, &f) }

func (t *memTx) Follow(id string) (FollowState, bool, error) { return get(t.s.follows, id) }

func (t *memTx) SaveFollow(f FollowState) error { return put(t, "follow", t.s.follows, f.ID, f) }

func ingestFollow(tx Tx, sess Session, ev douyin.Event, rec Event) error {
	feed, ok, err := tx.Follow(digest("feed", sess.ID))
	if err != nil {
		return err
	}
	if !ok {
		return ErrSession
	}
	if ev.FollowAction < 1 || ev.FollowAction > 3 || ev.FollowTarget == "" || ev.FollowTarget == ev.SecOpenID || ev.Timestamp <= 0 {
		return douyin.ErrPayload
	}
	viewer, name := ev.SecOpenID, ev.Nickname
	if digest("anchor", ev.FollowTarget) != feed.Anchor {
		if digest("anchor", ev.SecOpenID) != feed.Anchor || ev.FollowAction != 3 {
			return douyin.ErrPayload
		}
		viewer, name = ev.FollowTarget, ev.FollowName
	}
	key := digest("follow", sess.RoomKey, feed.Anchor, viewer)
	prev, _, err := tx.Follow(key)
	if err != nil {
		return err
	}
	if ev.Timestamp <= prev.Stamp {
		rec.Business = BizIgnored
		rec.Reason = "过期关系事件"
		return tx.InsertEvent(rec)
	}
	row := FollowState{ID: key, Anchor: feed.Anchor, Stamp: ev.Timestamp, Action: ev.FollowAction, Shown: prev.Shown}
	if row.Action != 2 && prev.Action != row.Action && (prev.Shown == 0 || rec.ReceivedAt-prev.Shown >= 30000) {
		row.Shown = rec.ReceivedAt
		if feed.Shown == 0 || rec.ReceivedAt-feed.Shown >= 2500 {
			label := []rune(strings.TrimSpace(name))
			if len(label) == 0 {
				label = []rune("观众")
			}
			feed.Notice = string(label[:min(len(label), 8)]) + " 点亮了星火"
			if row.Action == 3 {
				feed.Notice = string(label[:min(len(label), 8)]) + " 点亮双星"
			}
			feed.Shown = rec.ReceivedAt
			if err := tx.SaveFollow(feed); err != nil {
				return err
			}
		}
	}
	if err := tx.SaveFollow(row); err != nil {
		return err
	}
	rec.Business = BizApplied
	return tx.InsertEvent(rec)
}

func (s *Service) FollowNotice(ctx context.Context, id string) (string, int64, error) {
	var feed FollowState
	err := s.repo.Tx(ctx, func(tx Tx) error {
		var err error
		feed, _, err = tx.Follow(digest("feed", id))
		return err
	})
	if s.now()-feed.Shown > 3500 {
		return "", 0, err
	}
	return feed.Notice, feed.Shown, err
}
