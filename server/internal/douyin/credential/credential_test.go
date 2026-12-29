package credential

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type testRedis struct {
	addr, pass string
	db         int
	mini       *miniredis.Miniredis
}

func (r testRedis) client(t *testing.T) *redis.Client {
	c := redis.NewClient(&redis.Options{Addr: r.addr, Password: r.pass, DB: r.db, MaxRetries: -1, DialTimeout: 500 * time.Millisecond})
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func newRedis(t *testing.T) testRedis {
	t.Helper()
	if addr := os.Getenv("LG_TEST_REDIS_ADDR"); addr != "" {
		db, err := strconv.Atoi(os.Getenv("LG_TEST_REDIS_DB"))
		if err != nil {
			t.Fatal("需要 LG_TEST_REDIS_DB")
		}
		if (addr == "192.168.0.170:30379" && db == 2) || (addr == os.Getenv("REDIS_ADDR") && os.Getenv("REDIS_DB") == os.Getenv("LG_TEST_REDIS_DB")) {
			t.Fatal("禁止复用开发 Redis")
		}
		return testRedis{addr: addr, pass: os.Getenv("LG_TEST_REDIS_PASSWORD"), db: db}
	}
	m := miniredis.RunT(t)
	return testRedis{addr: m.Addr(), mini: m}
}

func randomHex() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func testKey(app string) Key {
	return Key{Environment: "test-" + randomHex(), Platform: PlatformDouyin, AppID: app}
}

func cleanupKey(t *testing.T, rdb *redis.Client, k Key) {
	t.Cleanup(func() {
		ks := keysFor(k)
		rdb.Del(context.Background(), ks.token, ks.lock, ks.version)
	})
}

func secretsFor(keys ...Key) staticSecrets {
	s := staticSecrets{}
	for _, k := range keys {
		s[k] = NewSecret(randomHex())
	}
	return s
}

func digest(s Secret) string {
	sum := sha256.Sum256([]byte(s.Reveal()))
	return hex.EncodeToString(sum[:8])
}

type fakeUpstream struct {
	calls atomic.Int32
	ttl   time.Duration
	fail  atomic.Bool
	hook  func(ctx context.Context, k Key) error
}

func (f *fakeUpstream) Issue(ctx context.Context, k Key, _ Secret) (Issued, error) {
	f.calls.Add(1)
	if f.hook != nil {
		if err := f.hook(ctx, k); err != nil {
			return Issued{}, err
		}
	}
	if f.fail.Load() {
		return Issued{}, errors.New("upstream down " + randomHex())
	}
	ttl := f.ttl
	if ttl == 0 {
		ttl = 2 * time.Hour
	}
	return Issued{Token: NewSecret(randomHex()), ExpiresIn: ttl}, nil
}

func fastOpts() Options {
	return Options{LockTTL: 2 * time.Second, RefreshTimeout: time.Second, WaitTimeout: 4 * time.Second, PollInterval: 10 * time.Millisecond}
}

func provider(t *testing.T, rdb redis.UniversalClient, up Upstream, opt Options, keys ...Key) *SelfProvider {
	t.Helper()
	p, err := NewSelfProvider(keys, secretsFor(keys...), up, rdb, opt)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// httpUpstream 让两个独立进程共享同一个假上游。
type httpUpstream struct{ url string }

func (h httpUpstream) Issue(ctx context.Context, k Key, _ Secret) (Issued, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, h.url, strings.NewReader(k.AppID))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Issued{}, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return Issued{Token: NewSecret(string(b)), ExpiresIn: 2 * time.Hour}, err
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("LG_CRED_HELPER") != "1" {
		t.Skip("子进程入口")
	}
	db, _ := strconv.Atoi(os.Getenv("LG_CRED_DB"))
	rdb := redis.NewClient(&redis.Options{Addr: os.Getenv("LG_CRED_ADDR"), Password: os.Getenv("LG_TEST_REDIS_PASSWORD"), DB: db, MaxRetries: -1})
	defer rdb.Close()
	k := Key{Environment: os.Getenv("LG_CRED_ENV"), Platform: PlatformDouyin, AppID: "ttHelper"}
	p := provider(t, rdb, httpUpstream{os.Getenv("LG_CRED_UP")}, fastOpts(), k)
	c, err := p.Credential(context.Background(), k)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("RESULT %d %s\n", c.Version, digest(c.Token))
}

func TestTwoProcessesRefreshOnce(t *testing.T) {
	r := newRedis(t)
	rdb := r.client(t)
	k := testKey("ttHelper")
	cleanupKey(t, rdb, k)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, randomHex())
	}))
	defer srv.Close()

	results := make([]string, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
			cmd.Env = append(os.Environ(), "LG_CRED_HELPER=1", "LG_CRED_ADDR="+r.addr, "LG_CRED_DB="+strconv.Itoa(r.db), "LG_CRED_ENV="+k.Environment, "LG_CRED_UP="+srv.URL)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("子进程失败: %v", err)
				return
			}
			for _, line := range strings.Split(string(out), "\n") {
				if strings.HasPrefix(line, "RESULT ") {
					results[i] = strings.TrimSpace(line)
				}
			}
		}()
	}
	wg.Wait()
	if results[0] == "" || results[0] != results[1] {
		t.Fatal("两个进程应拿到同一版本凭据")
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("上游应只调用一次，实际 %d", n)
	}
}

