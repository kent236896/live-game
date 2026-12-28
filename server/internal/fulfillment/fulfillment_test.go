package fulfillment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"gorm.io/gorm/schema"
	"livegame/internal/douyin"
	p "livegame/internal/platform"
	"livegame/internal/wuxing"
)

const battery = "IkkadLfz7O/a5UR45p/OOCCG6ewAWVbsuzR/Z+v1v76CBU+mTG/wPjqdpfg="

type fakeClock struct{ ms atomic.Int64 }

func (c *fakeClock) Now() time.Time          { return time.UnixMilli(c.ms.Load()) }
func (c *fakeClock) Advance(d time.Duration) { c.ms.Add(d.Milliseconds()) }

type call struct {
	App, Room string
	Type      int64
	Item      ackItem
}

type fakePlatform struct {
	mu    sync.Mutex
	calls []call
	fail  func(call) error
}

func (f *fakePlatform) Ack(ctx context.Context, app, room string, typ int64, data string) error {
	var items []ackItem
	if err := json.Unmarshal([]byte(data), &items); err != nil || len(items) != 1 {
		return &UpstreamError{Code: "4001015"}
	}
	c := call{app, room, typ, items[0]}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	fail := f.fail
	f.mu.Unlock()
	if fail != nil {
		return fail(c)
	}
	return nil
}

func (f *fakePlatform) set(fn func(call) error) {
	f.mu.Lock()
	f.fail = fn
	f.mu.Unlock()
}

func (f *fakePlatform) list() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

type env struct {
	t     *testing.T
	repo  *MemoryRepo
	clock *fakeClock
	plat  *fakePlatform
	svc   *Service
	opt   Options
	token string
	sid   string
}

var ctx = context.Background()

func newEnv(t *testing.T) *env {
	c := &fakeClock{}
	c.ms.Store(1_800_000_000_000)
	e := &env{t: t, repo: NewMemoryRepo(), clock: c, plat: &fakePlatform{}, opt: Options{Clock: c}}
	e.restart()
	e.startGame("arena/wuxing/r1")
	e.startGame("other/wuxing/r1")
	e.sid, e.token = e.open("ttA", "room1", "arena/wuxing/r1")
	return e
}

func (e *env) restart() {
	g := EngineGame{Engine: wuxing.Step, Gifts: OfficialGifts, Likes: true}
	svc, err := NewService(e.repo, map[string]Game{"ttA": g, "ttB": g}, e.plat, e.opt)
	if err != nil {
		e.t.Fatal(err)
	}
	e.svc = svc
}

func (e *env) startGame(key string) {
	r, err := wuxing.Step(nil, p.Command{ID: "m1", Kind: "start", Rounds: 6, Boost: 10}, 0)
	if err != nil {
		e.t.Fatal(err)
	}
	e.repo.PutGame(p.Snapshot{Key: key, Version: 1, At: e.clock.ms.Load(), State: r.State})
}

func (e *env) open(app, room, key string) (string, string) {
	id, tok, err := e.svc.OpenSession(ctx, douyin.Session{AppID: app, RoomID: room, Active: true}, key)
	if err != nil {
		e.t.Fatal(err)
	}
	return id, tok
}

func gift(id string, n int64) douyin.Event {
	return douyin.Event{AppID: "ttA", RoomID: "room1", MsgType: douyin.MsgGift, MsgID: id, SecOpenID: "user/1",
		Nickname: "观众甲", SecGiftID: battery, GiftNum: n, GiftValue: 100 * n, Timestamp: 1649068964}
}

func comment(id, text string) douyin.Event {
	return douyin.Event{AppID: "ttA", RoomID: "room1", MsgType: douyin.MsgComment, MsgID: id, SecOpenID: "user/1",
		Nickname: "观众甲", Content: text, Timestamp: 1649068964}
}

func bid(ev douyin.Event) string { return BusinessID(ev.AppID, ev.RoomID, ev.MsgType, ev.MsgID) }

func (e *env) ingest(ev douyin.Event) bool {
	e.t.Helper()
	dup, err := e.svc.Ingest(ctx, ev)
	if err != nil {
		e.t.Fatal(err)
	}
	return dup
}

func (e *env) join() { e.ingest(comment("join", "红")) }

func (e *env) score() float64 {
	var st struct {
		Players []struct{ Score float64 } `json:"players"`
	}
	_ = json.Unmarshal(e.repo.GameState("arena/wuxing/r1").State, &st)
	if len(st.Players) == 0 {
		return 0
	}
	return st.Players[0].Score
}

