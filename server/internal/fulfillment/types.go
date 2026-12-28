// Package fulfillment 实现平台事件的事务发件箱、逐事件投递和两阶段履约上报。
package fulfillment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"time"

	"livegame/internal/douyin"
)

var (
	ErrNotFound         = errors.New("记录不存在")
	ErrSession          = errors.New("履约会话无效")
	ErrStaleConnection  = errors.New("连接已被新连接取代")
	ErrReceipt          = errors.New("回执无效")
	ErrReceiptOrder     = errors.New("须先确认接收")
	ErrReporterDisabled = errors.New("上游履约上报未启用")
	ErrLeaseLost        = errors.New("上报租约已失效")
)

const (
	AckReceived  int64 = 1
	AckProcessed int64 = 2

	StageReceived  = "received"
	StageProcessed = "processed"
)

// 业务入账结果。
const (
	BizApplied  = "applied"
	BizIgnored  = "ignored"
	BizRejected = "rejected"
)

const (
	DeliveryPending   = "pending"
	DeliveryReceived  = "received"
	DeliveryProcessed = "processed"
	DeliveryReview    = "review"
	DeliveryClosed    = "closed"
)

const (
	ReportBlocked   = "blocked"
	ReportWaiting   = "waiting"
	ReportPending   = "pending"
	ReportInflight  = "inflight"
	ReportSucceeded = "succeeded"
	ReportReview    = "review"
	ReportClosed    = "closed"
)

const (
	ReviewOpen     = "open"
	ReviewResolved = "resolved"
)

// 失败分类。
const (
	FailTimeout      = "timeout"
	FailTransient    = "transient"
	FailAuth         = "auth"
	FailPermanent    = "permanent"
	FailUpstream     = "upstream_rejected"
	FailUnknown      = "unknown"
	FailDelivery     = "delivery_timeout"
	FailBusiness     = "business_rejected"
	FailSessionEnded = "session_ended"
)

type Clock interface{ Now() time.Time }

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

// Room 是某个应用直播间的当前会话槽位，也是该房间履约写入的串行锁。
type Room struct {
	ID        string `gorm:"primaryKey;size:64"`
	AppID     string `gorm:"type:text"`
	RoomID    string `gorm:"type:text"`
	SessionID string `gorm:"size:64"`
}

func (Room) TableName() string { return "lg_fulfill_rooms" }

type Session struct {
	ID         string `gorm:"primaryKey;size:64"`
	RoomKey    string `gorm:"size:64;index"`
	AppID      string `gorm:"type:text"`
	RoomID     string `gorm:"type:text"`
	GameKey    string `gorm:"size:150"`
	TokenHash  string `gorm:"size:64;uniqueIndex"`
	Active     bool
	Generation int64
	Seq        int64
	CreatedAt  int64 `gorm:"autoCreateTime:false"`
	ClosedAt   int64
}

func (Session) TableName() string { return "lg_fulfill_sessions" }

// Event 是平台事件去重记录。
type Event struct {
	ID          string `gorm:"primaryKey;size:64"`
	RoomKey     string `gorm:"size:64;index"`
	SessionID   string `gorm:"size:64;index"`
	AppID       string `gorm:"type:text"`
	RoomID      string `gorm:"type:text"`
	MsgType     string `gorm:"size:32"`
	MsgID       string `gorm:"type:text"`
	Fingerprint string `gorm:"size:64"`
	Payload     []byte `gorm:"type:mediumblob"`
	Business    string `gorm:"size:16"`
	Reason      string `gorm:"size:255"`
	GameVersion int64
	ReceivedAt  int64
}

func (Event) TableName() string { return "lg_platform_events" }

// Delivery 是逐事件投递记录。
type Delivery struct {
	ID                string `gorm:"primaryKey;size:64"`
	RoomKey           string `gorm:"size:64"`
	SessionID         string `gorm:"size:64;index:idx_delivery_session,priority:1"`
	Seq               int64  `gorm:"index:idx_delivery_session,priority:2"`
	State             string `gorm:"size:16;index"`
	Attempts          int
	NextAt            int64
	DeadlineAt        int64
	ReceivedAt        int64
	ReceivedClientAt  int64
	ProcessedAt       int64
	ProcessedClientAt int64
}

func (Delivery) TableName() string { return "lg_deliveries" }

