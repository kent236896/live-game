package prod

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"livegame/internal/douyin"
)

func TestTeamCallback(t *testing.T) {
	e := setup(t, CallbackSignature)
	token := e.login(t)
	a := e.srv.apps["arena"]
	a.Groups = Groups{"red1", "blue2"}
	a.Engine = stampStart(a.Engine)
	e.srv.apps["arena"] = a
	e.srv.byID["tt1"] = a
	type result struct {
		Code int `json:"errcode"`
		Data struct {
			Round  int64  `json:"round_id"`
			Status int    `json:"round_status"`
			Group  string `json:"group_id"`
			Joined int    `json:"user_group_status"`
		}
	}
	call := func(user, group, secret string, stamp int64) result {
		t.Helper()
		action, typ := "query", "user_group"
		if group != "" {
			action, typ = "select", "user_group_push"
		}
		raw, _ := json.Marshal(map[string]string{"app_id": "tt1", "room_id": "room-1", "open_id": user, "group_id": group, "nickname": "观众"})
		req := httptest.NewRequest("POST", "/douyin/apps/tt1/team/"+action, strings.NewReader(string(raw)))
		req.Header = douyin.Sample{RoomID: "room-1", MsgType: typ, Stamp: strconv.FormatInt(stamp, 10), Nonce: "nonce", Body: string(raw), Secret: secret}.Header()
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, req)
		var out result
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Body.String())
		}
		return out
	}
	now := time.Now().UnixMilli()
	if r := call("u", "", "push", now); r.Code != 0 || r.Data.Round != 0 || r.Data.Status != 2 {
		t.Fatal(r)
	}
	if w := e.do("POST", "/v1/command", token, map[string]any{"id": "g1", "kind": "start", "rounds": 6, "boost": 10}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	now = time.Now().UnixMilli()
	if r := call("u", "red1", "bad", now); r.Code != 40004 {
		t.Fatal(r)
	}
	if r := call("u", "red1", "push", now-5000); r.Code != 40001 {
		t.Fatal(r)
	}
	if r := call("u", "x", "push", now); r.Code != 40001 {
		t.Fatal(r)
	}
	one := call("u", "blue2", "push", now)
	if one.Code != 0 || one.Data.Group != "blue2" || one.Data.Status != 1 || one.Data.Round <= 0 {
		t.Fatal(one)
	}
	if r := call("u", "red1", "push", now); r != one {
		t.Fatal(r)
	}
	if r := call("u", "", "push", now); r.Data.Joined != 1 || r.Data.Group != "blue2" {
		t.Fatal(r)
	}
	if w := e.push("push", ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if r := call("open-user", "", "push", now); r.Data.Group != "red1" {
		t.Fatal(r)
	}
	for i := 0; i < 21; i++ {
		if r := call(strconv.Itoa(i), "red1", "push", now); r.Data.Group != "red1" {
			t.Fatal(r)
		}
	}
	if r := call("balanced", "red1", "push", now); r.Data.Group != "blue2" {
		t.Fatal(r)
	}
}
