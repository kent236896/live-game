// Package prod 是生产环境入口，不依赖本地模拟器。
package prod

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"livegame/internal/douyin"
	"livegame/internal/douyin/credential"
	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
)

type Store interface {
	Get(ctx context.Context, key string) (p.Snapshot, error)
	Apply(ctx context.Context, key string, version int64, c p.Command, step p.Engine) (p.Snapshot, bool, error)
	Due(ctx context.Context, now int64) ([]p.Snapshot, error)
	Check(ctx context.Context) error
}

type Platform interface {
	LiveInfo(ctx context.Context, appID string, launch credential.Secret) (douyin.Session, error)
	StartTask(ctx context.Context, appID, roomID, msgType string) (string, error)
	StopTask(ctx context.Context, appID, roomID, msgType string) error
}

type App struct {
	Groups Groups
	Alias  string
	Game   string
	Douyin douyin.AppConfig
	Engine p.Engine
}

const (
	CallbackSignature = "signature"
	CallbackCloud     = "cloud"
)

type Options struct {
	Teams        *TeamQueue
	Store        Store
	Fulfillment  *fulfillment.Service
	Platform     Platform
	Apps         []App
	CallbackMode string
	SessionTTL   time.Duration
	TrustProxy   bool
	Logger       *log.Logger
}

type Server struct {
	opt      Options
	apps     map[string]App
	byID     map[string]App
	registry *douyin.Registry
	draining atomic.Bool

	login    *Limiter
	client   *Limiter
	callback *Limiter
	anon     *Limiter
}

func New(opt Options) (*Server, error) {
	if opt.Store == nil || opt.Fulfillment == nil || opt.Platform == nil || len(opt.Apps) == 0 {
		return nil, errors.New("生产服务缺少依赖")
	}
	if opt.CallbackMode == "" {
		opt.CallbackMode = CallbackSignature
	}
	if opt.CallbackMode != CallbackSignature && opt.CallbackMode != CallbackCloud {
		return nil, errors.New("回调鉴权模式无效")
	}
	if opt.SessionTTL <= 0 {
		opt.SessionTTL = 12 * time.Hour
	}
	if opt.Logger == nil {
		opt.Logger = log.Default()
	}
	s := &Server{opt: opt, apps: map[string]App{}, byID: map[string]App{},
		login: NewLimiter(0.5, 5), client: NewLimiter(20, 40), callback: NewLimiter(200, 400), anon: NewLimiter(5, 20)}
	if opt.CallbackMode == CallbackCloud {
		// 抖音云内网回调单服务上限 500 QPS。
		s.callback = NewLimiter(500, 1000)
	}
	var cfgs []douyin.AppConfig
	for _, a := range opt.Apps {
		if a.Groups != (Groups{}) {
			if !a.Groups.Valid() || a.Game != "wuxing" {
				return nil, errors.New("无效选队配置")
			}
			a.Engine = stampStart(a.Engine)
		}
		if !p.ID.MatchString(a.Alias) || a.Game == "" || a.Engine == nil {
			return nil, errors.New("应用配置无效")
		}
		if _, dup := s.apps[a.Alias]; dup {
			return nil, errors.New("应用别名重复")
		}
		s.apps[a.Alias], s.byID[a.Douyin.AppID] = a, a
		cfgs = append(cfgs, a.Douyin)
	}
	reg, err := douyin.NewRegistry(cfgs, fulfillment.LiveSessions{S: opt.Fulfillment}, opt.Fulfillment)
	if err != nil {
		return nil, err
	}
	s.registry = reg
	return s, nil
}

func (s *Server) Drain() { s.draining.Store(true) }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, map[string]bool{"ok": true}) })
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("POST /v1/session", s.openSession)
	mux.HandleFunc("DELETE /v1/session", s.auth(s.closeSession))
	mux.HandleFunc("GET /v1/follow", s.auth(s.follow))
	mux.HandleFunc("GET /v1/state", s.auth(s.state))
	mux.HandleFunc("POST /v1/command", s.auth(s.command))
	mux.HandleFunc("POST /v1/events/connect", s.auth(s.connect))
	mux.HandleFunc("GET /v1/events", s.auth(s.events))
	mux.HandleFunc("POST /v1/events/receipt", s.auth(s.receipt))
	mux.HandleFunc("POST /v1/events/receipts", s.auth(s.receipts))
	mux.HandleFunc("POST /douyin/apps/{app}/live_data", s.push)
	mux.HandleFunc("POST /douyin/apps/{app}/team/{action}", s.team)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.opt.Logger.Printf("请求异常 %s %T", r.URL.Path, v)
				fail(w, 500, "internal")
			}
		}()
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		// 客户端由 Electron 主进程发起请求，浏览器跨站来源一律拒绝。
		if r.Header.Get("Origin") != "" {
			fail(w, 403, "forbidden")
			return
		}
		if s.draining.Load() && r.URL.Path != "/healthz" {
			fail(w, 503, "draining")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 415, "unsupported_media_type")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		fail(w, 400, "invalid_request")
		return false
	}
	return true
}

