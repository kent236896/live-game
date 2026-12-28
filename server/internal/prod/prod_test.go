package prod

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"livegame/internal/douyin"
	"livegame/internal/douyin/credential"
	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
	"livegame/internal/storage"
	"livegame/internal/wuxing"
)

type fakePlatform struct{ started []string }

func (f *fakePlatform) LiveInfo(_ context.Context, app string, tok credential.Secret) (douyin.Session, error) {
	if tok.Reveal() != "launch" {
		return douyin.Session{}, errors.New("bad")
	}
	return douyin.Session{AppID: app, RoomID: "room-1", AnchorOpenID: "anchor", Active: true}, nil
}
func (f *fakePlatform) StartTask(_ context.Context, _, _, t string) (string, error) {
	f.started = append(f.started, t)
	return "task", nil
}
func (f *fakePlatform) StopTask(context.Context, string, string, string) error { return nil }

// bridge 让内存存储与内存履约仓库共享房间状态。
type bridge struct {
	*storage.Store
	repo *fulfillment.MemoryRepo
}

func (b bridge) Apply(ctx context.Context, key string, v int64, c p.Command, e p.Engine) (p.Snapshot, bool, error) {
	s, d, err := b.Store.Apply(ctx, key, v, c, e)
	if err == nil {
		b.repo.PutGame(s)
	}
	return s, d, err
}

type env struct {
	srv  *Server
	h    http.Handler
	plat *fakePlatform
}

