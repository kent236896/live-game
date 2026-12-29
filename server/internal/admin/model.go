// Package admin 提供运营后台的认证、应用级授权、审计和版本化配置。
package admin

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	p "livegame/internal/platform"
)

var (
	ErrNotFound     = errors.New("记录不存在")
	ErrConflict     = errors.New("数据已被修改，请刷新后重试")
	ErrDuplicate    = errors.New("名称或标识已被占用")
	ErrInvalid      = errors.New("参数无效")
	ErrForbidden    = errors.New("无权执行该操作")
	ErrUnauthorized = errors.New("请先登录")
	ErrUnavailable  = errors.New("该功能未接入")
)

func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrInvalid, msg) }

type App struct {
	Alias         string `gorm:"primaryKey;size:48"`
	OfficialAppID string `gorm:"size:64"`
	Game          string `gorm:"size:32"`
	Enabled       bool
	SecretRef     string `gorm:"size:96"`
	AppSecret     string `gorm:"size:128" json:"-"`
	PushSecret    string `gorm:"size:128" json:"-"`
	Revision      int64
	Published     int64
	CreatedAt     int64 `gorm:"autoCreateTime:false"`
	UpdatedAt     int64 `gorm:"autoUpdateTime:false"`
}

func (App) TableName() string { return "lg_admin_apps" }

// AppView 不包含密钥引用原文。
type AppView struct {
	Alias         string `json:"alias"`
	OfficialAppID string `json:"official_app_id"`
	Game          string `json:"game"`
	Enabled       bool   `json:"enabled"`
	SecretStatus  string `json:"secret_status"`
	Revision      int64  `json:"revision"`
	Published     int64  `json:"published"`
	UpdatedAt     int64  `json:"updated_at"`
	CanEdit       bool   `json:"can_edit"`
}

type GiftMapping struct {
	OfficialID string `json:"official_id"`
	Effect     string `json:"effect"`
}

type Rules struct {
	LikesEnabled  bool  `json:"likes_enabled"`
	AllowedRounds []int `json:"allowed_rounds"`
	AllowedBoosts []int `json:"allowed_boosts"`
	MaxGiftNum    int   `json:"max_gift_num"`
}

// Config 是纯声明式配置，不含可执行内容。
type Config struct {
	Gifts []GiftMapping `json:"gifts"`
	Rules Rules         `json:"rules"`
}

type Draft struct {
	App       string `gorm:"primaryKey;size:48" json:"-"`
	Body      []byte `gorm:"type:mediumblob" json:"-"`
	Revision  int64  `json:"revision"`
	Base      int64  `json:"base"`
	UpdatedBy string `gorm:"size:64" json:"updated_by"`
	UpdatedAt int64  `gorm:"autoUpdateTime:false" json:"updated_at"`
}

func (Draft) TableName() string { return "lg_admin_drafts" }

type Release struct {
	App         string `gorm:"primaryKey;size:48" json:"-"`
	Version     int64  `gorm:"primaryKey;autoIncrement:false" json:"version"`
	Body        []byte `gorm:"type:mediumblob" json:"-"`
	Source      string `gorm:"size:16" json:"source"`
	FromVersion int64  `json:"from_version"`
	Note        string `gorm:"size:200" json:"note"`
	PublishedBy string `gorm:"size:64" json:"published_by"`
	PublishedAt int64  `json:"published_at"`
}

func (Release) TableName() string { return "lg_admin_releases" }

type Audit struct {
	ID      int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	At      int64  `json:"at"`
	Actor   string `gorm:"size:64" json:"actor"`
	Action  string `gorm:"size:48" json:"action"`
	App     string `gorm:"size:48" json:"app"`
	Target  string `gorm:"size:128" json:"target"`
	Outcome string `gorm:"size:16" json:"outcome"`
	Detail  string `gorm:"size:255" json:"detail"`
}

func (Audit) TableName() string { return "lg_admin_audits" }

// GameSpec 描述已注册玩法允许后台配置的范围。
type GameSpec struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Effects []string `json:"effects"`
	Rounds  []int    `json:"rounds"`
	Boosts  []int    `json:"boosts"`
	Likes   bool     `json:"likes"`
}

// Catalog 只收录已在 Go Registry 中注册的玩法。
type Catalog struct {
	engines p.Registry
	specs   map[string]GameSpec
}