func (e *env) connect() *Conn {
	c, err := e.svc.Connect(ctx, e.token)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) poll(c *Conn) []Frame {
	e.t.Helper()
	f, err := e.svc.Poll(ctx, c)
	if err != nil {
		e.t.Fatal(err)
	}
	return f
}

func (e *env) ack(c *Conn, id, stage string) ReceiptResult {
	e.t.Helper()
	r, err := e.svc.Ack(ctx, c, Receipt{BusinessID: id, Stage: stage, ClientTime: 1705989099973})
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

func (e *env) status(id string) Status {
	e.t.Helper()
	s, err := e.svc.Status(ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) report() int {
	e.t.Helper()
	n, err := e.svc.ReportDue(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) reviews() []Review {
	r, err := e.svc.OpenReviews(ctx, 100)
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

func TestStagesAndQuantity(t *testing.T) {
	e := newEnv(t)
	e.join()
	before := e.score()
	g := gift("g1", 3)
	e.ingest(g)
	if got := e.score() - before; got != 60 {
		t.Fatalf("应按数量入账，实际 %v", got)
	}
	id := bid(g)
	st := e.status(id)
	if !st.PlatformReceived || st.Business != BizApplied || st.ClientReceived || st.VisualProcessed || st.Fulfilled {
		t.Fatalf("入账后状态异常 %+v", st)
	}
	if e.report() != 0 || len(e.plat.list()) != 0 {
		t.Fatal("没有客户端回执时不应上报")
	}
	c := e.connect()
	frames := e.poll(c)
	if len(frames) != 2 || frames[1].BusinessID != id || frames[1].Event.GiftNum != 3 || frames[1].Event.GiftValue != 300 || frames[1].Event.SecGiftID != battery {
		t.Fatal("投递帧未保留原始礼物字段")
	}
	e.ack(c, id, StageReceived)
	if e.report() != 1 {
		t.Fatal("接收回执后应上报 ack_type=1")
	}
	st = e.status(id)
	if !st.ClientReceived || st.VisualProcessed || st.UpstreamReceived != ReportSucceeded || st.Fulfilled {
		t.Fatalf("接收后状态异常 %+v", st)
	}
	e.ack(c, id, StageProcessed)
	st = e.status(id)
	if !st.VisualProcessed || st.Fulfilled {
		t.Fatalf("视觉完成不等于上游履约 %+v", st)
	}
	if e.report() != 1 || !e.status(id).Fulfilled {
		t.Fatal("两次上报成功后才算履约完成")
	}
	calls := e.plat.list()
	if calls[0].Type != 1 || calls[1].Type != 2 || calls[1].Item.MsgID != "g1" || calls[1].Item.MsgType != douyin.MsgGift ||
		calls[1].Item.ClientTime != 1705989099973 || calls[0].App != "ttA" || calls[0].Room != "room1" {
		t.Fatalf("上报内容异常 %+v", calls)
	}
}

func TestDuplicateAndCombo(t *testing.T) {
	e := newEnv(t)
	e.join()
	before := e.score()
	g := gift("g1", 1)
	var wg sync.WaitGroup
	var dups atomic.Int32
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ev := g
			ev.BodyHash = string(rune('a' + i)) // 重推时批次可能不同
			dup, err := e.svc.Ingest(ctx, ev)
			if err != nil {
				t.Error(err)
			}
			if dup {
				dups.Add(1)
			}
		}()
	}
	wg.Wait()
	if dups.Load() != 7 || e.score()-before != 20 {
		t.Fatal("重复礼物只能入账一次")
	}
	changed := g
	changed.GiftNum = 2
	if _, err := e.svc.Ingest(ctx, changed); !errors.Is(err, douyin.ErrConflict) {
		t.Fatal("同 ID 不同内容应冲突")
	}
	e.ingest(gift("g2", 1))
	if e.score()-before != 40 {
		t.Fatal("连击中的每条消息应各自入账")
	}
	c := e.connect()
	e.poll(c)
	id := bid(g)
	e.ack(c, id, StageReceived)
	r, err := e.svc.Ack(ctx, c, Receipt{BusinessID: id, Stage: StageReceived, ClientTime: 42})
	if err != nil || !r.Duplicate {
		t.Fatal("重复回执应幂等")
	}
	e.ack(c, id, StageProcessed)
	if !e.ack(c, id, StageProcessed).Duplicate || !e.ack(c, id, StageReceived).Duplicate {
		t.Fatal("重复回执应幂等")
	}
	e.report()
	e.report()
	e.report()
	calls := e.plat.list()
	if len(calls) != 2 || calls[0].Item.ClientTime != 1705989099973 {
		t.Fatal("重复回执不应重复上报或改写时间")
	}
	if !e.ingest(g) || e.score()-before != 40 {
		t.Fatal("已生效礼物不得二次加分")
	}
}

func TestTransactionRollback(t *testing.T) {
	for _, op := range []string{"game", "event", "session", "delivery", "report", "commit"} {
		t.Run(op, func(t *testing.T) {
			e := newEnv(t)
			e.join()
			before := e.score()
			g := gift("g1", 2)
			e.repo.SetFault(func(o string) error {
				if o == op {
					return errors.New("注入故障")
				}
				return nil
			})
			if _, err := e.svc.Ingest(ctx, g); !errors.Is(err, douyin.ErrStore) {
				t.Fatalf("应返回存储错误: %v", err)
			}
			e.repo.SetFault(nil)
			if e.score() != before {
				t.Fatal("回滚后不应加分")
			}
			if _, err := e.svc.Status(ctx, bid(g)); !errors.Is(err, ErrNotFound) {
				t.Fatal("回滚后不应留下记录")
			}
			if len(e.repo.state.deliveries) != 1 || len(e.repo.state.reports) != 2 {
				t.Fatal("回滚不完整")
			}
			if e.ingest(g) || e.score()-before != 40 {
				t.Fatal("重试应正常入账")
			}
		})
	}
}

func TestLossAndReconnect(t *testing.T) {
	e := newEnv(t)
	e.join()
	g := gift("g1", 1)
	e.ingest(g)
	id := bid(g)
	c := e.connect()
	if len(e.poll(c)) != 2 {
		t.Fatal("应投递两条")
	}
	if len(e.poll(c)) != 0 {
		t.Fatal("超时前不应重发")
	}
	e.clock.Advance(3 * time.Second)
	if f := e.poll(c); len(f) != 2 || f[1].Attempt != 2 {
		t.Fatal("丢包后应重发")
	}
	e.clock.Advance(3 * time.Second)
	if len(e.poll(c)) != 0 {
		t.Fatal("重发应退避")
	}
	e.ack(c, id, StageReceived)
	score := e.score()
	c2 := e.connect()
	if _, err := e.svc.Ack(ctx, c, Receipt{BusinessID: id, Stage: StageProcessed, ClientTime: 1}); !errors.Is(err, ErrStaleConnection) {
		t.Fatal("旧连接不应确认")
	}
	f := e.poll(c2)
	if len(f) != 2 || !f[1].Received {
		t.Fatal("重连应立即补发未完成事件")
	}
	e.ack(c2, id, StageProcessed)
	f = e.poll(e.connect())
	if len(f) != 1 || f[0].BusinessID == id {
		t.Fatal("已完成事件不应补发")
	}
	if e.score() != score {
		t.Fatal("补发不应再次加分")
	}
}

func TestReplayPagination(t *testing.T) {
	e := newEnv(t)
	e.opt.BatchSize = 2
	e.restart()
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		e.ingest(comment(id, "你好"))
	}
	c := e.connect()
	var seqs []int64
	for range 3 {
		for _, f := range e.poll(c) {
			seqs = append(seqs, f.Seq)
		}
	}
	if len(seqs) != 5 || seqs[4] != 5 {
		t.Fatalf("补发不完整 %v", seqs)
	}
}

func TestOutOfOrder(t *testing.T) {
	e := newEnv(t)
	e.join()
	late, early := gift("g2", 1), gift("g1", 1)
	late.Timestamp, early.Timestamp = 200, 100
	e.ingest(late)
	e.ingest(early)
	c := e.connect()
	if _, err := e.svc.Ack(ctx, c, Receipt{BusinessID: bid(late), Stage: StageReceived, ClientTime: 1}); !errors.Is(err, ErrReceipt) {
		t.Fatal("未投递的事件不能确认")
	}
	f := e.poll(c)
	if f[1].BusinessID != bid(late) || f[2].BusinessID != bid(early) {
		t.Fatal("应按服务端到达顺序投递")
	}
	id := bid(early)
	if _, err := e.svc.Ack(ctx, c, Receipt{BusinessID: id, Stage: StageProcessed, ClientTime: 1}); !errors.Is(err, ErrReceiptOrder) {
		t.Fatal("处理回执先到应拒绝")
	}
	e.ack(c, id, StageReceived)
	e.ack(c, id, StageProcessed)
	if e.status(id).UpstreamProcessed != ReportWaiting {
		t.Fatal("第二次上报应等待第一次成功")
	}
	e.report()
	e.report()
	calls := e.plat.list()
	if len(calls) != 2 || calls[0].Type != 1 || calls[1].Type != 2 {
		t.Fatal("上报顺序异常")
	}
}

func TestSessionIsolation(t *testing.T) {
	e := newEnv(t)
	e.join()
	g := gift("g1", 1)
	e.ingest(g)
	id := bid(g)
	old := e.connect()
	e.poll(old)

	_, otherTok := e.open("ttB", "room1", "other/wuxing/r1")
	other, err := e.svc.Connect(ctx, otherTok)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.poll(other)) != 0 {
		t.Fatal("其他应用不应收到事件")
	}
	if _, err := e.svc.Ack(ctx, other, Receipt{BusinessID: id, Stage: StageReceived, ClientTime: 1}); !errors.Is(err, ErrNotFound) {
		t.Fatal("其他应用不应确认")
	}

	oldTok := e.token
	_, e.token = e.open("ttA", "room1", "arena/wuxing/r1")
	if _, err := e.svc.Ack(ctx, old, Receipt{BusinessID: id, Stage: StageReceived, ClientTime: 1}); !errors.Is(err, ErrSession) {
		t.Fatal("旧会话不应确认")
	}
	if _, err := e.svc.Connect(ctx, oldTok); !errors.Is(err, ErrSession) {
		t.Fatal("旧会话凭据应失效")
	}
	score := e.score()
	if !e.ingest(g) || e.score() != score {
		t.Fatal("跨会话重推不应再次加分")
	}
	g2 := gift("g2", 1)
	e.ingest(g2)
	cur := e.connect()
	f := e.poll(cur)
	if len(f) != 1 || f[0].BusinessID != bid(g2) {
		t.Fatal("新会话只接收自己的事件")
	}
	if _, err := e.svc.Ack(ctx, cur, Receipt{BusinessID: id, Stage: StageReceived, ClientTime: 1}); !errors.Is(err, ErrNotFound) {
		t.Fatal("新会话不应确认旧会话事件")
	}
	if rv := e.reviews(); len(rv) != 2 || rv[0].Category != FailSessionEnded {
		t.Fatal("旧会话未完成事件应进入人工核对")
	}
}

