package douyin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func ParsePayload(msgType string, raw []byte, caps Capabilities) ([]Event, error) {
	if !caps.Allows(msgType) {
		return nil, fmt.Errorf("%w: %s", ErrDisabled, msgType)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var rows []map[string]any
	if err := dec.Decode(&rows); err != nil {
		return nil, fmt.Errorf("%w: body 须为 JSON 数组", ErrPayload)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w: 空消息列表", ErrPayload)
	}
	out := make([]Event, 0, len(rows))
	for i, row := range rows {
		ev, err := parseRow(msgType, row, caps)
		if err != nil {
			return nil, fmt.Errorf("%w: 第 %d 条 %s", err, i+1, err.Error())
		}
		out = append(out, ev)
	}
	return out, nil
}

func parseRow(msgType string, row map[string]any, caps Capabilities) (Event, error) {
	msgID, err := requireString(row, "msg_id")
	if err != nil {
		return Event{}, err
	}
	openID, err := requireString(row, "sec_openid")
	if err != nil {
		return Event{}, err
	}
	ts, err := requireInt(row, "timestamp")
	if err != nil {
		return Event{}, err
	}
	ev := Event{
		MsgType:   msgType,
		MsgID:     msgID,
		SecOpenID: openID,
		Nickname:  optionalString(row, "nickname"),
		Timestamp: ts,
	}
	if caps.Avatar {
		ev.AvatarURL = optionalString(row, "avatar_url")
	}
	switch msgType {
	case MsgComment:
		content, err := requireString(row, "content")
		if err != nil {
			return Event{}, err
		}
		ev.Content = content
		ev.Count = 1
	case MsgLike:
		n, err := requirePositive(row, "like_num")
		if err != nil {
			return Event{}, err
		}
		ev.LikeNum = n
		ev.Count = n
	case MsgGift:
		giftID, err := requireString(row, "sec_gift_id")
		if err != nil {
			return Event{}, err
		}
		n, err := requirePositive(row, "gift_num")
		if err != nil {
			return Event{}, err
		}
		ev.SecGiftID = giftID
		ev.GiftNum = n
		ev.Count = n
		if v, ok, err := optionalInt(row, "gift_value"); err != nil {
			return Event{}, err
		} else if ok {
			ev.GiftValue = v
		}
		ev.Test = optionalBool(row, "test")
		ev.AudienceOpen = optionalString(row, "audience_sec_open_id")
		magic := optionalString(row, "sec_magic_gift_id")
		if magic != "" && !caps.LuckyCube {
			return Event{}, fmt.Errorf("%w: 幸运魔方", ErrDisabled)
		}
		ev.MagicGiftID = magic
	case MsgFollow:
		target, err := requireString(row, "follow_sec_openid")
		if err != nil {
			return Event{}, err
		}
		action, err := requireInt(row, "user_follow_action")
		if err != nil || action < 1 || action > 3 || target == openID || ts <= 0 {
			return Event{}, ErrPayload
		}
		ev.FollowTarget, ev.FollowName, ev.FollowAction = target, optionalString(row, "follow_nickname"), action
		ev.Count = 1
	case MsgFansclub:
		if v, ok, err := optionalInt(row, "fansclub_reason_type"); err != nil {
			return Event{}, err
		} else if ok {
			ev.FansReason = v
		}
		if v, ok, err := optionalInt(row, "fansclub_level"); err != nil {
			return Event{}, err
		} else if ok {
			ev.FansLevel = v
		}
		ev.Count = 1
	default:
		return Event{}, fmt.Errorf("%w: 未知消息类型", ErrPayload)
	}
	return ev, nil
}

func requireString(row map[string]any, key string) (string, error) {
	s := optionalString(row, key)
	if s == "" {
		return "", fmt.Errorf("%w: 缺少 %s", ErrPayload, key)
	}
	return s, nil
}

func optionalString(row map[string]any, key string) string {
	v, ok := row[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	default:
		return ""
	}
}

func requireInt(row map[string]any, key string) (int64, error) {
	n, ok, err := optionalInt(row, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, fmt.Errorf("%w: 缺少 %s", ErrPayload, key)
	}
	return n, nil
}

func requirePositive(row map[string]any, key string) (int64, error) {
	n, err := requireInt(row, key)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, fmt.Errorf("%w: %s 须为正整数", ErrPayload, key)
	}
	return n, nil
}

func optionalInt(row map[string]any, key string) (int64, bool, error) {
	v, ok := row[key]
	if !ok || v == nil {
		return 0, false, nil
	}
	switch t := v.(type) {
	case json.Number:
		n, err := t.Int64()
		if err != nil {
			return 0, false, fmt.Errorf("%w: %s 不是整数", ErrPayload, key)
		}
		return n, true, nil
	case string:
		if strings.TrimSpace(t) == "" {
			return 0, false, nil
		}
		n := json.Number(t)
		i, err := n.Int64()
		if err != nil {
			return 0, false, fmt.Errorf("%w: %s 不是整数", ErrPayload, key)
		}
		return i, true, nil
	default:
		return 0, false, fmt.Errorf("%w: %s 类型无效", ErrPayload, key)
	}
}

func optionalBool(row map[string]any, key string) bool {
	v, ok := row[key]
	if !ok || v == nil {
		return false
	}
	b, _ := v.(bool)
	return b
}