func NewCatalog(reg p.Registry, specs ...GameSpec) (*Catalog, error) {
	c := &Catalog{engines: reg, specs: map[string]GameSpec{}}
	for _, s := range specs {
		if reg[s.Name] == nil {
			return nil, fmt.Errorf("玩法 %s 未在 Registry 注册", s.Name)
		}
		if s.Effects == nil {
			s.Effects = []string{}
		}
		if s.Rounds == nil {
			s.Rounds = []int{}
		}
		if s.Boosts == nil {
			s.Boosts = []int{}
		}
		c.specs[s.Name] = s
	}
	for name := range reg {
		if _, ok := c.specs[name]; !ok {
			c.specs[name] = GameSpec{Name: name, Label: name, Effects: []string{}, Rounds: []int{}, Boosts: []int{}}
		}
	}
	return c, nil
}

func DefaultSpecs() []GameSpec {
	return []GameSpec{
		{Name: "wuxing", Label: "五行擂台", Effects: []string{"仙女棒", "甜甜圈", "能量电池", "派对话筒", "神秘空投"},
			Rounds: []int{6, 8}, Boosts: []int{10, 15, 20}, Likes: true},
		{Name: "poll", Label: "A/B 投票"},
	}
}

func (c *Catalog) List() []GameSpec {
	out := make([]GameSpec, 0, len(c.specs))
	for _, s := range c.specs {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (c *Catalog) Spec(name string) (GameSpec, bool) {
	s, ok := c.specs[name]
	return s, ok
}

func (s GameSpec) Default() Config {
	cfg := Config{Gifts: []GiftMapping{}, Rules: Rules{
		LikesEnabled: s.Likes, AllowedRounds: append([]int{}, s.Rounds...), AllowedBoosts: append([]int{}, s.Boosts...),
	}}
	if len(s.Effects) > 0 {
		cfg.Rules.MaxGiftNum = 1000
	}
	return cfg
}

var (
	officialIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	secretRefRe  = regexp.MustCompile(`^env:LG_SECRET_[A-Z0-9_]{1,64}$`)
)

func validGiftID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if r <= ' ' || r > '~' {
			return false
		}
	}
	return true
}

func contains[T comparable](list []T, v T) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func subset(name string, got, allowed []int) ([]int, error) {
	if len(allowed) == 0 {
		if len(got) > 0 {
			return nil, invalid(name + " 不适用于该玩法")
		}
		return []int{}, nil
	}
	if len(got) == 0 {
		return nil, invalid(name + " 至少保留一项")
	}
	out := []int{}
	for _, v := range got {
		if !contains(allowed, v) || contains(out, v) {
			return nil, invalid(name + " 取值无效")
		}
		out = append(out, v)
	}
	sort.Ints(out)
	return out, nil
}

func (s GameSpec) Validate(in Config) (Config, error) {
	out := Config{Gifts: []GiftMapping{}}
	if len(in.Gifts) > 8 {
		return out, invalid("礼物映射最多 8 项")
	}
	seen := map[string]bool{}
	for _, g := range in.Gifts {
		if !validGiftID(g.OfficialID) {
			return out, invalid("官方礼物标识无效")
		}
		if seen[g.OfficialID] {
			return out, fmt.Errorf("%w: 礼物标识重复", ErrDuplicate)
		}
		seen[g.OfficialID] = true
		if !contains(s.Effects, g.Effect) {
			return out, invalid("礼物效果不属于该玩法")
		}
		out.Gifts = append(out.Gifts, g)
	}
	r := in.Rules
	if r.LikesEnabled && !s.Likes {
		return out, invalid("该玩法不支持点赞")
	}
	var err error
	out.Rules.LikesEnabled = r.LikesEnabled
	if out.Rules.AllowedRounds, err = subset("回合数", r.AllowedRounds, s.Rounds); err != nil {
		return out, err
	}
	if out.Rules.AllowedBoosts, err = subset("增强档位", r.AllowedBoosts, s.Boosts); err != nil {
		return out, err
	}
	if len(s.Effects) > 0 {
		if r.MaxGiftNum < 1 || r.MaxGiftNum > 1000 {
			return out, invalid("单条礼物上限须为 1 至 1000")
		}
		out.Rules.MaxGiftNum = r.MaxGiftNum
	} else if r.MaxGiftNum != 0 {
		return out, invalid("该玩法不支持礼物")
	}
	return out, nil
}

func checkNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 200 {
		return "", invalid("备注过长")
	}
	return note, nil
}