func setup(t *testing.T, mode string) env {
	repo := fulfillment.NewMemoryRepo()
	fs, err := fulfillment.NewService(repo, map[string]fulfillment.Game{"tt1": fulfillment.EngineGame{Engine: wuxing.Step, Likes: true}}, nil, fulfillment.Options{})
	if err != nil {
		t.Fatal(err)
	}
	plat := &fakePlatform{}
	s, err := New(Options{Store: bridge{storage.Memory(), repo}, Fulfillment: fs, Platform: plat, CallbackMode: mode,
		Logger: log.New(io.Discard, "", 0),
		Apps: []App{{Alias: "arena", Game: "wuxing", Engine: wuxing.Step,
			Douyin: douyin.AppConfig{AppID: "tt1", PushSecret: "push", Caps: douyin.Capabilities{Comment: true, Like: true}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return env{s, s.Handler(), plat}
}

func (e env) do(method, path, token string, body any) *httptest.ResponseRecorder {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return w
}

func (e env) login(t *testing.T) string {
	w := e.do("POST", "/v1/session", "", map[string]string{"app": "arena", "token": "launch"})
	if w.Code != 200 {
		t.Fatalf("login %d %s", w.Code, w.Body)
	}
	var out struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &out)
	return out.Token
}

func (e env) push(secret, source string) *httptest.ResponseRecorder {
	body := `[{"msg_id":"m1","sec_openid":"open-user","content":"红","nickname":"观众","timestamp":1}]`
	req := httptest.NewRequest("POST", "/douyin/apps/tt1/live_data", strings.NewReader(body))
	h := map[string]string{"x-nonce-str": "n", "x-timestamp": "1", "x-roomid": "room-1", "x-msg-type": "live_comment"}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("x-signature", douyin.PushSignature(h, body, secret))
	}
	if source != "" {
		req.Header.Set("x-tt-source", source)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return w
}

func TestSessionFlow(t *testing.T) {
	e := setup(t, "")
	if w := e.do("POST", "/v1/session", "", map[string]string{"app": "arena", "token": "nope"}); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := e.do("GET", "/v1/state", "", nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	tok := e.login(t)
	if len(e.plat.started) != 2 {
		t.Fatal(e.plat.started)
	}
	if w := e.do("POST", "/v1/command", tok, map[string]any{"id": "g1", "kind": "start", "rounds": 6, "boost": 10}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := e.do("POST", "/v1/command", tok, map[string]any{"id": "g2", "kind": "gift", "match": "g1", "round": 1}); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := e.do("GET", "/v1/state?since=1", tok, nil); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if w := e.push("wrong", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := e.push("push", ""); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w := e.do("POST", "/v1/events/connect", tok, nil)
	var c struct{ Generation int64 }
	json.Unmarshal(w.Body.Bytes(), &c)
	gen := strconv.FormatInt(c.Generation, 10)
	w = e.do("GET", "/v1/events?replay=1&generation="+gen, tok, nil)
	var ev struct{ Events []fulfillment.Frame }
	json.Unmarshal(w.Body.Bytes(), &ev)
	if len(ev.Events) != 1 || ev.Events[0].Event.SecOpenID != "" {
		t.Fatalf("%s", w.Body)
	}
	for _, stage := range []string{"received", "processed"} {
		w = e.do("POST", "/v1/events/receipt", tok, map[string]any{"generation": c.Generation, "business_id": ev.Events[0].BusinessID, "stage": stage, "client_time": 1})
		if w.Code != 200 {
			t.Fatalf("%s %d %s", stage, w.Code, w.Body)
		}
	}
	if w := e.do("DELETE", "/v1/session", tok, nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := e.do("GET", "/v1/state", tok, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestBatchReceipts(t *testing.T) {
	e := setup(t, "")
	tok := e.login(t)
	e.do("POST", "/v1/command", tok, map[string]any{"id": "g1", "kind": "start", "rounds": 6, "boost": 10})
	e.push("push", "")
	var c struct{ Generation int64 }
	json.Unmarshal(e.do("POST", "/v1/events/connect", tok, nil).Body.Bytes(), &c)
	var ev struct{ Events []fulfillment.Frame }
	json.Unmarshal(e.do("GET", "/v1/events?generation="+strconv.FormatInt(c.Generation, 10), tok, nil).Body.Bytes(), &ev)
	id := ev.Events[0].BusinessID
	batch := []fulfillment.Receipt{{BusinessID: id, Stage: "received", ClientTime: 1}, {BusinessID: id, Stage: "processed", ClientTime: 2}, {BusinessID: "missing", Stage: "received", ClientTime: 1}}
	w := e.do("POST", "/v1/events/receipts", tok, map[string]any{"generation": c.Generation, "receipts": batch})
	var out struct{ Accepted, Rejected int }
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 200 || out.Accepted != 2 || out.Rejected != 1 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := e.do("POST", "/v1/events/receipts", tok, map[string]any{"generation": c.Generation + 1, "receipts": batch}); w.Code != 409 {
		t.Fatal(w.Code)
	}
}

func TestRouteProtection(t *testing.T) {
	e := setup(t, "")
	for _, path := range []string{"/api/info", "/api/rooms/arena/studio/events", "/admin/api/login"} {
		if w := e.do("GET", path, "", nil); w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	req := httptest.NewRequest("GET", "/healthz", nil)
	req.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	e.srv.Drain()
	if w := e.do("GET", "/readyz", "", nil); w.Code != 503 {
		t.Fatal(w.Code)
	}
}

func TestCloudCallback(t *testing.T) {
	e := setup(t, CallbackCloud)
	e.login(t)
	if w := e.push("", "HTTP"); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := e.push("", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := e.push("", "internal-callback"); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestLimitsAndRedaction(t *testing.T) {
	l := NewLimiter(1, 2)
	now := time.Now()
	l.now = func() time.Time { return now }
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") || !l.Allow("b") {
		t.Fatal("limiter")
	}
	now = now.Add(time.Second)
	if !l.Allow("a") {
		t.Fatal("refill")
	}
	got := Redact(`Authorization: Bearer abc123 password=hunter2 {"token":"xyz"} root:pw@tcp(h:1)/db`)
	for _, s := range []string{"abc123", "hunter2", "xyz", ":pw@"} {
		if strings.Contains(got, s) {
			t.Fatal(got)
		}
	}
	e := setup(t, "")
	code := 0
	for i := 0; i < 8; i++ {
		code = e.do("POST", "/v1/session", "", map[string]string{"app": "arena", "token": "x"}).Code
	}
	if code != 429 {
		t.Fatal(code)
	}
}

func TestProductionBuildExcludesSimulator(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "livegame/cmd/prod").Output()
	if err != nil {
		t.Skip(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if dep == "livegame/internal/transport" || dep == "livegame/cmd/api" || dep == "livegame/cmd/admin" || dep == "livegame/cmd/loadtest" || dep == "github.com/alicebob/miniredis/v2" {
			t.Fatalf("production build depends on %s", dep)
		}
	}
}
