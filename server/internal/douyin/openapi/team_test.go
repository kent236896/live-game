package openapi

import (
	"context"
	"testing"

	sdk "github.com/bytedance/douyin-openapi-sdk-go/client"

	"livegame/internal/douyin/credential"
)

type teamStub struct {
	fakeSDK
	status, group int
}

func (s *teamStub) RoundSyncStatus(r *sdk.RoundSyncStatusRequest) (*sdk.RoundSyncStatusResponse, error) {
	if r.AccessToken != nil && *r.RoundId == 98 && *r.AnchorOpenId == "anchor" {
		s.status += *r.Status
	}
	return &sdk.RoundSyncStatusResponse{ErrNo: new(int64)}, nil
}

func (s *teamStub) UploadUserGroupInfo(r *sdk.UploadUserGroupInfoRequest) (*sdk.UploadUserGroupInfoResponse, error) {
	if *r.GroupId == "red" && *r.OpenId == "user" && *r.RoundId == 98 {
		s.group++
	}
	return &sdk.UploadUserGroupInfoResponse{ErrNo: new(int64)}, nil
}

func TestTeamSDK(t *testing.T) {
	f := &teamStub{}
	c := Client{cfg: credential.Config{Mode: credential.ModeSelf, Environment: "test"}, provider: fixed{credential.NewSecret(randomHex())}, api: f}
	u := TeamUpdate{AppID: "ttA", RoomID: "1", RoundID: 98}
	ctx := context.Background()
	if c.SendTeam(ctx, u) == nil {
		t.Fatal("accepted empty membership")
	}
	g := u
	g.User = "user"
	g.Group = "red"
	u.Anchor = "anchor"
	u.Start = 123
	u.Status = 1
	end := u
	end.Status = 2
	end.End = 145
	for _, v := range []TeamUpdate{u, g, end} {
		if err := c.SendTeam(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	if f.status != 3 || f.group != 1 {
		t.Fatal("missing request")
	}
}
