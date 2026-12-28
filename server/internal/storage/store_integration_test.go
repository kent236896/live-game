package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	p "livegame/internal/platform"
	"livegame/internal/wuxing"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	keys := []string{"LG_TEST_MYSQL_ADDR", "LG_TEST_MYSQL_DB", "LG_TEST_MYSQL_USER", "LG_TEST_REDIS_ADDR", "LG_TEST_REDIS_DB"}
	set := 0
	for _, k := range keys {
		if os.Getenv(k) != "" {
			set++
		}
	}
	if set == 0 {
		t.Skip("未设置 LG_TEST_*，跳过存储集成测试")
	}
	if set != len(keys) {
		t.Fatal("LG_TEST_* 必须全部显式设置，禁止回退到开发库或内存")
	}
	dbName := os.Getenv("LG_TEST_MYSQL_DB")
	if strings.EqualFold(dbName, "live-game") {
		t.Fatal("禁止复用开发库 live-game")
	}
	if prod := os.Getenv("MYSQL_DB"); prod != "" && prod == dbName {
		t.Fatal("禁止复用当前开发库")
	}
	n, err := strconv.Atoi(os.Getenv("LG_TEST_REDIS_DB"))
	if err != nil || n < 0 {
		t.Fatal("LG_TEST_REDIS_DB 应为非负整数")
	}
	if os.Getenv("LG_TEST_REDIS_ADDR") == "192.168.0.170:30379" && n == 2 {
		t.Fatal("禁止复用开发 Redis 逻辑库 2")
	}
	if os.Getenv("LG_TEST_MYSQL_ADDR") == "192.168.0.176:30306" && strings.EqualFold(dbName, "live-game") {
		t.Fatal("禁止复用开发库 live-game")
	}
	if addr, db := os.Getenv("REDIS_ADDR"), os.Getenv("REDIS_DB"); addr != "" && db != "" && addr == os.Getenv("LG_TEST_REDIS_ADDR") && db == os.Getenv("LG_TEST_REDIS_DB") {
		t.Fatal("禁止复用当前开发 Redis")
	}
	return Config{
		MySQLAddr:     os.Getenv("LG_TEST_MYSQL_ADDR"),
		MySQLDB:       dbName,
		MySQLUser:     os.Getenv("LG_TEST_MYSQL_USER"),
		MySQLPassword: os.Getenv("LG_TEST_MYSQL_PASSWORD"),
		RedisAddr:     os.Getenv("LG_TEST_REDIS_ADDR"),
		RedisPassword: os.Getenv("LG_TEST_REDIS_PASSWORD"),
		RedisDB:       n,
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}
	return s
}

func roomKey(app, game, room string) string { return app + "/" + game + "/" + room }

func applyOK(t *testing.T, s *Store, key string, version int64, c p.Command, step p.Engine) (p.Snapshot, bool) {
	t.Helper()
	v, dup, err := s.Apply(context.Background(), key, version, c, step)
	if err != nil {
		t.Fatal(err)
	}
	return v, dup
}

func startArena(t *testing.T, s *Store, room string) (string, p.Snapshot) {
	t.Helper()
	key := roomKey("arena", "wuxing", room)
	v, dup := applyOK(t, s, key, 0, p.Command{ID: "start-" + room, Kind: "start", Rounds: 6, Boost: 10}, wuxing.Step)
	if dup || v.Version == 0 {
		t.Fatalf("开擂失败: %+v dup=%v", v, dup)
	}
	return key, v
}

func TestConcurrentDuplicateGift(t *testing.T) {
	s := openTestStore(t)
	room := fmt.Sprintf("gift-%d", time.Now().UnixNano())
	key, started := startArena(t, s, room)
	match := "start-" + room
	applyOK(t, s, key, 0, p.Command{ID: "join-" + room, Kind: "comment", Match: match, Round: 1, UID: "u1", Name: "逐风", Text: "红"}, wuxing.Step)
	applyOK(t, s, key, 0, p.Command{ID: "pick-" + room, Kind: "comment", Match: match, Round: 1, UID: "u1", Name: "逐风", Text: "火"}, wuxing.Step)
	gift := p.Command{ID: "gift-" + room, Kind: "gift", Match: match, Round: 1, UID: "u1", Name: "逐风", Text: "能量电池"}
	var first atomic.Int32
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, dup, err := s.Apply(context.Background(), key, 0, gift, wuxing.Step)
			if err != nil {
				errCh <- err
				return
			}
			if !dup {
				first.Add(1)
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
	if first.Load() != 1 {
		t.Fatalf("同一礼物应只入账一次，实际 %d", first.Load())
	}
	got, err := s.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Energy [2]int
	}
	if err := json.Unmarshal(got.State, &state); err != nil {
		t.Fatal(err)
	}
	if state.Energy[0] != 100 {
		t.Fatalf("重复礼物后能量应为 100，得到 %v，开擂版本 %d 当前 %d", state.Energy, started.Version, got.Version)
	}
	var n int64
	if err := s.db.Model(&p.Event{}).Where("room = ? AND id = ?", key, gift.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("事件表应只有 1 条礼物，得到 %d", n)
	}
}