func TestReportFailureBackoffAndReview(t *testing.T) {
	e := newEnv(t)
	e.opt.ReportMaxTries = 3
	e.restart()
	e.join()
	id := bid(comment("join", "红"))
	c := e.connect()
	e.poll(c)
	e.ack(c, id, StageReceived)
	e.plat.set(func(call) error { return &UpstreamError{Code: "503"} })
	e.report()
	e.report()
	if len(e.plat.list()) != 1 {
		t.Fatal("退避期内不应重试")
	}
	e.clock.Advance(time.Second)
	e.report()
	e.clock.Advance(time.Second)
	e.report()
	if len(e.plat.list()) != 2 {
		t.Fatal("退避应递增")
	}
	e.clock.Advance(time.Second)
	e.report()
	st := e.status(id)
	rv := e.reviews()
	if st.UpstreamReceived != ReportReview || len(rv) != 1 || rv[0].Category != FailTransient {
		t.Fatalf("超过次数应转人工 %+v", st)
	}
	if err := e.svc.ResolveReview(ctx, rv[0].ID, "success", "ops", ""); err == nil {
		t.Fatal("人工核对不能标记成功")
	}
	e.plat.set(nil)
	if err := e.svc.ResolveReview(ctx, rv[0].ID, ResolveRetry, "ops", "重试"); err != nil {
		t.Fatal(err)
	}
	if e.report() != 1 || len(e.reviews()) != 0 {
		t.Fatal("人工重试后应重新上报")
	}
}

