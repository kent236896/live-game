package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	p "livegame/internal/platform"
	"livegame/internal/storage"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Service struct {
	Store   *storage.Store
	Apps    map[string]string
	Engines p.Registry
	// AppEngines 为启用后台配置的应用提供冻结配置的引擎。
	AppEngines map[string]p.Engine
	// OnTick 可选，记录定时推进相对到期时间的延迟，仅供测量。
	OnTick   func(time.Duration)
	mu       sync.Mutex
	watchers map[string]map[chan struct{}]bool
}

func (s *Service) engine(app string) p.Engine {
	if e := s.AppEngines[app]; e != nil {
		return e
	}
	return s.Engines[s.Apps[app]]
}

func (s *Service) notify(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.watchers[key] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (s *Service) changed(key string) {
	s.notify(key)
	if err := s.Store.Publish(key); err != nil {
		log.Println("Redis 通知不可用，等待客户端校准")
	}
}
func (s *Service) Timers(ctx context.Context) {
	go s.Store.Listen(ctx, s.notify)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rows, e := s.Store.Due(ctx, time.Now().UnixMilli())
			if e != nil {
				log.Println("扫描到期房间失败，请检查迁移和连接")
				continue
			}
			for _, v := range rows {
				a := strings.Split(v.Key, "/")
				if len(a) != 3 || s.Apps[a[0]] != a[1] {
					continue
				}
				_, dup, err := s.Store.Apply(ctx, v.Key, v.Version, p.Command{Kind: "tick", ID: fmt.Sprintf("tick-%d", v.Version)}, s.engine(a[0]))
				if err != nil {
					log.Println("定时推进失败", v.Key)
				} else if !dup {
					if s.OnTick != nil {
						s.OnTick(time.Duration(time.Now().UnixMilli()-v.Due) * time.Millisecond)
					}
					s.changed(v.Key)
				}
			}
		}
	}
}
func allowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin == "" || origin == "http://127.0.0.1:5173" || origin == "http://localhost:5173"
}
func (s *Service) Routes() http.Handler {
	s.watchers = make(map[string]map[chan struct{}]bool)
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(func(c *gin.Context) {
		h := c.Request.Host
		if !allowed(c.Request) || (h != "127.0.0.1:8787" && h != "localhost:8787" && h != "127.0.0.1:5173" && h != "localhost:5173") {
			c.AbortWithStatus(403)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	r.GET("/api/info", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		c.JSON(200, gin.H{"apps": s.Apps, "mode": s.Store.Mode(), "healthy": s.Store.Check(ctx) == nil, "simulator": true})
	})
	group := r.Group("/api/rooms/:app/:room")
	group.Use(func(c *gin.Context) {
		a, room := c.Param("app"), c.Param("room")
		game, ok := s.Apps[a]
		if !ok || !p.ID.MatchString(room) {
			c.AbortWithStatusJSON(404, gin.H{"error": "应用或房间无效"})
			return
		}
		c.Set("key", a+"/"+game+"/"+room)
		c.Next()
	})
	group.GET("/state", func(c *gin.Context) {
		v, e := s.Store.Get(c.Request.Context(), c.GetString("key"))
		if e != nil {
			c.JSON(503, gin.H{"error": "读库失败，请检查迁移"})
			return
		}
		c.JSON(200, packet(v, false))
	})
	group.GET("/ws", s.stream)
	group.POST("/events", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		var cmd p.Command
		d := json.NewDecoder(c.Request.Body)
		d.DisallowUnknownFields()
		if c.ContentType() != "application/json" || d.Decode(&cmd) != nil || !p.ID.MatchString(cmd.ID) || strings.HasPrefix(cmd.ID, "tick-") || cmd.Kind == "tick" || strings.HasSuffix(cmd.Kind, "_batch") || len(cmd.Kind) > 16 || len(cmd.Text) > 64 || utf8.RuneCountInString(cmd.Name) > 16 || cmd.UID != "" && !p.ID.MatchString(cmd.UID) {
			c.JSON(400, gin.H{"error": "请求字段无效"})
			return
		}
		key := c.GetString("key")
		v, dup, e := s.Store.Apply(c.Request.Context(), key, 0, cmd, s.engine(c.Param("app")))
		if errors.Is(e, p.Invalid) {
			c.JSON(409, gin.H{"error": strings.TrimPrefix(e.Error(), "invalid command: ")})
			return
		}
		if e != nil {
			log.Printf("处理事件失败 %T", e)
			c.JSON(503, gin.H{"error": "存储或规则异常，请检查服务端"})
			return
		}
		if !dup {
			s.changed(key)
		}
		c.JSON(200, packet(v, dup))
	})
	return r
}
func packet(v p.Snapshot, dup bool) gin.H {
	return gin.H{"room": v, "now": time.Now().UnixMilli(), "duplicate": dup}
}
func (s *Service) stream(c *gin.Context) {
	key := c.GetString("key")
	up := websocket.Upgrader{CheckOrigin: allowed}
	w, err := up.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer w.Close()
	wake := make(chan struct{}, 1)
	s.mu.Lock()
	if s.watchers[key] == nil {
		s.watchers[key] = map[chan struct{}]bool{}
	}
	s.watchers[key][wake] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers[key], wake)
		if len(s.watchers[key]) == 0 {
			delete(s.watchers, key)
		}
	}()
	done := make(chan struct{})
	w.SetReadLimit(128)
	w.SetReadDeadline(time.Now().Add(36 * time.Second))
	w.SetPongHandler(func(string) error { return w.SetReadDeadline(time.Now().Add(36 * time.Second)) })
	go func() {
		defer close(done)
		for {
			if _, _, err := w.ReadMessage(); err != nil {
				return
			}
		}
	}()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var last int64 = -1
	for {
		v, e := s.Store.Get(c.Request.Context(), key)
		if e != nil {
			return
		}
		if v.Version > last {
			w.SetWriteDeadline(time.Now().Add(4 * time.Second))
			if w.WriteJSON(packet(v, false)) != nil {
				return
			}
			last = v.Version
		}
		select {
		case <-done:
			return
		case <-wake:
		case <-ticker.C:
			if w.WriteControl(websocket.PingMessage, nil, time.Now().Add(2*time.Second)) != nil {
				return
			}
		}
	}
}
