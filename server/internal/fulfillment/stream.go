package fulfillment

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// StreamPath 是逐事件投递通道，独立于普通快照 WebSocket，默认不挂载。
const StreamPath = "/douyin/client/events"

type clientMsg struct {
	Type string `json:"type"`
	Receipt
}

type serverMsg struct {
	Type string `json:"type"`
	ReceiptResult
	Error string `json:"error,omitempty"`
}

// Stream 用 Authorization: Bearer 会话凭据认证。checkOrigin 为空时沿用同源检查。
func (s *Service) Stream(checkOrigin func(*http.Request) bool, interval time.Duration) http.Handler {
	if interval <= 0 {
		interval = 200 * time.Millisecond
	}
	up := websocket.Upgrader{CheckOrigin: checkOrigin}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		token, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if !websocket.IsWebSocketUpgrade(req) {
			http.Error(w, "upgrade required", http.StatusBadRequest)
			return
		}
		check := checkOrigin
		if check == nil {
			check = sameOrigin
		}
		if !check(req) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		conn, err := s.Connect(req.Context(), token)
		if errors.Is(err, ErrSession) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		ws, err := up.Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		s.serve(req.Context(), ws, conn, interval)
	})
}

func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o == "" || o == "http://"+r.Host || o == "https://"+r.Host
}

func (s *Service) serve(parent context.Context, ws *websocket.Conn, conn *Conn, interval time.Duration) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	wake := make(chan struct{}, 1)
	s.mu.Lock()
	s.waiters[conn.sessionID] = wake
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.waiters[conn.sessionID] == wake {
			delete(s.waiters, conn.sessionID)
		}
		s.mu.Unlock()
	}()

	in := make(chan clientMsg, 16)
	ws.SetReadLimit(1024)
	_ = ws.SetReadDeadline(time.Now().Add(40 * time.Second))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(40 * time.Second)) })
	go func() {
		defer cancel()
		for {
			var m clientMsg
			if err := ws.ReadJSON(&m); err != nil {
				return
			}
			_ = ws.SetReadDeadline(time.Now().Add(40 * time.Second))
			select {
			case in <- m:
			case <-ctx.Done():
				return
			}
		}
	}()
	write := func(v any) bool {
		_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return ws.WriteJSON(v) == nil
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		frames, err := s.Poll(ctx, conn)
		if err != nil {
			return
		}
		for _, f := range frames {
			if !write(f) {
				return
			}
		}
		if len(frames) >= s.opt.BatchSize {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-tick.C:
		case <-ping.C:
			if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(2*time.Second)) != nil {
				return
			}
		case m := <-in:
			out := serverMsg{Type: "receipt_result", ReceiptResult: ReceiptResult{BusinessID: m.BusinessID, Stage: m.Stage}}
			if m.Type != "receipt" {
				out.Error = "invalid"
			} else {
				res, err := s.Ack(ctx, conn, m.Receipt)
				switch {
				case err == nil:
					out.ReceiptResult = res
				case errors.Is(err, ErrSession), errors.Is(err, ErrStaleConnection):
					return
				case errors.Is(err, ErrReceiptOrder):
					out.Error = "order"
				case errors.Is(err, ErrNotFound):
					out.Error = "not_found"
				case errors.Is(err, ErrReceipt):
					out.Error = "invalid"
				default:
					out.Error = "unavailable"
				}
			}
			if !write(out) {
				return
			}
		}
	}
}

// Run 周期执行投递超时检查和上游上报。
func (s *Service) Run(ctx context.Context, interval time.Duration, onErr func(error)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.SweepDeliveries(ctx); err != nil && onErr != nil {
				onErr(err)
			}
			if s.reporter != nil {
				if _, err := s.ReportDue(ctx); err != nil && onErr != nil {
					onErr(err)
				}
			}
		}
	}
}
