package admin

import (
	"bytes"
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

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm/schema"
	"livegame/internal/douyin"
	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
	"livegame/internal/storage"
	"livegame/internal/wuxing"
)

var bg = context.Background()

type fixture struct {
	t     *testing.T
	svc   *Service
	h     http.Handler
	repo  *MemoryRepo
	store *storage.Store
	pw    string
	now   atomic.Int64
}

type client struct {
	f      *fixture
	cookie *http.Cookie
	csrf   string
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{t: t, repo: NewMemoryRepo(), store: storage.Memory(), pw: randomHex(12)}
	f.now.Store(1_800_000_000_000)
	hash, _ := bcrypt.GenerateFromPassword([]byte(f.pw), bcrypt.MinCost)
	cat, err := NewCatalog(p.Registry{"wuxing": wuxing.Step, "poll": p.Vote}, DefaultSpecs()...)
	if err != nil {
		t.Fatal(err)
	}
	users := []User{
		{Name: "root", PasswordHash: string(hash), Owner: true},
		{Name: "ed", PasswordHash: string(hash), Apps: map[string]string{"alpha": RoleEditor}},
		{Name: "vw", PasswordHash: string(hash), Apps: map[string]string{"alpha": RoleViewer}},
	}
	f.svc, err = New(Options{Repo: f.repo, Catalog: cat, Users: users, Rooms: f.store,
		SecretPresent: func(ref string) bool { return ref == "env:LG_SECRET_ALPHA" },
		Now:           func() time.Time { return time.UnixMilli(f.now.Load()) },
		Origins:       []string{"http://127.0.0.1:5174"}})
	if err != nil {
		t.Fatal(err)
	}
	f.h = f.svc.Routes()
	return f
}

func (f *fixture) login(name string) *client {
	c := &client{f: f}
	w := c.raw("POST", "/login", map[string]string{"name": name, "password": f.pw})
	if w.Code != 200 {
		f.t.Fatalf("登录失败 %d", w.Code)
	}
	c.cookie = w.Result().Cookies()[0]
	var m struct{ CSRF string }
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	c.csrf = m.CSRF
	return c
}

func (c *client) raw(method, path string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	r := httptest.NewRequest(method, "/admin/api"+path, &buf)
	r.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		r.AddCookie(c.cookie)
		r.Header.Set("X-CSRF-Token", c.csrf)
	}
	w := httptest.NewRecorder()
	c.f.h.ServeHTTP(w, r)
	return w
}

func (c *client) do(method, path string, body any, want int, out any) {
	c.f.t.Helper()
	w := c.raw(method, path, body)
	if w.Code != want {
		c.f.t.Fatalf("%s %s => %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.f.t.Fatal(err)
		}
	}
}

func (c *client) create(alias, official, game string) AppView {
	var v AppView
	c.do("POST", "/apps", AppInput{Alias: alias, OfficialAppID: official, Game: game, Enabled: true}, 200, &v)
	return v
}

func (c *client) config(app string) ConfigView {
	var v ConfigView
	c.do("GET", "/apps/"+app+"/config", nil, 200, &v)
	return v
}

func (c *client) publish(app string, cfg Config) int64 {
	cur := c.config(app)
	c.do("PUT", "/apps/"+app+"/config/draft", map[string]any{"revision": cur.Draft.Revision, "config": cfg}, 200, nil)
	cur = c.config(app)
	var out struct{ Version int64 }
	c.do("POST", "/apps/"+app+"/config/publish", PublishInput{DraftRevision: cur.Draft.Revision, Expected: cur.Published}, 200, &out)
	return out.Version
}