func TestInProcessCoalescing(t *testing.T) {
	rdb := newRedis(t).client(t)
	k := testKey("ttA")
	cleanupKey(t, rdb, k)
	up := &fakeUpstream{hook: func(context.Context, Key) error { time.Sleep(100 * time.Millisecond); return nil }}
	p := provider(t, rdb, up, fastOpts(), k)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.Credential(context.Background(), k); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := up.calls.Load(); n != 1 {
		t.Fatalf("进程内应合并为一次，实际 %d", n)
	}
}

func TestDoubleCheckAfterLock(t *testing.T) {
	rdb := newRedis(t).client(t)
	k := testKey("ttA")
	cleanupKey(t, rdb, k)
	up := &fakeUpstream{}
	p := provider(t, rdb, up, fastOpts(), k)
	first, err := p.Credential(context.Background(), k)
	if err != nil {
		t.Fatal(err)
	}
	owner := randomHex()
	if ok, err := p.store.acquire(context.Background(), k, owner, time.Second); !ok || err != nil {
		t.Fatal("拿锁失败")
	}
	again, err := p.hold(context.Background(), k, owner, time.Now())
	if err != nil || again.Version != first.Version || up.calls.Load() != 1 {
		t.Fatal("拿锁后二次检查应复用已有凭据")
	}
}

func TestIsolation(t *testing.T) {
	rdb := newRedis(t).client(t)
	a := testKey("ttA")
	b := Key{Environment: a.Environment, Platform: a.Platform, AppID: "ttB"}
	c := Key{Environment: a.Environment + "x", Platform: a.Platform, AppID: "ttA"}
	d := Key{Environment: a.Environment, Platform: "other", AppID: "ttA"}
	keys := []Key{a, b, c, d}
	for _, k := range keys {
		cleanupKey(t, rdb, k)
	}
	up := &fakeUpstream{}
	p := provider(t, rdb, up, fastOpts(), keys...)
	seen := map[string]bool{}
	for _, k := range keys {
		got, err := p.Credential(context.Background(), k)
		if err != nil || got.Key != k || got.Version != 1 {
			t.Fatal("隔离键凭据异常")
		}
		seen[digest(got.Token)] = true
	}
	if len(seen) != len(keys) || up.calls.Load() != int32(len(keys)) {
		t.Fatal("不同隔离键不应共享凭据")
	}
	if _, err := p.Credential(context.Background(), testKey("ttZ")); !errors.Is(err, ErrUnknownApp) {
		t.Fatal("未配置应用应拒绝")
	}
	if (Key{"a", "bc", "d"}).ID() == (Key{"ab", "c", "d"}).ID() {
		t.Fatal("隔离键拼接有歧义")
	}
}

func TestRefreshFailureAndRecovery(t *testing.T) {
	rdb := newRedis(t).client(t)
	k := testKey("ttA")
	cleanupKey(t, rdb, k)
	var offset atomic.Int64
	opt := fastOpts()
	opt.Now = func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	up := &fakeUpstream{}
	p := provider(t, rdb, up, opt, k)
	first, err := p.Credential(context.Background(), k)
	if err != nil {
		t.Fatal(err)
	}
	offset.Store(int64(time.Until(first.RefreshAt) + time.Second))
	up.fail.Store(true)
	if _, err := p.Credential(context.Background(), k); !errors.Is(err, ErrRefresh) {
		t.Fatalf("应返回刷新失败: %v", err)
	}
	if n, _ := rdb.Exists(context.Background(), keysFor(k).lock).Result(); n != 0 {
		t.Fatal("失败后应释放锁")
	}
	cached, ok, _ := p.store.load(context.Background(), k)
	if !ok || cached.Version != first.Version {
		t.Fatal("失败不应改写缓存")
	}
	up.fail.Store(false)
	next, err := p.Credential(context.Background(), k)
	if err != nil || next.Version != first.Version+1 {
		t.Fatal("恢复后应刷新出新版本")
	}
}

