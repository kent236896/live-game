package platform

import "encoding/json"

// 第二个可运行示例。用同一份协议替换玩法，按用户最后一票计数。
type Poll struct {
	Match string            `json:"match"`
	Round int               `json:"round"`
	Phase string            `json:"phase"`
	Votes map[string]string `json:"votes"`
	A     int               `json:"a"`
	B     int               `json:"b"`
}

func Vote(state json.RawMessage, c Command, _ int64) (Result, error) {
	var v Poll
	if len(state) > 0 {
		if err := json.Unmarshal(state, &v); err != nil {
			return Result{}, err
		}
	}
	switch {
	case c.Kind == "start" && v.Phase != "pick":
		v = Poll{Match: c.ID, Round: 1, Phase: "pick", Votes: map[string]string{}}
	case v.Phase != "pick" || c.Match != v.Match || c.Round != 1:
		return Result{Error: "请先开启投票或刷新页面"}, Invalid
	case c.Kind == "lock":
		v.Phase = "over"
	case c.Kind == "comment" && c.UID != "" && (c.Text == "A" || c.Text == "B"):
		v.Votes[c.UID] = c.Text
		v.A = 0
		v.B = 0
		for _, s := range v.Votes {
			if s == "A" {
				v.A++
			} else {
				v.B++
			}
		}
	default:
		return Result{Error: "仅支持 A / B"}, Invalid
	}
	b, e := json.Marshal(v)
	return Result{State: b}, e
}