func TestAuthAndAuthorization(t *testing.T) {
	f := newFixture(t)
	anon := &client{f: f}
	anon.do("GET", "/apps", nil, 401, nil)
	anon.do("POST", "/login", map[string]string{"name": "root", "password": "wrong"}, 401, nil)

	root := f.login("root")
	if !root.cookie.HttpOnly || root.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("会话 Cookie 属性异常")
	}
	alpha := root.create("alpha", "ttA", "wuxing")
	root.create("beta", "ttB", "wuxing")

	ed, vw := f.login("ed"), f.login("vw")
	var list struct{ Items []AppView }
	ed.do("GET", "/apps", nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].Alias != "alpha" {
		t.Fatal("只能看到授权应用")
	}
	for _, path := range []string{"/rooms", "/rooms/r1", "/config", "/reviews", "/audits"} {
		ed.do("GET", "/apps/beta"+path, nil, 403, nil)
	}
	ed.do("POST", "/apps", AppInput{Alias: "gamma", Game: "poll"}, 403, nil)
	ed.do("PUT", "/apps/beta", AppInput{Revision: 1}, 403, nil)
	ed.do("PUT", "/apps/alpha", AppInput{OfficialAppID: "ttX", Enabled: true, Revision: alpha.Revision}, 403, nil)
	ref := "env:LG_SECRET_ALPHA"
	ed.do("PUT", "/apps/alpha", AppInput{OfficialAppID: "ttA", Enabled: true, SecretRef: &ref, Revision: alpha.Revision}, 403, nil)
	secret := "app-secret-alpha"
	ed.do("PUT", "/apps/alpha", AppInput{OfficialAppID: "ttA", Enabled: true, AppSecret: &secret, Revision: alpha.Revision}, 403, nil)
	ed.do("PUT", "/apps/alpha", AppInput{OfficialAppID: "ttA", Enabled: false, Revision: alpha.Revision}, 200, nil)

	cfg := vw.config("alpha")
	vw.do("PUT", "/apps/alpha/config/draft", map[string]any{"revision": cfg.Draft.Revision, "config": cfg.Draft.Config}, 403, nil)
	vw.do("POST", "/apps/alpha/config/publish", PublishInput{DraftRevision: cfg.Draft.Revision}, 403, nil)
	vw.do("POST", "/apps/alpha/config/rollback", RollbackInput{Version: 1}, 403, nil)
	vw.do("POST", "/apps/alpha/reviews/x/resolve", ResolveInput{Action: "close"}, 403, nil)

	forged := &client{f: f, cookie: root.cookie, csrf: "bad"}
	forged.do("POST", "/apps", AppInput{Alias: "delta", Game: "poll"}, 403, nil)

	audits, _ := f.svc.ListAudits(bg, "beta")
	if len(audits) == 0 || audits[0].Outcome != "denied" || audits[0].Actor != "ed" {
		t.Fatal("越权访问应记录审计")
	}

	root.do("POST", "/logout", nil, 200, nil)
	root.do("GET", "/apps", nil, 401, nil)
	f.now.Add((9 * time.Hour).Milliseconds())
	ed.do("GET", "/apps", nil, 401, nil)
}

func TestLoginThrottle(t *testing.T) {
	f := newFixture(t)
	anon := &client{f: f}
	for range 5 {
		anon.do("POST", "/login", map[string]string{"name": "root", "password": "x"}, 401, nil)
	}
	anon.do("POST", "/login", map[string]string{"name": "root", "password": f.pw}, 429, nil)
}

func TestNameCollisions(t *testing.T) {
	f := newFixture(t)
	root := f.login("root")
	root.create("alpha", "ttA", "wuxing")
	root.do("POST", "/apps", AppInput{Alias: "alpha", Game: "poll"}, 409, nil)
	root.do("POST", "/apps", AppInput{Alias: "beta", OfficialAppID: "ttA", Game: "poll"}, 409, nil)
	beta := root.create("beta", "", "poll")
	root.create("gamma", "", "poll")
	root.do("PUT", "/apps/beta", AppInput{OfficialAppID: "ttA", Revision: beta.Revision}, 409, nil)
	root.do("POST", "/apps", AppInput{Alias: "Alpha", Game: "poll"}, 400, nil)
	root.do("POST", "/apps", AppInput{Alias: "delta", Game: "custom"}, 400, nil)
	root.do("POST", "/apps", map[string]any{"alias": "delta", "game": "poll", "script": "alert(1)"}, 400, nil)

	cfg := root.config("alpha")
	c := cfg.Draft.Config
	c.Gifts = []GiftMapping{{"g/1=", "仙女棒"}, {"g/1=", "甜甜圈"}}
	root.do("PUT", "/apps/alpha/config/draft", map[string]any{"revision": cfg.Draft.Revision, "config": c}, 409, nil)

	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if root.raw("POST", "/apps", AppInput{Alias: "race", Game: "poll"}).Code == 200 {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatal("并发创建同名应用只能成功一次")
	}
}