// Report 是待上报的履约记录。
type Report struct {
	ID         string `gorm:"primaryKey;size:72"`
	EventID    string `gorm:"size:64;index"`
	RoomKey    string `gorm:"size:64"`
	SessionID  string `gorm:"size:64"`
	AckType    int64
	State      string `gorm:"size:16;index:idx_report_due,priority:1"`
	NextAt     int64  `gorm:"index:idx_report_due,priority:2"`
	ClientTime int64
	Attempts   int
	LeaseOwner string `gorm:"size:64"`
	LeaseUntil int64
	LastFail   string `gorm:"size:32"`
	LastCode   string `gorm:"size:32"`
	DoneAt     int64
}

func (Report) TableName() string { return "lg_ack_reports" }

// Review 是人工核对记录。
type Review struct {
	ID         string `gorm:"primaryKey;size:128"`
	EventID    string `gorm:"size:64;index"`
	RoomKey    string `gorm:"size:64"`
	AppID      string `gorm:"type:text"`
	Category   string `gorm:"size:32"`
	Subject    string `gorm:"size:72"`
	Detail     string `gorm:"size:255"`
	State      string `gorm:"size:16;index"`
	CreatedAt  int64  `gorm:"autoCreateTime:false"`
	ResolvedAt int64
	Resolution string `gorm:"size:32"`
	Operator   string `gorm:"size:64"`
	Note       string `gorm:"size:255"`
}

func (Review) TableName() string { return "lg_fulfill_reviews" }

// Payload 保留官方原始标识与数量。gift_num 原样保存，不推断单刷或组刷。
type Payload struct {
	FollowAction int64  `json:"user_follow_action,omitempty"`
	FollowTarget string `json:"follow_sec_openid,omitempty"`
	FollowName   string `json:"follow_nickname,omitempty"`
	MsgType      string `json:"msg_type"`
	MsgID        string `json:"msg_id"`
	SecOpenID    string `json:"sec_openid"`
	Nickname     string `json:"nickname,omitempty"`
	Content      string `json:"content,omitempty"`
	SecGiftID    string `json:"sec_gift_id,omitempty"`
	MagicGiftID  string `json:"sec_magic_gift_id,omitempty"`
	GiftNum      int64  `json:"gift_num,omitempty"`
	GiftValue    int64  `json:"gift_value,omitempty"`
	LikeNum      int64  `json:"like_num,omitempty"`
	AudienceOpen string `json:"audience_sec_open_id,omitempty"`
	Timestamp    int64  `json:"timestamp"`
	Test         bool   `json:"test,omitempty"`
}

func payloadOf(ev douyin.Event) Payload {
	return Payload{FollowAction: ev.FollowAction, FollowTarget: ev.FollowTarget, FollowName: ev.FollowName,
		MsgType: ev.MsgType, MsgID: ev.MsgID, SecOpenID: ev.SecOpenID, Nickname: ev.Nickname,
		Content: ev.Content, SecGiftID: ev.SecGiftID, MagicGiftID: ev.MagicGiftID,
		GiftNum: ev.GiftNum, GiftValue: ev.GiftValue, LikeNum: ev.LikeNum,
		AudienceOpen: ev.AudienceOpen, Timestamp: ev.Timestamp, Test: ev.Test,
	}
}

func digest(parts ...string) string {
	h := sha256.New()
	for _, s := range parts {
		_, _ = io.WriteString(h, strconv.Itoa(len(s))+":"+s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// BusinessID 是平台事件的稳定业务标识，不随会话或重试变化。
func BusinessID(appID, roomID, msgType, msgID string) string {
	return digest("douyin", appID, roomID, msgType, msgID)
}

func roomKey(appID, roomID string) string { return digest("room", appID, roomID) }

func reportID(eventID string, ackType int64) string {
	return eventID + ":" + strconv.FormatInt(ackType, 10)
}

func fingerprint(pl Payload) (string, []byte) {
	b, _ := json.Marshal(pl)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), b
}

// Supported 仅包含官方履约接口 data.msg_type 列出的类型。
func Supported(msgType string) bool {
	switch msgType {
	case douyin.MsgGift, douyin.MsgComment, douyin.MsgLike:
		return true
	}
	return false
}

// Status 区分四个阶段。
type Status struct {
	BusinessID        string
	PlatformReceived  bool
	Business          string
	ClientReceived    bool
	VisualProcessed   bool
	UpstreamReceived  string
	UpstreamProcessed string
	Fulfilled         bool
}