func TestClassify(t *testing.T) {
	cases := map[error]string{
		context.DeadlineExceeded:        FailTimeout,
		&UpstreamError{Code: "4001015"}: FailPermanent,
		&UpstreamError{Code: "1"}:       FailUpstream,
		&UpstreamError{Code: "401"}:     FailAuth,
		&UpstreamError{Code: "502"}:     FailTransient,
		errors.New("x"):                 FailUnknown,
	}
	for err, want := range cases {
		if got, _ := Classify(err); got != want {
			t.Fatalf("%v => %s", err, got)
		}
	}
}

func TestReportTimeoutAndPermanent(t *testing.T) {
	e := newEnv(t)
	e.opt.ReportTimeout = 20 * time.Millisecond
	e.restart()
	e.join()
	id := bid(comment("join", "红"))
	c := e.connect()
	e.poll(c)
	e.ack(c, id, StageReceived)
	block := make(chan struct{})
	defer close(block)
	e.plat.set(func(call) error { <-block; return nil })
	e.report()
	r := e.repo.state.reports[reportID(id, 1)]
	if r.State != ReportPending || r.LastFail != FailTimeout {
		t.Fatalf("超时应重试 %+v", r)
	}
	e.plat.set(func(call) error { return &UpstreamError{Code: "4001015"} })
	e.clock.Advance(time.Second)
	e.report()
	if e.status(id).UpstreamReceived != ReportReview {
		t.Fatal("参数错误应直接转人工")
	}
}