func TestSecretStatusOnly(t *testing.T) {
	f := newFixture(t)
	root := f.login("root")
	appSecret, pushSecret := "app-secret-alpha", "push-secret-alpha"
	w := root.raw("POST", "/apps", AppInput{Alias: "alpha", OfficialAppID: "ttA", AppSecret: &appSecret, PushSecret: &pushSecret, Enabled: true})
	if w.Code != 200 || strings.Contains(w.Body.String(), appSecret) || strings.Contains(w.Body.String(), pushSecret) ||
		!strings.Contains(w.Body.String(), `"secret_status":"configured"`) || !strings.Contains(w.Body.String(), `"game":"wuxing"`) {
		t.Fatal("只应返回密钥配置状态，且默认五行擂台")
	}
	var v AppView
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	keep := ""
	root.do("PUT", "/apps/alpha", AppInput{OfficialAppID: "ttA", Enabled: true, AppSecret: &keep, Revision: v.Revision}, 200, &v)
	if v.SecretStatus != "configured" {
		t.Fatal("留空应保持已保存密钥")
	}
	listed := root.raw("GET", "/apps", nil)
	if strings.Contains(listed.Body.String(), appSecret) || strings.Contains(listed.Body.String(), pushSecret) {
		t.Fatal("列表不应返回密钥")
	}
	only := "app-secret-only"
	root.do("POST", "/apps", AppInput{Alias: "partial", AppSecret: &only}, 400, nil)
	next := "app-secret-next"
	root.do("PUT", "/apps/alpha", AppInput{OfficialAppID: "ttA", Enabled: true, AppSecret: &next, Revision: v.Revision}, 200, &v)
	if v.SecretStatus != "configured" {
		t.Fatal("已配齐后可单独更换 AppSecret")
	}
	for _, bad := range []string{"has space", "tab\there"} {
		root.do("PUT", "/apps/alpha", AppInput{OfficialAppID: "ttA", Enabled: true, AppSecret: &bad, PushSecret: &pushSecret, Revision: v.Revision}, 400, nil)
	}
	audits, _ := f.svc.ListAudits(bg, "alpha")
	b, _ := json.Marshal(audits)
	if strings.Contains(string(b), appSecret) || strings.Contains(string(b), pushSecret) || strings.Contains(string(b), next) {
		t.Fatal("审计不应包含密钥")
	}
	saved, err := f.svc.app(bg, "alpha")
	if err != nil || saved.AppSecret != next || saved.PushSecret != pushSecret {
		t.Fatal("密钥应写入存储")
	}
}

func TestConfigLifecycleAndFreeze(t *testing.T) {
	f := newFixture(t)
	root := f.login("root")
	root.create("alpha", "ttA", "wuxing")
	rt := NewRuntime(f.repo, f.svc.catalog)
	engine, _ := rt.Engine("alpha", "wuxing")
	game, _ := rt.FulfillmentGame("alpha", "wuxing")

	cfg := root.config("alpha").Draft.Config
	cfg.Gifts = []GiftMapping{{"gift/1=", "能量电池"}}
	if v := root.publish("alpha", cfg); v != 1 {
		t.Fatal("首个版本应为 1")
	}
	key := "alpha/wuxing/r1"
	apply := func(key string, c p.Command) (p.Snapshot, error) {
		s, _, err := f.store.Apply(bg, key, 0, c, engine)
		return s, err
	}
	if _, err := apply(key, p.Command{ID: "m1", Kind: "start", Rounds: 6, Boost: 10}); err != nil {
		t.Fatal(err)
	}
	snap, err := apply(key, p.Command{ID: "j1", Kind: "comment", Match: "m1", Round: 1, UID: "u1", Name: "甲", Text: "红"})
	if err != nil {
		t.Fatal(err)
	}

	next := cfg
	next.Gifts = []GiftMapping{{"gift/2=", "甜甜圈"}}
	next.Rules.LikesEnabled = false
	next.Rules.AllowedRounds = []int{8}
	if v := root.publish("alpha", next); v != 2 {
		t.Fatal("第二个版本应为 2")
	}
	snap, err = apply(key, p.Command{ID: "l1", Kind: "like", Match: "m1", Round: 1, UID: "u1", Name: "甲", Count: 10})
	if err != nil || FrozenOf(snap.State).Version != 1 {
		t.Fatal("进行中的对局应保持冻结版本")
	}
	out, _ := game.Apply(snap.State, strings.Repeat("a", 64), douyin.Event{AppID: "ttA", MsgType: douyin.MsgGift, SecOpenID: "x", SecGiftID: "gift/2=", GiftNum: 1}, 0)
	if out.Reason != "未映射的礼物" {
		t.Fatal("新映射不应影响旧对局")
	}

	if _, err := apply("alpha/wuxing/r2", p.Command{ID: "m2", Kind: "start", Rounds: 6, Boost: 10}); !errors.Is(err, p.Invalid) {
		t.Fatal("新局应受新配置约束")
	}
	s2, err := apply("alpha/wuxing/r2", p.Command{ID: "m2", Kind: "start", Rounds: 8, Boost: 10})
	if err != nil || FrozenOf(s2.State).Version != 2 {
		t.Fatal("新局应冻结新版本")
	}

	var res struct{ Version int64 }
	root.do("POST", "/apps/alpha/config/rollback", RollbackInput{Version: 1, Expected: 2, Note: "回退"}, 200, &res)
	hist := root.config("alpha")
	if res.Version != 3 || len(hist.History) != 3 || hist.History[0].Source != "rollback" || hist.History[0].FromVersion != 1 ||
		hist.Draft.Config.Gifts[0].OfficialID != "gift/1=" {
		t.Fatal("回滚应生成新版本并保留历史")
	}
	s3, err := apply("alpha/wuxing/r3", p.Command{ID: "m3", Kind: "start", Rounds: 6, Boost: 10})
	if err != nil || FrozenOf(s3.State).Version != 3 {
		t.Fatal("回滚后新局应使用回滚版本")
	}
	var room RoomView
	root.do("GET", "/apps/alpha/rooms/r1", nil, 200, &room)
	if room.ConfigVersion != 1 || room.Match != "m1" || room.Players != 1 || room.Config == nil {
		t.Fatalf("对局详情异常 %+v", room)
	}
	bad := cfg
	bad.Rules.AllowedRounds = []int{7}
	root.do("PUT", "/apps/alpha/config/draft", map[string]any{"revision": hist.Draft.Revision, "config": bad}, 400, nil)
	root.do("PUT", "/apps/alpha/config/draft", map[string]any{"revision": hist.Draft.Revision, "config": map[string]any{"script": "x"}}, 400, nil)
}