func TestRefreshTimeout(t *testing.T) {
	rdb := newRedis(t).client(t)
	k := testKey("ttA")
	cleanupKey(t, rdb, k)
	block := make(chan struct{})
	defer close(block)
	up := &fakeUpstream{hook: func(context.Context, Key) error { <-block; return nil }}
	opt := fastOpts()
	opt.RefreshTimeout = 100 * time.Millisecond
	p := provider(t, rdb, up, opt, k)
	if _, err := p.Credential(context.Background(), k); !errors.Is(err, ErrRefresh) {
		t.Fatalf("超时应失败: %v", err)
	}
	if _, ok, _ := p.store.load(context.Background(), k); ok {
		t.Fatal("超时不应写入")
	}
}

func TestExpiredLockHolderCannotOverwrite(t *testing.T) {
	r := newRedis(t)
	rdb := r.client(t)
	k := testKey("ttA")
	cleanupKey(t, rdb, k)
	entered, resume := make(chan struct{}), make(chan struct{})
	slow := &fakeUpstream{hook: func(context.Context, Key) error { close(entered); <-resume; return nil }}
	opt := fastOpts()
	opt.LockTTL, opt.RefreshTimeout = 1500*time.Millisecond, 1400*time.Millisecond
	old := provider(t, rdb, slow, opt, k)
	done := make(chan Credential)
	go func() {
		c, _ := old.Credential(context.Background(), k)
		done <- c
	}()
	<-entered
	if r.mini != nil {
		r.mini.FastForward(1600 * time.Millisecond)
	} else {
		rdb.Del(context.Background(), keysFor(k).lock)
	}
	newer := provider(t, r.client(t), &fakeUpstream{}, fastOpts(), k)
	fresh, err := newer.Credential(context.Background(), k)
	if err != nil {
		t.Fatal(err)
	}
	close(resume)
	got := <-done
	if got.Version != fresh.Version || digest(got.Token) != digest(fresh.Token) {
		t.Fatal("旧持有者应放弃自己的结果")
	}
	cached, _, _ := newer.store.load(context.Background(), k)
	if digest(cached.Token) != digest(fresh.Token) {
		t.Fatal("旧持有者覆盖了新版本")
	}
}

func TestLockOwnerAndVersionGuard(t *testing.T) {
	r := newRedis(t)
	rdb := r.client(t)
	k := testKey("ttA")
	cleanupKey(t, rdb, k)
	ctx := context.Background()
	s := redisStore{rdb}
	stale, current := randomHex(), randomHex()
	s.acquire(ctx, k, stale, 50*time.Millisecond)
	if r.mini != nil {
		r.mini.FastForward(time.Second)
	} else {
		time.Sleep(100 * time.Millisecond)
	}
	s.acquire(ctx, k, current, time.Second)
	c := Credential{Token: NewSecret(randomHex()), ExpiresAt: time.Now().Add(time.Hour), RefreshAt: time.Now().Add(time.Hour)}
	if _, err := s.commit(ctx, k, stale, 0, c, time.Hour); !errors.Is(err, ErrLockLost) {
		t.Fatal("过期持有者不应写入")
	}
	s.release(ctx, k, stale)
	if got, _ := rdb.Get(ctx, keysFor(k).lock).Result(); got != current {
		t.Fatal("过期持有者不应释放他人的锁")
	}
	if _, err := s.commit(ctx, k, current, 3, c, time.Hour); !errors.Is(err, ErrLockLost) {
		t.Fatal("版本不符不应写入")
	}
	if v, err := s.commit(ctx, k, current, 0, c, time.Hour); err != nil || v != 1 {
		t.Fatal("当前持有者应写入成功")
	}
}

func TestRedisOutageAndRecovery(t *testing.T) {
	m := miniredis.RunT(t)
	rdb := testRedis{addr: m.Addr()}.client(t)
	k := testKey("ttA")
	up := &fakeUpstream{}
	p := provider(t, rdb, up, fastOpts(), k)
	first, err := p.Credential(context.Background(), k)
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	if _, err := p.Credential(context.Background(), k); !errors.Is(err, ErrCache) {
		t.Fatalf("缓存故障应失败: %v", err)
	}
	if up.calls.Load() != 1 {
		t.Fatal("缓存故障时不应绕过协调直接刷新")
	}
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	again, err := p.Credential(context.Background(), k)
	if err != nil || again.Version != first.Version {
		t.Fatal("缓存恢复后应继续使用共享凭据")
	}
}

func TestEarlyRefreshWindow(t *testing.T) {
	rdb := newRedis(t).client(t)
	k := testKey("ttA")
	cleanupKey(t, rdb, k)
	p := provider(t, rdb, &fakeUpstream{ttl: time.Hour}, fastOpts(), k)
	c, err := p.Credential(context.Background(), k)
	if err != nil {
		t.Fatal(err)
	}
	gap := c.ExpiresAt.Sub(c.RefreshAt)
	if gap < 5*time.Minute-time.Millisecond || gap > 10*time.Minute+time.Millisecond {
		t.Fatalf("提前量超出范围: %v", gap)
	}
	if left := time.Until(c.ExpiresAt); left > time.Hour || left < 59*time.Minute {
		t.Fatal("有效期应取上游返回值")
	}
	if e := p.early(time.Minute); e <= 0 || e > 30*time.Second {
		t.Fatalf("短有效期提前量异常: %v", e)
	}
}

