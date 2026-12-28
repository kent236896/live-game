package admin

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"livegame/internal/douyin"
	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
)

const frozenKey = "_config"

// Frozen 是开局时冻结在对局状态中的配置。
type Frozen struct {
	Version int64  `json:"version"`
	Config  Config `json:"config"`
}

func splitFrozen(state json.RawMessage) (json.RawMessage, *Frozen) {
	if len(state) == 0 {
		return state, nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(state, &m) != nil || m == nil {
		return state, nil
	}
	raw, ok := m[frozenKey]
	if !ok {
		return state, nil
	}
	var f Frozen
	if json.Unmarshal(raw, &f) != nil {
		return state, nil
	}
	delete(m, frozenKey)
	b, _ := json.Marshal(m)
	return b, &f
}

func attachFrozen(state json.RawMessage, f *Frozen) (json.RawMessage, error) {
	if f == nil {
		return state, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(state, &m); err != nil {
		return nil, err
	}
	b, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	m[frozenKey] = b
	return json.Marshal(m)
}

// FrozenOf 返回对局冻结的配置；旧对局没有冻结配置时返回 nil。
func FrozenOf(state json.RawMessage) *Frozen {
	_, f := splitFrozen(state)
	return f
}

// Runtime 为玩法服务提供后台应用绑定和已发布配置。
type Runtime struct {
	repo    Repo
	catalog *Catalog
}

func NewRuntime(repo Repo, catalog *Catalog) *Runtime { return &Runtime{repo, catalog} }

func (r *Runtime) Apps(ctx context.Context) ([]App, error) {
	var out []App
	err := r.repo.Tx(ctx, func(tx Tx) (err error) { out, err = tx.Apps(); return })
	return out, err
}

func (r *Runtime) current(alias string) (App, *Frozen, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var a App
	var f *Frozen
	err := r.repo.Tx(ctx, func(tx Tx) error {
		var err error
		if a, err = tx.App(alias); err != nil {
			return err
		}
		if a.Published == 0 {
			return nil
		}
		rel, err := tx.Release(alias, a.Published)
		if err != nil {
			return err
		}
		cfg, err := decodeConfig(rel.Body)
		if err != nil {
			return err
		}
		f = &Frozen{Version: rel.Version, Config: cfg}
		return nil
	})
	return a, f, err
}

func reject(msg string) (p.Result, error) { return p.Result{Error: msg}, p.Invalid }

// Engine 包装共享引擎：开局冻结当前发布版本，局内只使用冻结配置。
func (r *Runtime) Engine(alias, game string) (p.Engine, error) {
	base := r.catalog.engines[game]
	if base == nil {
		return nil, errors.New("玩法未在服务端注册")
	}
	return func(state json.RawMessage, c p.Command, dt int64) (p.Result, error) {
		inner, frozen := splitFrozen(state)
		if c.Kind == "start" {
			a, next, err := r.current(alias)
			if err != nil {
				return p.Result{}, err
			}
			if !a.Enabled || a.Game != game {
				return reject("应用未启用")
			}
			if next != nil {
				rules := next.Config.Rules
				if len(rules.AllowedRounds) > 0 && !contains(rules.AllowedRounds, c.Rounds) {
					return reject("当前配置不允许该回合数")
				}
				if len(rules.AllowedBoosts) > 0 && !contains(rules.AllowedBoosts, c.Boost) {
					return reject("当前配置不允许该增强档位")
				}
			}
			res, err := base(inner, c, dt)
			if err != nil {
				return res, err
			}
			res.State, err = attachFrozen(res.State, next)
			return res, err
		}
		if frozen != nil {
			rules := frozen.Config.Rules
			switch c.Kind {
			case "like", "like_batch":
				if !rules.LikesEnabled {
					return reject("本局未开启点赞")
				}
			case "gift_batch":
				if rules.MaxGiftNum > 0 && c.Count > rules.MaxGiftNum {
					return reject("礼物数量超出本局上限")
				}
			}
		}
		res, err := base(inner, c, dt)
		if err != nil {
			return res, err
		}
		res.State, err = attachFrozen(res.State, frozen)
		return res, err
	}, nil
}

// FulfillmentGame 使用对局冻结的礼物映射为平台事件入账。
func (r *Runtime) FulfillmentGame(alias, game string) (fulfillment.Game, error) {
	e, err := r.Engine(alias, game)
	if err != nil {
		return nil, err
	}
	return frozenGame{e}, nil
}

type frozenGame struct{ engine p.Engine }

func (g frozenGame) Apply(state json.RawMessage, id string, ev douyin.Event, elapsed int64) (fulfillment.Outcome, error) {
	gifts := map[string]string{}
	likes := false
	if f := FrozenOf(state); f != nil {
		for _, m := range f.Config.Gifts {
			gifts[m.OfficialID] = m.Effect
		}
		likes = f.Config.Rules.LikesEnabled
	}
	return fulfillment.EngineGame{Engine: g.engine, Gifts: gifts, Likes: likes}.Apply(state, id, ev, elapsed)
}