func TestConcurrentPublish(t *testing.T) {
	f := newFixture(t)
	root := f.login("root")
	root.create("alpha", "", "wuxing")
	cur := root.config("alpha")
	in := PublishInput{DraftRevision: cur.Draft.Revision, Expected: cur.Published}
	var ok, conflict atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch root.raw("POST", "/apps/alpha/config/publish", in).Code {
			case 200:
				ok.Add(1)
			case 409:
				conflict.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || conflict.Load() != 9 || len(root.config("alpha").History) != 1 {
		t.Fatalf("并发发布结果异常 ok=%d conflict=%d", ok.Load(), conflict.Load())
	}
	root.do("PUT", "/apps/alpha/config/draft", map[string]any{"revision": cur.Draft.Revision, "config": cur.Draft.Config}, 409, nil)
}

func TestSharedEngineIsolation(t *testing.T) {
	f := newFixture(t)
	root := f.login("root")
	root.create("alpha", "", "poll")
	root.create("alpha2", "", "poll")
	rt := NewRuntime(f.repo, f.svc.catalog)
	root.publish("alpha", root.config("alpha").Draft.Config)
	for _, app := range []string{"alpha", "alpha2"} {
		e, _ := rt.Engine(app, "poll")
		key := app + "/poll/same"
		if _, _, err := f.store.Apply(bg, key, 0, p.Command{ID: "m", Kind: "start"}, e); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.store.Apply(bg, key, 0, p.Command{ID: "v", Kind: "comment", Match: "m", Round: 1, UID: "u", Text: "A"}, e); err != nil {
			t.Fatal(err)
		}
	}
	var rooms struct{ Items []RoomView }
	root.do("GET", "/apps/alpha/rooms", nil, 200, &rooms)
	if len(rooms.Items) != 1 || rooms.Items[0].ConfigVersion != 1 {
		t.Fatal("房间列表应隔离且保留冻结版本")
	}
	root.do("GET", "/apps/alpha2/rooms", nil, 200, &rooms)
	if len(rooms.Items) != 1 || rooms.Items[0].ConfigVersion != 0 {
		t.Fatal("未发布配置的应用不应继承其他应用配置")
	}
}

func TestLegacyStateWithoutConfig(t *testing.T) {
	f := newFixture(t)
	root := f.login("root")
	root.create("alpha", "", "wuxing")
	cfg := root.config("alpha").Draft.Config
	cfg.Rules.LikesEnabled = false
	root.publish("alpha", cfg)
	old, _ := wuxing.Step(nil, p.Command{ID: "m", Kind: "start", Rounds: 6, Boost: 10}, 0)
	old, _ = wuxing.Step(old.State, p.Command{ID: "j", Kind: "comment", Match: "m", Round: 1, UID: "u", Name: "甲", Text: "红"}, 0)
	e, _ := NewRuntime(f.repo, f.svc.catalog).Engine("alpha", "wuxing")
	res, err := e(old.State, p.Command{ID: "l", Kind: "like", Match: "m", Round: 1, UID: "u", Name: "甲", Count: 1}, 0)
	if err != nil || FrozenOf(res.State) != nil {
		t.Fatal("旧对局应沿用原规则继续")
	}
}

func TestDisabledAppCannotStart(t *testing.T) {
	f := newFixture(t)
	root := f.login("root")
	a := root.create("alpha", "", "poll")
	root.do("PUT", "/apps/alpha", AppInput{Enabled: false, Revision: a.Revision}, 200, nil)
	e, _ := NewRuntime(f.repo, f.svc.catalog).Engine("alpha", "poll")
	if _, err := e(nil, p.Command{ID: "m", Kind: "start"}, 0); !errors.Is(err, p.Invalid) {
		t.Fatal("停用应用不能开新局")
	}
}

func TestReviews(t *testing.T) {
	f := newFixture(t)
	root := f.login("root")
	root.create("alpha", "ttA", "wuxing")
	root.create("beta", "ttB", "wuxing")
	var list struct {
		Connected bool
		Items     []ReviewView
	}
	root.do("GET", "/apps/alpha/reviews", nil, 200, &list)
	if list.Connected || len(list.Items) != 0 {
		t.Fatal("未接入履约时应返回未接入")
	}
	fr := fulfillment.NewMemoryRepo()
	g := fulfillment.EngineGame{Engine: wuxing.Step, Gifts: fulfillment.OfficialGifts}
	fs, _ := fulfillment.NewService(fr, map[string]fulfillment.Game{"ttA": g}, nil, fulfillment.Options{})
	if _, _, err := fs.OpenSession(bg, douyin.Session{AppID: "ttA", RoomID: "r", Active: true}, "alpha/wuxing/r"); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Ingest(bg, douyin.Event{AppID: "ttA", RoomID: "r", MsgType: douyin.MsgGift, MsgID: "1", SecOpenID: "u", SecGiftID: "x", GiftNum: 1}); err != nil {
		t.Fatal(err)
	}
	f.svc.reviews = fulfillment.NewAdminReviews(fr)
	root.do("GET", "/apps/alpha/reviews", nil, 200, &list)
	if !list.Connected || len(list.Items) != 1 {
		t.Fatal("应列出履约异常")
	}
	id := list.Items[0].ID
	root.do("POST", "/apps/beta/reviews/"+id+"/resolve", ResolveInput{Action: "close"}, 404, nil)
	root.do("POST", "/apps/alpha/reviews/"+id+"/resolve", ResolveInput{Action: "success"}, 400, nil)
	root.do("POST", "/apps/alpha/reviews/"+id+"/resolve", ResolveInput{Action: "close", Note: "已核对"}, 200, nil)
	root.do("GET", "/apps/alpha/reviews", nil, 200, &list)
	if len(list.Items) != 0 {
		t.Fatal("处理后应移除")
	}
}

func TestCatalogRequiresRegistry(t *testing.T) {
	if _, err := NewCatalog(p.Registry{"poll": p.Vote}, DefaultSpecs()...); err == nil {
		t.Fatal("未注册玩法不能进入目录")
	}
}

func TestMigrationMatchesModels(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/0002_admin.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	alter, err := os.ReadFile("../../migrations/0004_app_secrets.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql, extra := string(raw), string(alter)
	for _, m := range []any{&App{}, &Draft{}, &Release{}, &Audit{}} {
		s, err := schema.Parse(m, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		i := strings.Index(sql, "CREATE TABLE "+s.Table+" (")
		if i < 0 {
			t.Fatalf("缺少表 %s", s.Table)
		}
		body := sql[i:]
		body = body[:strings.Index(body, ";")]
		for _, fd := range s.Fields {
			if (!strings.Contains(body, "\n  "+fd.DBName+" ") && !strings.Contains(extra, "ADD COLUMN "+fd.DBName+" ")) || fd.AutoCreateTime != 0 || fd.AutoUpdateTime != 0 {
				t.Fatalf("%s.%s 不匹配", s.Table, fd.DBName)
			}
		}
	}
}

func TestInitArena(t *testing.T) {
	repo := NewMemoryRepo()
	catalog, err := NewCatalog(p.Registry{"wuxing": wuxing.Step, "poll": p.Vote}, DefaultSpecs()...)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitArena(bg, repo, catalog, "test1"); err != nil {
		t.Fatal(err)
	}
	if err := InitArena(bg, repo, catalog, "test2"); !errors.Is(err, ErrDuplicate) {
		t.Fatal(err)
	}
	apps, err := NewRuntime(repo, catalog).Apps(bg)
	if err != nil || len(apps) != 1 || !apps[0].Enabled || apps[0].OfficialAppID != "test1" {
		t.Fatal(apps, err)
	}
}