func TestCrashRecovery(t *testing.T) {
	e := newEnv(t)
	e.join()
	id := bid(comment("join", "红"))
	c := e.connect()
	e.poll(c)
	e.repo.SetFault(func(op string) error {
		if op == "report" {
			return errors.New("崩溃")
		}
		return nil
	})
	if _, err := e.svc.Ack(ctx, c, Receipt{BusinessID: id, Stage: StageReceived, ClientTime: 1}); err == nil {
		t.Fatal("应失败")
	}
	e.repo.SetFault(nil)
	if e.status(id).ClientReceived {
		t.Fatal("回执与上报放行应同事务")
	}
	e.ack(c, id, StageReceived)

	// 上游已成功但本地落库前崩溃。
	e.plat.set(func(call) error {
		e.repo.SetFault(func(string) error { return errors.New("崩溃") })
		return nil
	})
	if _, err := e.svc.ReportDue(ctx); err == nil {
		t.Fatal("应失败")
	}
	e.repo.SetFault(nil)
	e.plat.set(nil)
	e.restart()
	if e.report() != 0 {
		t.Fatal("租约期内不应重复领取")
	}
	e.clock.Advance(20 * time.Second)
	if e.report() != 1 || e.status(id).UpstreamReceived != ReportSucceeded {
		t.Fatal("租约过期后应恢复上报")
	}
}

func TestStaleLeaseCannotOverwrite(t *testing.T) {
	e := newEnv(t)
	e.join()
	id := bid(comment("join", "红"))
	c := e.connect()
	e.poll(c)
	e.ack(c, id, StageReceived)
	var first atomic.Bool
	e.plat.set(func(call) error {
		if !first.CompareAndSwap(false, true) {
			return nil
		}
		e.clock.Advance(20 * time.Second)
		if n, err := e.svc.ReportDue(ctx); err != nil || n != 1 {
			t.Error("接管失败")
		}
		return &UpstreamError{Code: "4001015"}
	})
	e.report()
	if e.status(id).UpstreamReceived != ReportSucceeded {
		t.Fatal("旧租约不应覆盖新结果")
	}
}

func TestDeliveryDeadlineAndLateReceipt(t *testing.T) {
	e := newEnv(t)
	e.join()
	id := bid(comment("join", "红"))
	c := e.connect()
	e.poll(c)
	e.clock.Advance(5 * time.Minute)
	if n, err := e.svc.SweepDeliveries(ctx); err != nil || n != 1 {
		t.Fatal("超期应转人工")
	}
	if rv := e.reviews(); len(rv) != 1 || rv[0].Category != FailDelivery {
		t.Fatal("缺少投递核对记录")
	}
	if e.report() != 0 {
		t.Fatal("超时不应伪造上报")
	}
	e.ack(c, id, StageReceived)
	e.ack(c, id, StageProcessed)
	if len(e.reviews()) != 0 {
		t.Fatal("迟到的真实回执应关闭核对")
	}
}

