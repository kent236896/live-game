package fulfillment

import (
	"database/sql"
	"os"
	"strconv"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"livegame/internal/douyin"
	p "livegame/internal/platform"
	"livegame/internal/storage"
	"livegame/internal/wuxing"
)

func TestMySQLStatementsBuild(t *testing.T) {
	conn, err := sql.Open("mysql", "u@tcp(127.0.0.1:1)/x")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: conn, SkipInitializeWithVersion: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	capture := func(d *gorm.DB) { seen = append(seen, d.Statement.SQL.String()) }
	_ = db.Callback().Create().After("gorm:create").Register("t", capture)
	_ = db.Callback().Query().After("gorm:query").Register("t", capture)
	tx := &sqlTx{db}
	_ = tx.SaveReport(Report{ID: "x"})
	_, _, _ = tx.Room("x")
	_, _ = tx.OpenDeliveries("s", 0, 10, 5)
	_, _ = tx.DueReports(10, 5)
	all := strings.Join(seen, "\n")
	for _, want := range []string{"ON DUPLICATE KEY UPDATE", "FOR UPDATE", "next_at <= ?", "lease_until <= ?"} {
		if !strings.Contains(all, want) {
			t.Fatalf("缺少 %s", want)
		}
	}
}

// 仅在独立测试库已人工执行迁移后运行，本测试不执行 DDL。
func TestMySQLOutbox(t *testing.T) {
	addr, name, user := os.Getenv("LG_TEST_MYSQL_ADDR"), os.Getenv("LG_TEST_MYSQL_DB"), os.Getenv("LG_TEST_MYSQL_USER")
	raddr, rdb := os.Getenv("LG_TEST_REDIS_ADDR"), os.Getenv("LG_TEST_REDIS_DB")
	if addr == "" || name == "" || user == "" || raddr == "" || rdb == "" {
		t.Skip("未设置 LG_TEST_*")
	}
	if strings.EqualFold(name, "live-game") || name == os.Getenv("MYSQL_DB") {
		t.Fatal("禁止复用开发库")
	}
	n, err := strconv.Atoi(rdb)
	if err != nil || (raddr == "192.168.0.170:30379" && n == 2) {
		t.Fatal("LG_TEST_REDIS 无效")
	}
	st, err := storage.Open(storage.Config{MySQLAddr: addr, MySQLDB: name, MySQLUser: user, MySQLPassword: os.Getenv("LG_TEST_MYSQL_PASSWORD"),
		RedisAddr: raddr, RedisPassword: os.Getenv("LG_TEST_REDIS_PASSWORD"), RedisDB: n})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	repo, err := NewMySQLRepo(st)
	if err != nil {
		t.Fatal(err)
	}
	if !repo.db.Migrator().HasTable(&Event{}) {
		t.Skip("测试库未执行 0001_fulfillment_outbox")
	}
	app := "tt" + randomID(6)
	key := app + "/wuxing/r"
	if _, _, err := st.Apply(ctx, key, 0, p.Command{ID: "m1", Kind: "start", Rounds: 6, Boost: 10}, wuxing.Step); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(repo, map[string]Game{app: EngineGame{Engine: wuxing.Step, Gifts: OfficialGifts, Likes: true}}, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sid, tok, err := svc.OpenSession(ctx, douyin.Session{AppID: app, RoomID: "room1", Active: true}, key)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.CloseSession(ctx, app, "room1", sid)
	j, g := comment("j", "红"), gift("g", 2)
	j.AppID, g.AppID = app, app
	for _, ev := range []douyin.Event{j, g} {
		if dup, err := svc.Ingest(ctx, ev); err != nil || dup {
			t.Fatalf("入账失败 %v", err)
		}
	}
	if dup, err := svc.Ingest(ctx, g); err != nil || !dup {
		t.Fatalf("重复事件处理异常 %v", err)
	}
	c, err := svc.Connect(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := svc.Poll(ctx, c)
	if err != nil || len(frames) != 2 {
		t.Fatalf("投递异常 %v", err)
	}
	for _, stage := range []string{StageReceived, StageProcessed} {
		if _, err := svc.Ack(ctx, c, Receipt{BusinessID: bid(g), Stage: stage, ClientTime: 1}); err != nil {
			t.Fatal(err)
		}
	}
	s, err := svc.Status(ctx, bid(g))
	if err != nil || s.Business != BizApplied || !s.VisualProcessed || s.UpstreamReceived != ReportPending {
		t.Fatalf("状态异常 %+v %v", s, err)
	}
}
