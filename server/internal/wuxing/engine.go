package wuxing

import (
	_ "embed"
	"encoding/json"
	"github.com/dop251/goja"
	p "livegame/internal/platform"
)

//go:embed rules.js
var rules string

//go:embed transition.js
var transition string

// Only bundled source is compiled. Inputs are passed as data.
var program = goja.MustCompile("wuxing.js", rules+"\n"+transition, true)

func Step(state json.RawMessage, cmd p.Command, elapsed int64) (p.Result, error) {
	var out p.Result
	vm := goja.New()
	raw, err := json.Marshal(cmd)
	if err != nil {
		return out, err
	}
	if len(state) == 0 {
		state = []byte("null")
	}
	vm.Set("stateJSON", string(state))
	vm.Set("cmdJSON", string(raw))
	vm.Set("elapsed", elapsed)
	v, err := vm.RunProgram(program)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal([]byte(v.String()), &out)
	if out.Error != "" {
		return out, p.Invalid
	}
	return out, err
}
