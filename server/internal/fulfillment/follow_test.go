package fulfillment

import (
	"context"
	"errors"
	"testing"
	"time"

	"livegame/internal/douyin"
	"livegame/internal/wuxing"
)

func TestFollowIndependentOfMatchAndAck(t *testing.T) {
	ctx := context.Background()
	clock := &fakeClock{}
	clock.ms.Store(1700000000000)
	repo := NewMemoryRepo()
	svc, err := NewService(repo, map[string]Game{"app": EngineGame{Engine: wuxing.Step}}, nil, Options{Clock: clock, Follow: true})
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.OpenSession(ctx, douyin.Session{AppID: "app", RoomID: "room", AnchorOpenID: "host", Active: true}, "key")
	if err != nil {
		t.Fatal(err)
	}
	ev := douyin.Event{MsgType: douyin.MsgFollow, AppID: "app", RoomID: "room", MsgID: "f1", SecOpenID: "viewer", Nickname: "小白", FollowTarget: "host", FollowAction: 1, Timestamp: 100}
	send := func(want bool) {
		t.Helper()
		dup, err := svc.Ingest(ctx, ev)
		if err != nil || dup != want {
			t.Fatal(err, dup)
		}
	}
	notice := func(want string) {
		t.Helper()
		msg, _, err := svc.FollowNotice(ctx, id)
		if err != nil || msg != want {
			t.Fatalf("got %s, %v", msg, err)
		}
	}
	send(false)
	send(true)
	notice("小白 点亮了星火")
	clock.Advance(4 * time.Second)
	ev.MsgID = "f2"
	ev.Timestamp = 101
	ev.FollowAction = 2
	send(false)
	notice("")
	ev.MsgID = "f3"
	ev.Timestamp = 99
	ev.FollowAction = 1
	send(false)
	notice("")
	ev.MsgID = "f4"
	ev.Timestamp = 102
	send(false)
	notice("")
	clock.Advance(time.Minute)
	ev.MsgID = "f5"
	ev.Timestamp = 103
	ev.SecOpenID = "host"
	ev.FollowTarget = "viewer"
	ev.FollowName = "小白"
	ev.FollowAction = 3
	send(false)
	notice("小白 点亮双星")
	ev.MsgID = "f6"
	ev.SecOpenID = "stranger"
	if _, err := svc.Ingest(ctx, ev); !errors.Is(err, douyin.ErrPayload) {
		t.Fatal(err)
	}
	if len(repo.state.reports) != 0 || len(repo.state.deliveries) != 0 || len(repo.state.games) != 0 {
		t.Fatal("unexpected scoring or ACK")
	}
}
