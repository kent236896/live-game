package fulfillment

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"

	"livegame/internal/douyin"
	p "livegame/internal/platform"
)

// TeamView 只投影五行擂台阵营，整场共用一个 round_id。
type TeamView struct {
	TeamStart int64
	Match     string
	Phase     string
	Players   []struct {
		UID string
		N   int
	}
}

func (v TeamView) RoundID(key string) int64 {
	if v.Match == "" {
		return 0
	}
	sum := sha256.Sum256([]byte(key + "\x00" + v.Match))
	return int64(binary.BigEndian.Uint64(sum[:])>>1) | 1
}

func (v TeamView) Side(app, user string) int {
	uid := viewerID(app, user)
	for _, pl := range v.Players {
		if pl.UID == uid && (pl.N == 0 || pl.N == 1) {
			return pl.N
		}
	}
	return -1
}

func viewerID(app, user string) string { return "dy" + digest("uid", app, user)[:32] }

// Team 在会话与房间锁内执行查询或首次选队，不产生虚假的评论履约。
func (s *Service) Team(ctx context.Context, app, room, user, name, choice string, stamp int64) (TeamView, string, error) {
	var v TeamView
	var key string
	err := s.repo.Tx(ctx, func(tx Tx) error {
		v = TeamView{}
		r, ok, err := tx.Room(roomKey(app, room))
		if err != nil {
			return err
		}
		if !ok || r.SessionID == "" {
			return ErrSession
		}
		sess, err := activeSession(tx, r.ID, r.SessionID)
		if err != nil {
			return err
		}
		key = sess.GameKey
		snap, ok, err := tx.Game(key)
		if err != nil || !ok || len(snap.State) == 0 {
			return err
		}
		if err = json.Unmarshal(snap.State, &v); err != nil {
			return err
		}
		if choice == "" || v.Phase != "pick" || v.Side(app, user) >= 0 {
			return nil
		}
		// 禁止较早对局的签名请求跨局重放。
		if v.TeamStart == 0 || stamp < v.TeamStart {
			return douyin.ErrPayload
		}
		if choice != "红" && choice != "蓝" {
			return douyin.ErrPayload
		}
		game := s.games[app]
		if game == nil {
			return douyin.ErrApp
		}
		at := max(s.now(), snap.At)
		id := digest("team", app, room, v.Match, user)
		out, err := game.Apply(snap.State, id, douyin.Event{AppID: app, RoomID: room, SecOpenID: user, Nickname: name, MsgType: douyin.MsgComment, Content: choice}, at-snap.At)
		if err != nil || out.Business != BizApplied {
			return err
		}
		var next TeamView
		if json.Unmarshal(out.Result.State, &next) != nil || next.Match != v.Match || next.Side(app, user) < 0 {
			return errors.New("无效的选队结果")
		}
		snap.Version++
		snap.At = at
		snap.State = out.Result.State
		snap.Due = 0
		if out.Result.Wait > 0 {
			snap.Due = at + out.Result.Wait
		}
		body, _ := json.Marshal(out.Command)
		v = next
		return tx.SaveGame(snap, p.Event{Room: key, ID: out.Command.ID, Body: body, At: at, Kind: "team", Version: snap.Version})
	})
	return v, key, err
}
