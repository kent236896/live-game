package douyin

import "errors"

const (
	MsgComment  = "live_comment"
	MsgGift     = "live_gift"
	MsgLike     = "live_like"
	MsgFollow   = "live_follow"
	MsgFansclub = "live_fansclub"

	CallbackPath = "/douyin/apps/{app}/live_data"
)

var (
	ErrConfig          = errors.New("抖音接入配置无效")
	ErrSignature       = errors.New("推送签名无效")
	ErrApp             = errors.New("应用不匹配")
	ErrSession         = errors.New("直播会话无效")
	ErrPayload         = errors.New("推送字段无效")
	ErrDisabled        = errors.New("能力未开通")
	ErrConflict        = errors.New("同一消息 ID 对应不同内容")
	ErrStore           = errors.New("收件箱暂时不可用")
	ErrUnauthorizedAPI = errors.New("未经授权不向平台发请求")
)

// Capabilities 默认全部关闭。评论、礼物、点赞需在确认开通后显式打开。
type Capabilities struct {
	Comment   bool
	Gift      bool
	Like      bool
	Fansclub  bool
	Follow    bool
	Avatar    bool
	LuckyCube bool
}

type AppConfig struct {
	AppID      string
	PushSecret string
	Caps       Capabilities
}

type Session struct {
	AppID        string
	RoomID       string
	AnchorOpenID string
	Active       bool
}

// Event 保留官方原始字符串 ID，不套用本地模拟 ID 规则。
type Event struct {
	AppID        string
	RoomID       string
	MsgType      string
	MsgID        string
	SecOpenID    string
	Nickname     string
	AvatarURL    string
	Content      string
	SecGiftID    string
	MagicGiftID  string
	GiftNum      int64
	GiftValue    int64
	LikeNum      int64
	Count        int64
	Timestamp    int64
	Test         bool
	AudienceOpen string
	FollowAction int64
	FollowTarget string
	FollowName   string
	FansReason   int64
	FansLevel    int64
	BodyHash     string
}

type InboxResult struct {
	Accepted  int
	Duplicate int
}
