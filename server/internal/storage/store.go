package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	dbdriver "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	p "livegame/internal/platform"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Store struct {
	OnWrite func(*gorm.DB, p.Snapshot, p.Event) error
	db      *gorm.DB
	cache   *redis.Client
	mu      sync.Mutex
	rooms   map[string]p.Snapshot
	events  map[string]map[string]p.Event
	// OnLock 与 OnPool 可选，分别记录获取房间锁和取得连接的耗时，仅供测量。
	OnLock func(time.Duration)
	OnPool func(time.Duration)
}

func Memory() *Store {
	return &Store{rooms: map[string]p.Snapshot{}, events: map[string]map[string]p.Event{}}
}

type Config struct {
	MySQLAddr, MySQLDB, MySQLUser, MySQLPassword string
	RedisAddr, RedisUser, RedisPassword          string
	RedisDB                                      int
}

func Connect() (*Store, error) {
	get := os.Getenv
	for _, k := range []string{"MYSQL_ADDR", "MYSQL_DB", "MYSQL_USER", "REDIS_ADDR", "REDIS_DB"} {
		if get(k) == "" {
			return nil, fmt.Errorf("缺少 %s，请先生成 server/.env", k)
		}
	}
	n, e := strconv.Atoi(get("REDIS_DB"))
	if e != nil || n < 0 {
		return nil, errors.New("REDIS_DB 应为非负整数")
	}
	return Open(Config{
		MySQLAddr: get("MYSQL_ADDR"), MySQLDB: get("MYSQL_DB"), MySQLUser: get("MYSQL_USER"), MySQLPassword: get("MYSQL_PASSWORD"),
		RedisAddr: get("REDIS_ADDR"), RedisUser: get("REDIS_USERNAME"), RedisPassword: get("REDIS_PASSWORD"), RedisDB: n,
	})
}

func Open(cfg Config) (*Store, error) {
	if cfg.MySQLAddr == "" || cfg.MySQLDB == "" || cfg.MySQLUser == "" || cfg.RedisAddr == "" {
		return nil, errors.New("存储配置不完整")
	}
	if cfg.RedisDB < 0 {
		return nil, errors.New("REDIS_DB 应为非负整数")
	}
	c := dbdriver.NewConfig()
	c.User = cfg.MySQLUser
	c.Passwd = cfg.MySQLPassword
	c.Addr = cfg.MySQLAddr
	c.Net = "tcp"
	c.DBName = cfg.MySQLDB
	c.ParseTime = true
	c.Timeout = 4 * time.Second
	c.ReadTimeout = 5 * time.Second
	c.WriteTimeout = 5 * time.Second
	c.Params = map[string]string{"charset": "utf8mb4"}
	db, e := gorm.Open(mysql.Open(c.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		return nil, fmt.Errorf("%s: %w", Classify(e), e)
	}
	pool, e := db.DB()
	if e != nil {
		return nil, e
	}
	pool.SetMaxOpenConns(12)
	pool.SetMaxIdleConns(4)
	pool.SetConnMaxLifetime(3 * time.Minute)
	return &Store{db: db, cache: redis.NewClient(&redis.Options{Addr: cfg.RedisAddr, Username: cfg.RedisUser, DB: cfg.RedisDB, Password: cfg.RedisPassword, DialTimeout: 3 * time.Second, MaxRetries: -1})}, nil
}

// Classify 把连通失败分成端口不可达、认证失败、库不存在和 Redis DB 不可用。不包含口令。
func Classify(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "access denied"), strings.Contains(msg, "using password"), strings.Contains(msg, "noauth"), strings.Contains(msg, "wrongpass"), strings.Contains(msg, "invalid password"), strings.Contains(msg, "authentication"):
		return "认证失败"
	case strings.Contains(msg, "unknown database"):
		return "库不存在"
	case strings.Contains(msg, "db index is out of range"), strings.Contains(msg, "invalid db"), strings.Contains(msg, "err db"):
		return "Redis DB 不可用"
	case strings.Contains(msg, "connection refused"), strings.Contains(msg, "connectex"), strings.Contains(msg, "no connection could be made"), strings.Contains(msg, "i/o timeout"), strings.Contains(msg, "timeout"), strings.Contains(msg, "no such host"), strings.Contains(msg, "network is unreachable"), strings.Contains(msg, "wsarecv"), strings.Contains(msg, "actively refused"):
		return "端口不可达"
	default:
		return "连接失败"
	}
}
func (s *Store) Close() {
	if s.db != nil {
		pool, _ := s.db.DB()
		pool.Close()
		s.cache.Close()
	}
}
func (s *Store) Mode() string {
	if s.db == nil {
		return "memory"
	}
	return "mysql + redis"
}
func (s *Store) Check(ctx context.Context) error {
	if s.db == nil {
		return nil
	}
	db, _ := s.db.DB()
	if e := db.PingContext(ctx); e != nil {
		return fmt.Errorf("%s: %w", Classify(e), e)
	}
	if e := s.cache.Ping(ctx).Err(); e != nil {
		return fmt.Errorf("%s: %w", Classify(e), e)
	}
	if _, e := s.cache.Do(ctx, "PING").Result(); e != nil {
		return fmt.Errorf("%s: %w", Classify(e), e)
	}
	return nil
}