func TestRejectedGiftAndUnsupported(t *testing.T) {
	e := newEnv(t)
	g := gift("g1", 1) // 未入伍
	e.ingest(g)
	id := bid(g)
	st := e.status(id)
	if st.Business != BizRejected || st.UpstreamReceived != ReportReview {
		t.Fatalf("无法入账的礼物应转人工 %+v", st)
	}
	if len(e.poll(e.connect())) != 0 {
		t.Fatal("未入账礼物不应投递")
	}
	rv := e.reviews()
	if len(rv) != 1 || rv[0].Category != FailBusiness {
		t.Fatal("缺少业务核对记录")
	}
	if err := e.svc.ResolveReview(ctx, rv[0].ID, ResolveRetry, "ops", ""); err == nil {
		t.Fatal("没有客户端回执不能重试上报")
	}
	if err := e.svc.ResolveReview(ctx, rv[0].ID, ResolveClose, "ops", "已核对"); err != nil {
		t.Fatal(err)
	}
	if st := e.status(id); st.Fulfilled || st.UpstreamReceived != ReportClosed {
		t.Fatal("关闭核对不等于履约成功")
	}
	fan := comment("f1", "")
	fan.MsgType = douyin.MsgFansclub
	if _, err := e.svc.Ingest(ctx, fan); !errors.Is(err, douyin.ErrDisabled) {
		t.Fatal("缺少履约依据的类型应关闭")
	}
	off, _ := NewService(e.repo, e.svc.games, nil, e.opt)
	if _, err := off.ReportDue(ctx); !errors.Is(err, ErrReporterDisabled) {
		t.Fatal("未配置上报器应保持关闭")
	}
}

func TestCallbackInbox(t *testing.T) {
	e := newEnv(t)
	sessions := douyin.NewMemorySessions()
	app := douyin.AppConfig{AppID: "ttA", PushSecret: "s", Caps: douyin.Capabilities{Comment: true}}
	sessions.Bind(douyin.Session{AppID: "ttA", RoomID: "room1", Active: true})
	reg, err := douyin.NewRegistry([]douyin.AppConfig{app}, sessions, e.svc)
	if err != nil {
		t.Fatal(err)
	}
	sample := douyin.Sample{AppID: "ttA", RoomID: "room1", MsgType: douyin.MsgComment, Nonce: "n", Stamp: "1", Secret: "s",
		Body: `[{"msg_id":"c1","sec_openid":"u","content":"红","nickname":"甲","timestamp":1}]`}
	send := func() int {
		req := httptest.NewRequest(http.MethodPost, "/douyin/apps/ttA/live_data", strings.NewReader(sample.Body))
		req.Header = sample.Header()
		w := httptest.NewRecorder()
		reg.Handler().ServeHTTP(w, req)
		return w.Code
	}
	e.repo.SetFault(func(string) error { return errors.New("down") })
	if code := send(); code != 503 {
		t.Fatalf("存储失败应 503，实际 %d", code)
	}
	e.repo.SetFault(nil)
	if code := send(); code != 200 {
		t.Fatalf("应成功，实际 %d", code)
	}
	if _, ok := e.svc.Get("ttA", "room1", "c1"); !ok {
		t.Fatal("应能查到事件")
	}
}

func TestStream(t *testing.T) {
	e := newEnv(t)
	e.join()
	srv := httptest.NewServer(e.svc.Stream(nil, 10*time.Millisecond))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	if _, resp, err := websocket.DefaultDialer.Dial(url, nil); err == nil || resp.StatusCode != 401 {
		t.Fatal("缺少凭据应拒绝")
	}
	ws, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": {"Bearer " + e.token}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	var f Frame
	if err := ws.ReadJSON(&f); err != nil || f.Type != "event" {
		t.Fatal("应收到逐事件帧")
	}
	for _, stage := range []string{StageReceived, StageProcessed} {
		_ = ws.WriteJSON(clientMsg{Type: "receipt", Receipt: Receipt{BusinessID: f.BusinessID, Stage: stage, ClientTime: 1}})
		var out serverMsg
		if err := ws.ReadJSON(&out); err != nil || out.Error != "" || out.Stage != stage {
			t.Fatalf("回执失败 %+v", out)
		}
	}
	if !e.status(f.BusinessID).VisualProcessed {
		t.Fatal("回执未落库")
	}
}

func TestMigrationMatchesModels(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/0001_fulfillment_outbox.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	for _, m := range []any{&Room{}, &Session{}, &Event{}, &Delivery{}, &Report{}, &Review{}} {
		s, err := schema.Parse(m, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		start := strings.Index(sql, "CREATE TABLE "+s.Table+" (")
		if start < 0 {
			t.Fatalf("缺少表 %s", s.Table)
		}
		body := sql[start:]
		body = body[:strings.Index(body, ";")]
		for _, f := range s.Fields {
			if !strings.Contains(body, "\n  "+f.DBName+" ") {
				t.Fatalf("%s 缺少列 %s", s.Table, f.DBName)
			}
			if f.AutoCreateTime != 0 || f.AutoUpdateTime != 0 {
				t.Fatalf("%s.%s 不应自动填充时间", s.Table, f.DBName)
			}
		}
	}
}