func (s *Server) ip(r *http.Request) string {
	if s.opt.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if s.opt.Store.Check(ctx) != nil {
		fail(w, 503, "unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

func gameKey(a App, roomID string) string {
	sum := sha256.Sum256([]byte(a.Douyin.AppID + "\x00" + roomID))
	return a.Alias + "/" + a.Game + "/" + hex.EncodeToString(sum[:16])
}

func tasks(c douyin.Capabilities) []string {
	var out []string
	for _, t := range []string{douyin.MsgComment, douyin.MsgLike, douyin.MsgGift, douyin.MsgFollow} {
		if c.Allows(t) {
			out = append(out, t)
		}
	}
	return out
}

func (s *Server) openSession(w http.ResponseWriter, r *http.Request) {
	if !s.login.Allow(s.ip(r)) {
		fail(w, 429, "rate_limited")
		return
	}
	var in struct {
		App   string `json:"app"`
		Token string `json:"token"`
	}
	if !decode(w, r, 4096, &in) {
		return
	}
	a, ok := s.apps[in.App]
	if !ok || in.Token == "" || len(in.Token) > 2048 {
		fail(w, 401, "unauthorized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	live, err := s.opt.Platform.LiveInfo(ctx, a.Douyin.AppID, credential.NewSecret(in.Token))
	if err != nil || live.AppID != a.Douyin.AppID || !live.Active || live.RoomID == "" {
		s.opt.Logger.Printf("直播会话校验失败 app=%s", a.Alias)
		fail(w, 401, "unauthorized")
		return
	}
	if a.Groups.Valid() && (s.opt.Teams == nil || s.opt.Teams.Bind(ctx, gameKey(a, live.RoomID), live) != nil) {
		fail(w, 503, "team_binding")
		return
	}
	id, token, err := s.opt.Fulfillment.OpenSession(ctx, live, gameKey(a, live.RoomID))
	if err != nil {
		fail(w, 503, "unavailable")
		return
	}
	for _, t := range tasks(a.Douyin.Caps) {
		if _, err := s.opt.Platform.StartTask(ctx, live.AppID, live.RoomID, t); err != nil {
			s.opt.Logger.Printf("启动推送任务失败 app=%s room=%s type=%s", a.Alias, Mask(live.RoomID), t)
			_ = s.opt.Fulfillment.CloseSession(context.Background(), live.AppID, live.RoomID, id)
			fail(w, 502, "upstream")
			return
		}
	}
	reply(w, 200, map[string]any{"follow": a.Douyin.Caps.Follow, "app_id": a.Douyin.AppID, "token": token, "app": a.Alias, "game": a.Game, "expires_in": int(s.opt.SessionTTL.Seconds())})
}

type session struct {
	fulfillment.Session
	app   App
	token string
}

func (s *Server) auth(next func(http.ResponseWriter, *http.Request, session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || len(token) != 64 {
			s.deny(w, r)
			return
		}
		sess, err := s.opt.Fulfillment.Authenticate(r.Context(), token)
		if errors.Is(err, fulfillment.ErrSession) {
			s.deny(w, r)
			return
		}
		if err != nil {
			fail(w, 503, "unavailable")
			return
		}
		a, ok := s.byID[sess.AppID]
		if !ok || time.Since(time.UnixMilli(sess.CreatedAt)) > s.opt.SessionTTL {
			_ = s.opt.Fulfillment.CloseSession(r.Context(), sess.AppID, sess.RoomID, sess.ID)
			fail(w, 401, "unauthorized")
			return
		}
		if !s.client.Allow(sess.ID) {
			fail(w, 429, "rate_limited")
			return
		}
		next(w, r, session{sess, a, token})
	}
}

func (s *Server) deny(w http.ResponseWriter, r *http.Request) {
	if !s.anon.Allow(s.ip(r)) {
		fail(w, 429, "rate_limited")
		return
	}
	fail(w, 401, "unauthorized")
}

func (s *Server) closeSession(w http.ResponseWriter, r *http.Request, ss session) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	for _, t := range tasks(ss.app.Douyin.Caps) {
		if err := s.opt.Platform.StopTask(ctx, ss.AppID, ss.RoomID, t); err != nil {
			s.opt.Logger.Printf("停止推送任务失败 app=%s room=%s type=%s", ss.app.Alias, Mask(ss.RoomID), t)
		}
	}
	if err := s.opt.Fulfillment.CloseSession(ctx, ss.AppID, ss.RoomID, ss.ID); err != nil {
		fail(w, 503, "unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

// view 去掉只供服务端使用的冻结配置。
func view(v p.Snapshot, dup bool) map[string]any {
	if len(v.State) > 0 {
		var m map[string]json.RawMessage
		if json.Unmarshal(v.State, &m) == nil {
			if _, ok := m["_config"]; ok {
				delete(m, "_config")
				v.State, _ = json.Marshal(m)
			}
		}
	}
	return map[string]any{"room": v, "now": time.Now().UnixMilli(), "duplicate": dup}
}

func (s *Server) state(w http.ResponseWriter, r *http.Request, ss session) {
	v, err := s.opt.Store.Get(r.Context(), ss.GameKey)
	if err != nil {
		fail(w, 503, "unavailable")
		return
	}
	if since, err := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64); err == nil && since == v.Version {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	reply(w, 200, view(v, false))
}

var hostCommands = map[string]bool{"start": true, "next": true, "lock": true, "extend": true}

func (s *Server) command(w http.ResponseWriter, r *http.Request, ss session) {
	var in struct {
		ID     string `json:"id"`
		Kind   string `json:"kind"`
		Match  string `json:"match"`
		Round  int    `json:"round"`
		Rounds int    `json:"rounds"`
		Boost  int    `json:"boost"`
	}
	if !decode(w, r, 1024, &in) {
		return
	}
	if !p.ID.MatchString(in.ID) || strings.HasPrefix(in.ID, "tick-") || strings.HasPrefix(in.ID, "dy-") {
		fail(w, 400, "invalid_request")
		return
	}
	if !hostCommands[in.Kind] {
		fail(w, 403, "forbidden")
		return
	}
	c := p.Command{ID: in.ID, Kind: in.Kind, Match: in.Match, Round: in.Round, Rounds: in.Rounds, Boost: in.Boost}
	v, dup, err := s.opt.Store.Apply(r.Context(), ss.GameKey, 0, c, ss.app.Engine)
	if errors.Is(err, p.Invalid) {
		fail(w, 409, strings.TrimPrefix(err.Error(), "invalid command: "))
		return
	}
	if err != nil {
		s.opt.Logger.Printf("主播指令失败 app=%s %T", ss.app.Alias, err)
		fail(w, 503, "unavailable")
		return
	}
	reply(w, 200, view(v, dup))
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request, ss session) {
	c, err := s.opt.Fulfillment.Connect(r.Context(), ss.token)
	if err != nil {
		s.deliveryError(w, err)
		return
	}
	reply(w, 200, map[string]int64{"generation": c.Generation()})
}

func (s *Server) deliveryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fulfillment.ErrSession):
		fail(w, 401, "unauthorized")
	case errors.Is(err, fulfillment.ErrStaleConnection):
		fail(w, 409, "stale")
	case errors.Is(err, fulfillment.ErrReceiptOrder):
		fail(w, 409, "order")
	case errors.Is(err, fulfillment.ErrNotFound):
		fail(w, 404, "not_found")
	case errors.Is(err, fulfillment.ErrReceipt):
		fail(w, 400, "invalid_request")
	default:
		fail(w, 503, "unavailable")
	}
}

func (s *Server) events(w http.ResponseWriter, r *http.Request, ss session) {
	gen, err := strconv.ParseInt(r.URL.Query().Get("generation"), 10, 64)
	if err != nil || gen <= 0 {
		fail(w, 400, "invalid_request")
		return
	}
	conn := fulfillment.Resume(ss.Session, gen, false)
	if r.URL.Query().Get("replay") == "1" {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		conn = fulfillment.ResumeAt(ss.Session, gen, max(after, 0))
	}
	frames, err := s.opt.Fulfillment.Poll(r.Context(), conn)
	if err != nil {
		s.deliveryError(w, err)
		return
	}
	for i := range frames {
		// 客户端只需要确认事件，不需要观众的平台标识。
		frames[i].Event.SecOpenID, frames[i].Event.AudienceOpen = "", ""
	}
	if frames == nil {
		frames = []fulfillment.Frame{}
	}
	out := map[string]any{"events": frames}
	if cursor, more := conn.ReplayCursor(); more {
		out["replay_after"] = cursor
	}
	reply(w, 200, out)
}

// receipts 按顺序批量确认，避免逐条回执耗尽限流额度。
func (s *Server) receipts(w http.ResponseWriter, r *http.Request, ss session) {
	var in struct {
		Generation int64                 `json:"generation"`
		Receipts   []fulfillment.Receipt `json:"receipts"`
	}
	if !decode(w, r, 64<<10, &in) {
		return
	}
	if len(in.Receipts) == 0 || len(in.Receipts) > 200 {
		fail(w, 400, "invalid_request")
		return
	}
	conn := fulfillment.Resume(ss.Session, in.Generation, false)
	accepted := 0
	for _, rc := range in.Receipts {
		_, err := s.opt.Fulfillment.Ack(r.Context(), conn, rc)
		switch {
		case err == nil:
			accepted++
		case errors.Is(err, fulfillment.ErrReceiptOrder), errors.Is(err, fulfillment.ErrNotFound), errors.Is(err, fulfillment.ErrReceipt):
		default:
			s.deliveryError(w, err)
			return
		}
	}
	reply(w, 200, map[string]int{"accepted": accepted, "rejected": len(in.Receipts) - accepted})
}

func (s *Server) receipt(w http.ResponseWriter, r *http.Request, ss session) {
	var in struct {
		Generation int64 `json:"generation"`
		fulfillment.Receipt
	}
	if !decode(w, r, 1024, &in) {
		return
	}
	res, err := s.opt.Fulfillment.Ack(r.Context(), fulfillment.Resume(ss.Session, in.Generation, false), in.Receipt)
	if err != nil {
		s.deliveryError(w, err)
		return
	}
	reply(w, 200, res)
}

func cloudSource(h http.Header) bool {
	v := strings.Trim(strings.TrimSpace(h.Get("x-tt-source")), "[]")
	if v == "" {
		return false
	}
	for _, part := range strings.Split(v, ",") {
		switch strings.TrimSpace(part) {
		case "douyin-platform", "internal-callback":
		default:
			return false
		}
	}
	return true
}

func (s *Server) push(w http.ResponseWriter, r *http.Request) {
	a, ok := s.byID[r.PathValue("app")]
	if !ok {
		fail(w, 404, "not_found")
		return
	}
	if !s.callback.Allow(a.Alias) {
		fail(w, 429, "rate_limited")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 400, "invalid_request")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		fail(w, 413, "too_large")
		return
	}
	req := douyin.PushRequest{AppID: a.Douyin.AppID, Header: r.Header, Body: body}
	var res douyin.InboxResult
	if s.opt.CallbackMode == CallbackCloud {
		if !cloudSource(r.Header) {
			fail(w, 401, "unauthorized")
			return
		}
		res, _, err = s.registry.IngestVerified(req)
	} else {
		res, _, err = s.registry.Ingest(req)
	}
	if err != nil {
		code := douyin.StatusOf(err)
		if code >= 500 {
			s.opt.Logger.Printf("回调处理失败 app=%s room=%s", a.Alias, Mask(r.Header.Get("x-roomid")))
		}
		fail(w, code, http.StatusText(code))
		return
	}
	reply(w, 200, map[string]int{"accepted": res.Accepted, "duplicate": res.Duplicate})
}

// Timers 推进到期的玩法房间。
func (s *Server) Timers(ctx context.Context) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			rows, err := s.opt.Store.Due(ctx, time.Now().UnixMilli())
			if err != nil {
				if ctx.Err() == nil {
					s.opt.Logger.Println("扫描到期房间失败")
				}
				continue
			}
			for _, v := range rows {
				parts := strings.Split(v.Key, "/")
				if len(parts) != 3 {
					continue
				}
				a, ok := s.apps[parts[0]]
				if !ok || a.Game != parts[1] {
					continue
				}
				if _, _, err := s.opt.Store.Apply(ctx, v.Key, v.Version, p.Command{Kind: "tick", ID: fmt.Sprintf("tick-%d", v.Version)}, a.Engine); err != nil && ctx.Err() == nil {
					s.opt.Logger.Printf("定时推进失败 app=%s", a.Alias)
				}
			}
		}
	}
}

func (s *Server) follow(w http.ResponseWriter, r *http.Request, ss session) {
	if !ss.app.Douyin.Caps.Follow {
		fail(w, 403, "disabled")
		return
	}
	notice, at, err := s.opt.Fulfillment.FollowNotice(r.Context(), ss.ID)
	if err != nil {
		fail(w, 503, "unavailable")
		return
	}
	reply(w, 200, map[string]any{"notice": notice, "at": at})
}