// testApplyHook 仅供集成测试在写入事件后、更新快照前注入失败；生产路径保持 nil。
var testApplyHook func() error

// 仅创建缺失表，已有结构的升级需要版本化迁移。
func (s *Store) Migrate() error {
	for _, v := range []any{&p.Snapshot{}, &p.Event{}} {
		m := s.db.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin").Migrator()
		if !m.HasTable(v) {
			if e := m.CreateTable(v); e != nil {
				return e
			}
		}
	}
	return nil
}
func (s *Store) Get(ctx context.Context, key string) (p.Snapshot, error) {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		v := s.rooms[key]
		v.Key = key
		return v, nil
	}
	var v p.Snapshot
	err := s.db.WithContext(ctx).Where("room_key = ?", key).Limit(1).Find(&v).Error
	v.Key = key
	return v, err
}
func (s *Store) Due(ctx context.Context, now int64) ([]p.Snapshot, error) {
	var a []p.Snapshot
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, v := range s.rooms {
			if v.Due > 0 && v.Due <= now {
				a = append(a, v)
			}
		}
		return a, nil
	}
	e := s.db.WithContext(ctx).Select("room_key", "version", "due").Where("due > 0 AND due <= ?", now).Order("due").Limit(64).Find(&a).Error
	return a, e
}

// version 是系统定时器观察到的版本，普通命令传 0。持有行锁后再次检查。
func (s *Store) Apply(ctx context.Context, key string, version int64, c p.Command, step p.Engine) (p.Snapshot, bool, error) {
	var v p.Snapshot
	var duplicate bool
	body, _ := json.Marshal(c)
	begin := time.Now()
	update := func(tx *gorm.DB) error {
		if tx == nil {
			if s.OnLock != nil {
				s.OnLock(time.Since(begin))
			}
			v = s.rooms[key]
			v.Key = key
		} else {
			locked := time.Now()
			if s.OnPool != nil {
				s.OnPool(locked.Sub(begin))
			}
			if c.Kind == "start" {
				if e := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&p.Snapshot{Key: key}).Error; e != nil {
					return e
				}
			}
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("room_key = ?", key).Take(&v).Error; e != nil {
				if errors.Is(e, gorm.ErrRecordNotFound) {
					return fmt.Errorf("%w: 请先开擂", p.Invalid)
				}
				return e
			}
			if s.OnLock != nil {
				s.OnLock(time.Since(locked))
			}
		}
		now := max(time.Now().UnixMilli(), v.At)
		if version != 0 && (v.Version != version || v.Due == 0 || v.Due > now) {
			duplicate = true
			return nil
		}
		var previous p.Event
		if tx == nil {
			previous = s.events[key][c.ID]
		} else {
			if e := tx.Where("room = ? AND id = ?", key, c.ID).Limit(1).Find(&previous).Error; e != nil {
				return e
			}
		}
		if previous.ID != "" {
			if string(previous.Body) != string(body) {
				return fmt.Errorf("%w: 同一事件 ID 对应不同内容", p.Invalid)
			}
			duplicate = true
			return nil
		}
		dt := now - v.At
		if v.At == 0 {
			dt = 0
		}
		r, e := step(v.State, c, dt)
		if e != nil {
			if errors.Is(e, p.Invalid) {
				return fmt.Errorf("%w: %s", p.Invalid, r.Error)
			}
			return e
		}
		v.Version++
		v.At = now
		v.State = r.State
		v.Due = 0
		if r.Wait > 0 {
			v.Due = now + r.Wait
		}
		ev := p.Event{Room: key, ID: c.ID, Body: body, At: now, Kind: c.Kind, Version: v.Version}
		if tx == nil {
			if s.events[key] == nil {
				s.events[key] = map[string]p.Event{}
			}
			s.events[key][c.ID] = ev
			s.rooms[key] = v
			return nil
		}
		if e = tx.Create(&ev).Error; e != nil {
			return e
		}
		if s.OnWrite != nil {
			if e = s.OnWrite(tx, v, ev); e != nil {
				return e
			}
		}
		if testApplyHook != nil {
			if e = testApplyHook(); e != nil {
				return e
			}
		}
		return tx.Model(&p.Snapshot{}).Where("room_key = ?", key).Select("version", "at", "due", "state").Updates(v).Error
	}
	var e error
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		e = update(nil)
	} else {
		e = s.db.WithContext(ctx).Transaction(update)
	}
	return v, duplicate, e
}

// Redis 仅通知客户端所在的进程重新读库。丢消息由定期校准恢复。
const channel = "lg:local:v1:refresh"

func (s *Store) Publish(key string) error {
	if s.cache == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	return s.cache.Publish(ctx, channel, key).Err()
}
func (s *Store) Listen(ctx context.Context, notify func(string)) {
	if s.cache == nil {
		return
	}
	sub := s.cache.Subscribe(ctx, channel)
	defer sub.Close()
	for {
		select {
		case <-ctx.Done():
			return
		case m, ok := <-sub.Channel():
			if !ok {
				return
			}
			notify(m.Payload)
		}
	}
}
