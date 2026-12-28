package prod

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"livegame/internal/douyin"
	"livegame/internal/douyin/openapi"
	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
)

type teamRoom struct {
	GameKey               string `gorm:"primaryKey"`
	AppID, RoomID, Anchor string
}

func (teamRoom) TableName() string { return "lg_team_rooms" }

type teamJob struct {
	ID             int64
	GameKey, Dedup string
	Payload        []byte
	Attempts       int
	Due            int64
	Done           bool
}

func (teamJob) TableName() string { return "lg_team_jobs" }

type TeamQueue struct {
	DB     *gorm.DB
	Groups map[string]Groups
	Send   func(context.Context, openapi.TeamUpdate) error
}

func (q *TeamQueue) Bind(ctx context.Context, key string, live douyin.Session) error {
	if live.AnchorOpenID == "" {
		return errors.New("缺少主播标识")
	}
	return q.DB.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&teamRoom{key, live.AppID, live.RoomID, live.AnchorOpenID}).Error
}

func enqueue(db *gorm.DB, key string, u openapi.TeamUpdate) error {
	b, err := json.Marshal(u)
	if err != nil {
		return err
	}
	job := teamJob{GameKey: key, Payload: b, Dedup: fmt.Sprintf("%x", sha256.Sum256(b))}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&job).Error
}

// Host 在主播指令或定时推进的事务内记录开局、终局。
func (q *TeamQueue) Host(db *gorm.DB, s p.Snapshot, e p.Event) error {
	if e.Kind != "start" && e.Kind != "tick" {
		return nil
	}
	alias, _, _ := strings.Cut(s.Key, "/")
	if !q.Groups[alias].Valid() {
		return nil
	}
	var v fulfillment.TeamView
	if err := json.Unmarshal(s.State, &v); err != nil {
		return err
	}
	if v.TeamStart == 0 || (e.Kind == "tick" && v.Phase != "over") {
		return nil
	}
	var r teamRoom
	if err := db.Where("game_key = ?", s.Key).Take(&r).Error; err != nil {
		return err
	}
	u := openapi.TeamUpdate{AppID: r.AppID, RoomID: r.RoomID, RoundID: v.RoundID(s.Key), Anchor: r.Anchor, Start: v.TeamStart / 1000, Status: 1}
	if v.Phase == "over" {
		u.Status = 2
		u.End = max(u.Start, s.At/1000)
	}
	return enqueue(db, s.Key, u)
}

// Applied 仅上报真实弹幕入队，按钮选队直接通过响应返回。
func (q *TeamQueue) Applied(db *gorm.DB, s p.Snapshot, e fulfillment.Event) error {
	alias, _, _ := strings.Cut(s.Key, "/")
	g := q.Groups[alias]
	if !g.Valid() || e.MsgType != douyin.MsgComment {
		return nil
	}
	var pl fulfillment.Payload
	if err := json.Unmarshal(e.Payload, &pl); err != nil {
		return err
	}
	text := strings.TrimSpace(pl.Content)
	if text != "红" && text != "蓝" {
		return nil
	}
	var v fulfillment.TeamView
	if err := json.Unmarshal(s.State, &v); err != nil {
		return err
	}
	group := g.ID(v.Side(e.AppID, pl.SecOpenID))
	if group == "" || v.TeamStart == 0 {
		return nil
	}
	return enqueue(db, s.Key, openapi.TeamUpdate{AppID: e.AppID, RoomID: e.RoomID, RoundID: v.RoundID(s.Key), Group: group, User: pl.SecOpenID})
}

// Run 使用条件更新抢占，网络请求不持有数据库锁。失败任务阻塞同房后续上报。
func (q *TeamQueue) Run(ctx context.Context) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	next := map[string]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		db := q.DB.WithContext(ctx)
		var jobs []teamJob
		if err := db.Where("done=0 AND attempts<8 AND due<=? AND NOT EXISTS (SELECT 1 FROM lg_team_jobs prev WHERE prev.game_key=lg_team_jobs.game_key AND prev.done=0 AND prev.id<lg_team_jobs.id)", time.Now().UnixMilli()).Order("id").Limit(100).Find(&jobs).Error; err != nil {
			log.Print("选队队列读取失败")
			continue
		}
		for _, j := range jobs {
			if ctx.Err() != nil {
				return
			}
			// 移除配置后不继续向已停用的应用发送。
			alias, _, _ := strings.Cut(j.GameKey, "/")
			if !q.Groups[alias].Valid() {
				continue
			}
			var u openapi.TeamUpdate
			if json.Unmarshal(j.Payload, &u) != nil {
				log.Print("选队任务损坏 ", j.ID)
				continue
			}
			if u.Status != 0 && time.Now().Before(next[u.AppID]) {
				continue
			}
			lease := time.Now().Add(30 * time.Second).UnixMilli()
			claim := db.Model(&teamJob{}).Where("id=? AND done=0 AND due=?", j.ID, j.Due).Update("due", lease)
			if claim.Error != nil || claim.RowsAffected != 1 {
				continue
			}
			if u.Status != 0 {
				next[u.AppID] = time.Now().Add(350 * time.Millisecond)
			}
			err := q.Send(ctx, u)
			update := map[string]any{"done": true}
			if err != nil {
				log.Printf("选队上报失败 job=%d attempt=%d", j.ID, j.Attempts+1)
				update = map[string]any{"attempts": j.Attempts + 1, "due": time.Now().Add(time.Second << min(6, j.Attempts)).UnixMilli()}
			}
			if err := db.Model(&teamJob{}).Where("id=? AND due=?", j.ID, lease).Updates(update).Error; err != nil {
				log.Print("选队任务保存失败 ", j.ID)
			}
		}
	}
}
