package storage

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	p "livegame/internal/platform"
)

// MySQL 返回数据库句柄，供事务发件箱与玩法变更共用同一事务。
func (s *Store) MySQL() (*gorm.DB, error) {
	if s.db == nil {
		return nil, errors.New("需要 MySQL 存储")
	}
	return s.db, nil
}

// Redis 返回共享的 Redis 客户端。
func (s *Store) Redis() *redis.Client { return s.cache }

// List 返回指定前缀下最近更新的房间。
func (s *Store) List(ctx context.Context, prefix string, limit int) ([]p.Snapshot, error) {
	out := []p.Snapshot{}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for k, v := range s.rooms {
			if strings.HasPrefix(k, prefix) {
				out = append(out, v)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
		return out[:min(limit, len(out))], nil
	}
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix) + "%"
	err := s.db.WithContext(ctx).Where("room_key LIKE ?", like).Order("at DESC").Limit(limit).Find(&out).Error
	return out, err
}

// LockRoom 在调用方事务内锁定玩法房间。
func LockRoom(tx *gorm.DB, key string) (p.Snapshot, bool, error) {
	var v p.Snapshot
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("room_key = ?", key).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p.Snapshot{Key: key}, false, nil
	}
	return v, err == nil, err
}

// SaveRoom 在调用方事务内写入玩法事件与新快照。
func SaveRoom(tx *gorm.DB, v p.Snapshot, ev p.Event) error {
	if err := tx.Create(&ev).Error; err != nil {
		return err
	}
	return tx.Model(&p.Snapshot{}).Where("room_key = ?", v.Key).Select("version", "at", "due", "state").Updates(v).Error
}
