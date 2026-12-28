package prod

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"livegame/internal/douyin"
	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
)

type Groups struct {
	Red  string `json:"red"`
	Blue string `json:"blue"`
}

func (g Groups) ID(side int) string {
	if side == 0 {
		return g.Red
	}
	if side == 1 {
		return g.Blue
	}
	return ""
}

func (g Groups) Valid() bool {
	return strings.TrimSpace(g.Red) != "" && strings.TrimSpace(g.Blue) != "" && g.Red != g.Blue
}

func (s *Server) team(w http.ResponseWriter, r *http.Request) {
	fail := func(code int) { reply(w, 200, map[string]any{"errcode": code, "errmsg": "request rejected"}) }
	a, ok := s.byID[r.PathValue("app")]
	if !ok || a.Game != "wuxing" || !a.Groups.Valid() {
		fail(40001)
		return
	}
	typ := "user_group"
	push := r.PathValue("action") == "select"
	if push {
		typ = "user_group_push"
	} else if r.PathValue("action") != "query" {
		fail(40001)
		return
	}
	if !s.callback.Allow(a.Alias + "/" + typ) {
		fail(4014034)
		return
	}
	h := r.Header
	media, _, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil || media != "application/json" || h.Get("x-msg-type") != typ {
		fail(40001)
		return
	}
	for _, k := range []string{"x-roomid", "x-timestamp", "x-msg-type", "x-nonce-str", "x-signature"} {
		if len(h.Values(k)) != 1 || strings.Contains(h.Get(k), "&") {
			fail(40004)
			return
		}
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
	if err != nil {
		fail(40001)
		return
	}
	if a.Douyin.PushSecret == "unused-cloud-callback" || douyin.VerifyPushSignature(h, raw, a.Douyin.PushSecret) != nil || (s.opt.CallbackMode == CallbackCloud && !cloudSource(h)) {
		fail(40004)
		return
	}
	stamp, err := strconv.ParseInt(h.Get("x-timestamp"), 10, 64)
	now := time.Now().UnixMilli()
	if err != nil || stamp < now-60000 || stamp > now+5000 {
		fail(40004)
		return
	}
	var in struct {
		App   string `json:"app_id"`
		Room  string `json:"room_id"`
		User  string `json:"open_id"`
		Group string `json:"group_id"`
		Name  string `json:"nickname"`
	}
	if json.Unmarshal(raw, &in) != nil || in.App != a.Douyin.AppID || in.Room != h.Get("x-roomid") || strings.TrimSpace(in.User) == "" {
		fail(40001)
		return
	}
	choice := ""
	if push {
		switch in.Group {
		case a.Groups.Red:
			choice = "红"
		case a.Groups.Blue:
			choice = "蓝"
		default:
			fail(40001)
			return
		}
	}
	v, key, err := s.opt.Fulfillment.Team(r.Context(), in.App, in.Room, in.User, in.Name, choice, stamp)
	if errors.Is(err, fulfillment.ErrSession) || errors.Is(err, douyin.ErrPayload) {
		fail(40001)
		return
	}
	if err != nil {
		fail(1)
		return
	}
	status := 1
	if v.Match == "" || v.Phase == "over" {
		status = 2
	}
	group := a.Groups.ID(v.Side(in.App, in.User))
	data := map[string]any{"round_id": v.RoundID(key), "round_status": status, "group_id": group}
	if !push {
		joined := 0
		if group != "" {
			joined = 1
		}
		data["user_group_status"] = joined
	}
	reply(w, 200, map[string]any{"errcode": 0, "errmsg": "success", "data": data})
}

// stampStart 仅扩展选队应用的开局状态。旧局允许查询，下一局开始后开放选队。
func stampStart(engine p.Engine) p.Engine {
	return func(state json.RawMessage, c p.Command, dt int64) (p.Result, error) {
		start := time.Now().UnixMilli()
		out, err := engine(state, c, dt)
		if err != nil || c.Kind != "start" {
			return out, err
		}
		var m map[string]json.RawMessage
		if err = json.Unmarshal(out.State, &m); err != nil {
			return out, err
		}
		m["teamStart"], _ = json.Marshal(start)
		out.State, err = json.Marshal(m)
		return out, err
	}
}