func TestSecretRedaction(t *testing.T) {
	raw := randomHex()
	c := Credential{Key: testKey("ttA"), Token: NewSecret(raw), Version: 1}
	cfg := Config{Mode: ModeSelf, secrets: staticSecrets{c.Key: NewSecret(raw)}}
	var buf bytes.Buffer
	for _, v := range []any{c, &c, cfg, c.Token, Issued{Token: c.Token}} {
		for _, f := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
			fmt.Fprintf(&buf, f, v)
		}
		b, _ := json.Marshal(v)
		buf.Write(b)
		slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "v", v)
		slog.New(slog.NewTextHandler(&buf, nil)).Info("x", "v", v)
	}
	if strings.Contains(buf.String(), raw) || strings.Contains(buf.String(), hex.EncodeToString([]byte(raw))) {
		t.Fatal("凭据原文被输出")
	}
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadConfig(t *testing.T) {
	c, err := LoadConfig(env(nil))
	if err != nil || c.Mode != ModeDisabled {
		t.Fatal("默认应关闭")
	}
	p, _ := NewProvider(c, nil, nil, Options{})
	if _, err := p.Credential(context.Background(), testKey("a")); !errors.Is(err, ErrDisabled) {
		t.Fatal("关闭模式不应提供凭据")
	}

	managed := map[string]string{"DOUYIN_CREDENTIAL_MODE": "managed", "DOUYIN_ENVIRONMENT": "dev", "DOUYIN_APP_IDS": "ttA"}
	c, err = LoadConfig(env(managed))
	if err != nil {
		t.Fatal(err)
	}
	up := &fakeUpstream{}
	p, err = NewProvider(c, up, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	cr, err := p.Credential(context.Background(), c.Key("ttA"))
	if err != nil || !cr.Managed || !cr.Token.Empty() || up.calls.Load() != 0 {
		t.Fatal("托管模式不应申请 Token")
	}
	managed["DOUYIN_APP_SECRET"] = randomHex()
	if _, err := LoadConfig(env(managed)); err == nil {
		t.Fatal("托管模式混配密钥应拒绝")
	}
	if _, err := LoadConfig(env(map[string]string{"DOUYIN_CREDENTIAL_MODE": "managed", "DOUYIN_ENVIRONMENT": "dev", "DOUYIN_APP_IDS": "ttA,ttB"})); err == nil {
		t.Fatal("多应用托管缺少服务 ID 应拒绝")
	}

	file := filepath.Join(t.TempDir(), "secrets.json")
	b, _ := json.Marshal(map[string]string{"ttA": randomHex(), "ttB": randomHex()})
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	self := map[string]string{"DOUYIN_CREDENTIAL_MODE": "self", "DOUYIN_ENVIRONMENT": "prod", "DOUYIN_APP_IDS": "ttA,ttB", "DOUYIN_SECRETS_FILE": file}
	c, err = LoadConfig(env(self))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewProvider(c, up, newRedis(t).client(t), Options{}); err != nil {
		t.Fatal(err)
	}
	self["DOUYIN_APP_IDS"] = "ttA,ttC"
	if _, err := LoadConfig(env(self)); err == nil {
		t.Fatal("缺少密钥应拒绝")
	}
	if _, err := LoadConfig(env(map[string]string{"DOUYIN_CREDENTIAL_MODE": "self", "DOUYIN_ENVIRONMENT": "prod", "DOUYIN_APP_IDS": "ttA"})); err == nil {
		t.Fatal("自管模式缺少密钥来源应拒绝")
	}
	admin := map[string]string{"DOUYIN_CREDENTIAL_MODE": "self", "DOUYIN_ENVIRONMENT": "prod", "DOUYIN_APP_IDS": "ttA,ttB", "LG_APP_SOURCE": "admin"}
	c, err = LoadConfig(env(admin))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetAppSecrets(map[string]string{"ttA": randomHex(), "ttB": randomHex()}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewProvider(c, up, newRedis(t).client(t), Options{}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetAppSecrets(map[string]string{"ttA": randomHex()}); err == nil {
		t.Fatal("后台密钥缺少应用应拒绝")
	}
	admin["DOUYIN_SECRETS_FILE"] = file
	if _, err := LoadConfig(env(admin)); err == nil {
		t.Fatal("后台托管时混配密钥文件应拒绝")
	}
}
