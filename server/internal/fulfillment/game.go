package fulfillment

import (
	"encoding/json"
	"errors"
	"strings"

	"livegame/internal/douyin"
	p "livegame/internal/platform"
)

const (
	MaxGiftNum = 1000
	MaxLikeNum = 100000
)

// Outcome 是一次玩法入账结果。
type Outcome struct {
	Business string
	Reason   string
	Command  p.Command
	Result   p.Result
}

// Game 把平台事件映射为玩法变更。
type Game interface {
	Apply(state json.RawMessage, id string, ev douyin.Event, elapsed int64) (Outcome, error)
}

// OfficialGifts 来自直播玩法礼物互动能力页，保持官方原串。
var OfficialGifts = map[string]string{
	"n1/Dg1905sj1FyoBlQBvmbaDZFBNaKuKZH6zxHkv8Lg5x2cRfrKUTb8gzMs=": "仙女棒",
	"PJ0FFeaDzXUreuUBZH6Hs+b56Jh0tQjrq0bIrrlZmv13GSAL9Q1hf59fjGk=": "甜甜圈",
	"IkkadLfz7O/a5UR45p/OOCCG6ewAWVbsuzR/Z+v1v76CBU+mTG/wPjqdpfg=": "能量电池",
	"YbLESoUj053FWVYPWUNOAtp4FYnb+/eZbyrLi7ndArVFz14rivgxf0cFrKs=": "派对话筒",
	"pGLo7HKNk1i4djkicmJXf6iWEyd+pfPBjbsHmd3WcX0Ierm2UdnRR7UINvI=": "神秘空投",
}

// EngineGame 适配现有玩法引擎。Gifts 为空时不接受礼物。
type EngineGame struct {
	Engine p.Engine
	Gifts  map[string]string
	Likes  bool
}

func (g EngineGame) Apply(state json.RawMessage, id string, ev douyin.Event, elapsed int64) (Outcome, error) {
	fail := func(reason string) (Outcome, error) {
		if ev.MsgType == douyin.MsgGift {
			return Outcome{Business: BizRejected, Reason: reason}, nil
		}
		return Outcome{Business: BizIgnored, Reason: reason}, nil
	}
	var cur struct {
		Match string `json:"match"`
		Round int    `json:"round"`
	}
	if len(state) == 0 || json.Unmarshal(state, &cur) != nil || cur.Match == "" {
		return fail("尚未开局")
	}
	name := []rune(strings.TrimSpace(ev.Nickname))
	if len(name) == 0 {
		name = []rune("观众")
	}
	c := p.Command{
		ID: "dy-" + id[:40], Match: cur.Match, Round: cur.Round,
		UID: "dy" + digest("uid", ev.AppID, ev.SecOpenID)[:32], Name: string(name[:min(len(name), 16)]),
	}
	switch ev.MsgType {
	case douyin.MsgGift:
		gift, ok := g.Gifts[ev.SecGiftID]
		if !ok {
			return fail("未映射的礼物")
		}
		if ev.MagicGiftID != "" {
			return fail("幸运魔方规则未确认")
		}
		if ev.GiftNum < 1 || ev.GiftNum > MaxGiftNum {
			return fail("礼物数量超出范围")
		}
		c.Kind, c.Text, c.Count = "gift_batch", gift, int(ev.GiftNum)
	case douyin.MsgLike:
		if !g.Likes {
			return fail("玩法不接受点赞")
		}
		if ev.LikeNum < 1 || ev.LikeNum > MaxLikeNum {
			return fail("点赞数量超出范围")
		}
		c.Kind, c.Count = "like_batch", int(ev.LikeNum)
	case douyin.MsgComment:
		text := strings.TrimSpace(ev.Content)
		if text == "" || len(text) > 64 {
			return fail("非玩法指令")
		}
		c.Kind, c.Text = "comment", text
	default:
		return fail("不支持的消息类型")
	}
	r, err := g.Engine(state, c, elapsed)
	if errors.Is(err, p.Invalid) {
		return fail(r.Error)
	}
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{Business: BizApplied, Command: c, Result: r}, nil
}
