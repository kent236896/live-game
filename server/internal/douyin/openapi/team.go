package openapi

import (
	"context"
	"strconv"

	sdk "github.com/bytedance/douyin-openapi-sdk-go/client"

	"livegame/internal/douyin"
)

type TeamUpdate struct {
	AppID   string `json:"app_id"`
	RoomID  string `json:"room_id"`
	RoundID int64  `json:"round_id"`
	Anchor  string `json:"anchor_open_id,omitempty"`
	Start   int64  `json:"start_time,omitempty"`
	End     int64  `json:"end_time,omitempty"`
	Status  int    `json:"status,omitempty"`
	User    string `json:"open_id,omitempty"`
	Group   string `json:"group_id,omitempty"`
}

type teamAPI interface {
	RoundSyncStatus(*sdk.RoundSyncStatusRequest) (*sdk.RoundSyncStatusResponse, error)
	UploadUserGroupInfo(*sdk.UploadUserGroupInfoRequest) (*sdk.UploadUserGroupInfoResponse, error)
}

var _ teamAPI = (*sdk.Client)(nil)

func (c *Client) SendTeam(ctx context.Context, u TeamUpdate) error {
	if u.RoomID == "" || u.RoundID <= 0 || u.AppID == "" {
		return douyin.ErrPayload
	}
	path := "/api/gaming_con/round/sync_status"
	switch u.Status {
	case 0:
		if u.User == "" || u.Group == "" || u.Anchor != "" || u.Start != 0 || u.End != 0 {
			return douyin.ErrPayload
		}
		path = "/api/gaming_con/round/upload_user_group_info"
	case 1, 2:
		if u.Anchor == "" || u.Start <= 0 || u.User != "" || u.Group != "" || (u.Status == 2 && u.End < u.Start) || (u.Status == 1 && u.End != 0) {
			return douyin.ErrPayload
		}
	default:
		return douyin.ErrPayload
	}
	cr, err := c.cred(ctx, u.AppID)
	if err != nil {
		return err
	}
	if cr.Managed {
		return c.cloudCall(ctx, u.AppID, "POST", path, nil, u, nil)
	}
	api, ok := c.api.(teamAPI)
	if !ok {
		return ErrUpstream
	}
	token := cr.Token.Reveal()
	var code *int64
	if u.Status == 0 {
		resp, err := api.UploadUserGroupInfo(&sdk.UploadUserGroupInfoRequest{AppId: &u.AppID, RoomId: &u.RoomID, RoundId: &u.RoundID, GroupId: &u.Group, OpenId: &u.User, AccessToken: &token})
		if err != nil {
			return sanitize(err)
		}
		if resp != nil {
			code = resp.ErrNo
		}
	} else {
		req := &sdk.RoundSyncStatusRequest{AppId: &u.AppID, RoomId: &u.RoomID, RoundId: &u.RoundID, AnchorOpenId: &u.Anchor, StartTime: &u.Start, Status: &u.Status, AccessToken: &token}
		if u.Status == 2 {
			req.EndTime = &u.End
		}
		resp, err := api.RoundSyncStatus(req)
		if err != nil {
			return sanitize(err)
		}
		if resp != nil {
			code = resp.ErrNo
		}
	}
	if code == nil {
		return ErrUpstream
	}
	if *code != 0 {
		return &UpstreamError{Code: strconv.FormatInt(*code, 10)}
	}
	return nil
}