func TestTransactionRollback(t *testing.T) {
	s := openTestStore(t)
	room := fmt.Sprintf("tx-%d", time.Now().UnixNano())
	key, before := startArena(t, s, room)
	testApplyHook = func() error { return errors.New("injected failure") }
	t.Cleanup(func() { testApplyHook = nil })
	_, _, err := s.Apply(context.Background(), key, 0, p.Command{ID: "join-" + room, Kind: "comment", Match: "start-" + room, Round: 1, UID: "u1", Name: "逐风", Text: "红"}, wuxing.Step)
	if err == nil {
		t.Fatal("期望事务中途失败")
	}
	testApplyHook = nil
	after, err := s.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	if after.Version != before.Version || string(after.State) != string(before.State) {
		t.Fatalf("回滚后快照被改写: before=%d after=%d", before.Version, after.Version)
	}
	var n int64
	if err := s.db.Model(&p.Event{}).Where("room = ? AND id = ?", key, "join-"+room).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("回滚后不应留下事件，得到 %d", n)
	}
}

func TestSameRoomIsolatedByApp(t *testing.T) {
	s := openTestStore(t)
	room := fmt.Sprintf("iso-%d", time.Now().UnixNano())
	arenaKey, _ := startArena(t, s, room)
	voteKey := roomKey("vote", "poll", room)
	vote, dup := applyOK(t, s, voteKey, 0, p.Command{ID: "vote-start-" + room, Kind: "start"}, p.Vote)
	if dup {
		t.Fatal("投票开局不应重复")
	}
	applyOK(t, s, voteKey, 0, p.Command{ID: "vote-a-" + room, Kind: "comment", Match: "vote-start-" + room, Round: 1, UID: "u1", Name: "逐风", Text: "A"}, p.Vote)
	arena, err := s.Get(context.Background(), arenaKey)
	if err != nil {
		t.Fatal(err)
	}
	vote, err = s.Get(context.Background(), voteKey)
	if err != nil {
		t.Fatal(err)
	}
	if arena.Key == vote.Key {
		t.Fatal("两个应用的房间键应不同")
	}
	var poll struct{ A, B int }
	if err := json.Unmarshal(vote.State, &poll); err != nil {
		t.Fatal(err)
	}
	if poll.A != 1 || poll.B != 0 {
		t.Fatalf("投票房状态异常: %+v", poll)
	}
	var arenaState struct{ Phase string }
	if err := json.Unmarshal(arena.State, &arenaState); err != nil {
		t.Fatal(err)
	}
	if arenaState.Phase != "pick" {
		t.Fatalf("擂台房被投票写入污染: %s", arenaState.Phase)
	}
}

func TestRedisTemporarilyUnavailable(t *testing.T) {
	s := openTestStore(t)
	room := fmt.Sprintf("redis-%d", time.Now().UnixNano())
	key, before := startArena(t, s, room)
	live := s.cache
	broken := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	s.cache = broken
	t.Cleanup(func() {
		_ = broken.Close()
		s.cache = live
	})
	if err := s.Publish(key); err == nil {
		t.Fatal("Redis 不可用时 Publish 应失败")
	}
	after, dup := applyOK(t, s, key, 0, p.Command{ID: "join-" + room, Kind: "comment", Match: "start-" + room, Round: 1, UID: "u1", Name: "逐风", Text: "红"}, wuxing.Step)
	if dup || after.Version != before.Version+1 {
		t.Fatalf("Redis 短暂不可用时 MySQL 写入应继续: dup=%v version=%d", dup, after.Version)
	}
	got, err := s.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != after.Version {
		t.Fatal("读库结果与写入不一致")
	}
	_ = broken.Close()
	s.cache = live
	if err := s.Publish(key); err != nil {
		t.Fatalf("Redis 恢复后通知应成功: %v", err)
	}
}

func TestTwoSchedulersSameDueVersion(t *testing.T) {
	a := openTestStore(t)
	b, err := Open(testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	room := fmt.Sprintf("due-%d", time.Now().UnixNano())
	key, started := startArena(t, a, room)
	if started.Due == 0 {
		t.Fatal("开擂后应有到期时间")
	}
	now := time.Now().UnixMilli() - 1
	if err := a.db.Exec("UPDATE lg_rooms SET due = ? WHERE room_key = ?", now, key).Error; err != nil {
		t.Fatal(err)
	}
	due, err := a.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	tick := p.Command{Kind: "tick", ID: fmt.Sprintf("tick-%d", due.Version)}
	var advanced atomic.Int32
	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	for _, s := range []*Store{a, b} {
		wg.Add(1)
		go func(store *Store) {
			defer wg.Done()
			_, dup, err := store.Apply(context.Background(), key, due.Version, tick, wuxing.Step)
			if err != nil {
				errCh <- err
				return
			}
			if !dup {
				advanced.Add(1)
			}
		}(s)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
	if advanced.Load() != 1 {
		t.Fatalf("同一到期版本只应推进一次，实际 %d", advanced.Load())
	}
	got, err := a.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != due.Version+1 {
		t.Fatalf("争用后版本应为 %d，得到 %d", due.Version+1, got.Version)
	}
}

func TestReloadAfterRestart(t *testing.T) {
	cfg := testConfig(t)
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Check(context.Background()); err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Migrate(); err != nil {
		s.Close()
		t.Fatal(err)
	}
	room := fmt.Sprintf("restart-%d", time.Now().UnixNano())
	key, _ := startArena(t, s, room)
	applyOK(t, s, key, 0, p.Command{ID: "join-" + room, Kind: "comment", Match: "start-" + room, Round: 1, UID: "u1", Name: "逐风", Text: "红"}, wuxing.Step)
	before, err := s.Get(context.Background(), key)
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	s.Close()
	again, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	after, err := again.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	if after.Version != before.Version || string(after.State) != string(before.State) || after.Due != before.Due {
		t.Fatalf("重启后对局不一致: before=%d after=%d", before.Version, after.Version)
	}
}
