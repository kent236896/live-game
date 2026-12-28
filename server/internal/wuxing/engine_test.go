package wuxing

import (
	"encoding/json"
	p "livegame/internal/platform"
	"testing"
)

func TestRules(t *testing.T) {
	var state json.RawMessage
	type View struct {
		Phase    string
		Counts   [8]int
		Hp       [2]int
		Ultimate [2]int
		TeamSize [2]int
		Round    int
	}
	var v View
	do := func(kind, uid, text string, dt int64) {
		c := p.Command{ID: "m", Match: "m", Round: 1, Kind: kind, UID: uid, Name: "同名", Text: text, Count: 300, Rounds: 6, Boost: 10}
		r, e := Step(state, c, dt)
		if e != nil {
			t.Fatal(kind, e, r.Error)
		}
		state = r.State
		if err := json.Unmarshal(state, &v); err != nil {
			t.Fatal(err)
		}
	}
	do("start", "", "", 0)
	for _, pair := range [][2]string{{"a", "红"}, {"b", "蓝"}, {"a", "金"}, {"a", "火"}, {"b", "木"}} {
		do("comment", pair[0], pair[1], 10)
	}
	if v.Counts[0] != 1 || v.Counts[2] != 0 || v.Counts[7] != 1 {
		t.Fatal(v)
	}
	do("like", "a", "", 0)
	do("gift", "a", "能量电池", 0)
	do("lock", "", "", 0)
	if v.Ultimate[0] != 25 {
		t.Fatal(v)
	}
	do("tick", "", "", 3050)
	if v.Phase != "fight" {
		t.Fatal(v)
	}
	do("tick", "", "", 8001)
	if v.Phase != "rest" || v.Hp != [2]int{530, 425} {
		t.Fatal(v)
	}
	do("next", "", "", 0)
	if v.Round != 2 {
		t.Fatal(v)
	}
}
