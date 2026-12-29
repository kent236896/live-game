package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
)

// Rooms 读取玩法房间。
type Rooms interface {
	List(ctx context.Context, prefix string, limit int) ([]p.Snapshot, error)
	Get(ctx context.Context, key string) (p.Snapshot, error)
}

// Reviews 读取并处理履约异常。
type Reviews interface {
	List(ctx context.Context, officialAppID string, limit int) ([]fulfillment.Review, error)
	Resolve(ctx context.Context, officialAppID, id, action, operator, note string) error
}

type Options struct {
	Repo    Repo
	Catalog *Catalog
	Users   []User
	Rooms   Rooms
	Reviews Reviews
	// SecretPresent 只判断引用的密钥是否存在。
	SecretPresent func(ref string) bool
	Now           func() time.Time
	Origins       []string
	Hosts         []string
}

type Service struct {
	repo    Repo
	catalog *Catalog
	auth    *auth
	rooms   Rooms
	reviews Reviews
	secret  func(string) bool
	now     func() time.Time
	origins []string
	hosts   []string
}

func EnvSecretPresent(ref string) bool {
	name, ok := strings.CutPrefix(ref, "env:")
	return ok && secretRefRe.MatchString(ref) && os.Getenv(name) != ""
}

func New(o Options) (*Service, error) {
	if o.Repo == nil || o.Catalog == nil {
		return nil, errors.New("后台缺少存储或玩法目录")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.SecretPresent == nil {
		o.SecretPresent = EnvSecretPresent
	}
	a, err := newAuth(o.Users, o.Now)
	if err != nil {
		return nil, err
	}
	return &Service{repo: o.Repo, catalog: o.Catalog, auth: a, rooms: o.Rooms, reviews: o.Reviews,
		secret: o.SecretPresent, now: o.Now, origins: o.Origins, hosts: o.Hosts}, nil
}

func (s *Service) ms() int64 { return s.now().UnixMilli() }

func clip(v string, n int) string {
	r := []rune(v)
	if len(r) > n {
		return string(r[:n])
	}
	return v
}

func (s *Service) audit(tx Tx, actor, action, app, target, outcome, detail string) error {
	return tx.Audit(Audit{At: s.ms(), Actor: clip(actor, 64), Action: action, App: clip(app, 48),
		Target: clip(target, 128), Outcome: outcome, Detail: clip(detail, 255)})
}

func (s *Service) record(ctx context.Context, actor, action, app, target, outcome, detail string) error {
	return s.repo.Tx(ctx, func(tx Tx) error { return s.audit(tx, actor, action, app, target, outcome, detail) })
}

func (s *Service) view(u User, a App) AppView {
	status := "unset"
	switch {
	case a.AppSecret != "" && a.PushSecret != "":
		status = "configured"
	case a.AppSecret != "" || a.PushSecret != "":
		status = "missing"
	case a.SecretRef != "":
		status = "missing"
		if s.secret(a.SecretRef) {
			status = "configured"
		}
	}
	return AppView{Alias: a.Alias, OfficialAppID: a.OfficialAppID, Game: a.Game, Enabled: a.Enabled,
		SecretStatus: status, Revision: a.Revision, Published: a.Published, UpdatedAt: a.UpdatedAt, CanEdit: u.CanEdit(a.Alias)}
}

func (s *Service) ListApps(ctx context.Context, u User) ([]AppView, error) {
	out := []AppView{}
	err := s.repo.Tx(ctx, func(tx Tx) error {
		apps, err := tx.Apps()
		for _, a := range apps {
			if u.CanView(a.Alias) {
				out = append(out, s.view(u, a))
			}
		}
		return err
	})
	return out, err
}

func (s *Service) app(ctx context.Context, alias string) (App, error) {
	var a App
	err := s.repo.Tx(ctx, func(tx Tx) (err error) { a, err = tx.App(alias); return })
	return a, err
}

type AppInput struct {
	Alias         string  `json:"alias"`
	OfficialAppID string  `json:"official_app_id"`
	Game          string  `json:"game"`
	Enabled       bool    `json:"enabled"`
	SecretRef     *string `json:"secret_ref"`
	AppSecret     *string `json:"app_secret"`
	PushSecret    *string `json:"push_secret"`
	Revision      int64   `json:"revision"`
}

func validSecret(v string) bool {
	if v == "" || len(v) > 128 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < 33 || v[i] > 126 {
			return false
		}
	}
	return true
}

func secretValue(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func validateApp(in AppInput) error {
	if in.OfficialAppID != "" && !officialIDRe.MatchString(in.OfficialAppID) {
		return invalid("官方应用标识无效")
	}
	if in.SecretRef != nil && *in.SecretRef != "" && !secretRefRe.MatchString(*in.SecretRef) {
		return invalid("密钥引用须为 env:LG_SECRET_ 开头的大写名称")
	}
	if v := secretValue(in.AppSecret); in.AppSecret != nil && v != "" && !validSecret(v) {
		return invalid("AppSecret 无效")
	}
	if v := secretValue(in.PushSecret); in.PushSecret != nil && v != "" && !validSecret(v) {
		return invalid("推送签名密钥无效")
	}
	return nil
}

func (s *Service) CreateApp(ctx context.Context, u User, in AppInput) (AppView, error) {
	if !u.Owner {
		return AppView{}, ErrForbidden
	}
	if !p.ID.MatchString(in.Alias) {
		return AppView{}, invalid("应用别名只允许小写字母、数字、下划线和短横线")
	}
	if in.Game == "" {
		in.Game = "wuxing"
	}
	spec, ok := s.catalog.Spec(in.Game)
	if !ok {
		return AppView{}, invalid("玩法未在服务端注册")
	}
	if err := validateApp(in); err != nil {
		return AppView{}, err
	}
	now := s.ms()
	a := App{Alias: in.Alias, OfficialAppID: in.OfficialAppID, Game: in.Game, Enabled: in.Enabled, Revision: 1, CreatedAt: now, UpdatedAt: now}
	if in.SecretRef != nil {
		a.SecretRef = *in.SecretRef
	}
	a.AppSecret, a.PushSecret = secretValue(in.AppSecret), secretValue(in.PushSecret)
	if (a.AppSecret == "") != (a.PushSecret == "") {
		return AppView{}, invalid("AppSecret 和推送签名密钥需要同时填写")
	}
	body, _ := json.Marshal(spec.Default())
	err := s.repo.Tx(ctx, func(tx Tx) error {
		if _, err := tx.App(a.Alias); err == nil {
			return fmt.Errorf("%w: 应用别名已存在", ErrDuplicate)
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if a.OfficialAppID != "" {
			taken, err := tx.OfficialTaken(a.OfficialAppID, a.Alias)
			if err != nil {
				return err
			}
			if taken {
				return fmt.Errorf("%w: 官方应用标识已绑定", ErrDuplicate)
			}
		}
		if err := tx.InsertApp(a); err != nil {
			return err
		}
		if err := tx.SaveDraft(Draft{App: a.Alias, Body: body, Revision: 1, UpdatedBy: u.Name, UpdatedAt: now}); err != nil {
			return err
		}
		return s.audit(tx, u.Name, "app.create", a.Alias, a.Alias, "ok", "game="+a.Game)
	})
	return s.view(u, a), err
}

func (s *Service) UpdateApp(ctx context.Context, u User, alias string, in AppInput) (AppView, error) {
	if !u.CanEdit(alias) {
		return AppView{}, ErrForbidden
	}
	if err := validateApp(in); err != nil {
		return AppView{}, err
	}
	var a App
	err := s.repo.Tx(ctx, func(tx Tx) error {
		var err error
		if a, err = tx.App(alias); err != nil {
			return err
		}
		if in.Alias != "" && in.Alias != alias {
			return invalid("应用别名不可修改")
		}
		if in.Game != "" && in.Game != a.Game {
			return invalid("已绑定的玩法不可修改")
		}
		if a.Revision != in.Revision {
			return ErrConflict
		}
		if !u.Owner && (in.OfficialAppID != a.OfficialAppID || in.SecretRef != nil || in.AppSecret != nil || in.PushSecret != nil) {
			return ErrForbidden
		}
		if in.OfficialAppID != "" {
			taken, err := tx.OfficialTaken(in.OfficialAppID, alias)
			if err != nil {
				return err
			}
			if taken {
				return fmt.Errorf("%w: 官方应用标识已绑定", ErrDuplicate)
			}
		}
		changes := []string{}
		if a.OfficialAppID != in.OfficialAppID {
			changes = append(changes, "official_app_id")
		}
		if a.Enabled != in.Enabled {
			changes = append(changes, "enabled="+strconv.FormatBool(in.Enabled))
		}
		if in.SecretRef != nil {
			a.SecretRef = *in.SecretRef
			changes = append(changes, "secret_ref")
		}
		if v := secretValue(in.AppSecret); in.AppSecret != nil && v != "" && v != a.AppSecret {
			a.AppSecret = v
			changes = append(changes, "app_secret")
		}
		if v := secretValue(in.PushSecret); in.PushSecret != nil && v != "" && v != a.PushSecret {
			a.PushSecret = v
			changes = append(changes, "push_secret")
		}
		a.OfficialAppID, a.Enabled = in.OfficialAppID, in.Enabled
		if (a.AppSecret == "") != (a.PushSecret == "") {
			return invalid("AppSecret 和推送签名密钥需要同时填写")
		}
		a.Revision++
		a.UpdatedAt = s.ms()
		if err := tx.UpdateApp(a); err != nil {
			return err
		}
		return s.audit(tx, u.Name, "app.update", alias, alias, "ok", strings.Join(changes, ","))
	})
	return s.view(u, a), err
}

type ReleaseView struct {
	Release
	Config Config `json:"config"`
}

type DraftView struct {
	Draft
	Config Config `json:"config"`
}

type ConfigView struct {
	Spec      GameSpec      `json:"spec"`
	Published int64         `json:"published"`
	Draft     DraftView     `json:"draft"`
	History   []ReleaseView `json:"history"`
}

func decodeConfig(b []byte) (Config, error) {
	var c Config
	err := json.Unmarshal(b, &c)
	return c, err
}

func (s *Service) GetConfig(ctx context.Context, alias string) (ConfigView, error) {
	var v ConfigView
	err := s.repo.Tx(ctx, func(tx Tx) error {
		a, err := tx.App(alias)
		if err != nil {
			return err
		}
		d, err := tx.Draft(alias)
		if err != nil {
			return err
		}
		rels, err := tx.Releases(alias)
		if err != nil {
			return err
		}
		v.Spec, _ = s.catalog.Spec(a.Game)
		v.Published = a.Published
		v.Draft.Draft = d
		if v.Draft.Config, err = decodeConfig(d.Body); err != nil {
			return err
		}
		v.History = []ReleaseView{}
		for _, r := range rels {
			c, err := decodeConfig(r.Body)
			if err != nil {
				return err
			}
			v.History = append(v.History, ReleaseView{Release: r, Config: c})
		}
		return nil
	})
	return v, err
}

func (s *Service) SaveDraft(ctx context.Context, u User, alias string, revision int64, cfg Config) error {
	if !u.CanEdit(alias) {
		return ErrForbidden
	}
	return s.repo.Tx(ctx, func(tx Tx) error {
		a, err := tx.App(alias)
		if err != nil {
			return err
		}
		spec, ok := s.catalog.Spec(a.Game)
		if !ok {
			return invalid("玩法未在服务端注册")
		}
		clean, err := spec.Validate(cfg)
		if err != nil {
			return err
		}
		d, err := tx.Draft(alias)
		if err != nil {
			return err
		}
		if d.Revision != revision {
			return ErrConflict
		}
		body, _ := json.Marshal(clean)
		d = Draft{App: alias, Body: body, Revision: d.Revision + 1, Base: a.Published, UpdatedBy: u.Name, UpdatedAt: s.ms()}
		if err := tx.SaveDraft(d); err != nil {
			return err
		}
		return s.audit(tx, u.Name, "config.draft", alias, strconv.FormatInt(d.Revision, 10), "ok", "")
	})
}

type PublishInput struct {
	DraftRevision int64  `json:"draft_revision"`
	Expected      int64  `json:"expected"`
	Note          string `json:"note"`
}

func (s *Service) Publish(ctx context.Context, u User, alias string, in PublishInput) (int64, error) {
	if !u.CanEdit(alias) {
		return 0, ErrForbidden
	}
	note, err := checkNote(in.Note)
	if err != nil {
		return 0, err
	}
	var version int64
	err = s.repo.Tx(ctx, func(tx Tx) error {
		a, err := tx.App(alias)
		if err != nil {
			return err
		}
		d, err := tx.Draft(alias)
		if err != nil {
			return err
		}
		if a.Published != in.Expected || d.Revision != in.DraftRevision {
			return ErrConflict
		}
		if d.Base != a.Published {
			return fmt.Errorf("%w: 草稿基于旧版本，请重新保存", ErrConflict)
		}
		spec, ok := s.catalog.Spec(a.Game)
		if !ok {
			return invalid("玩法未在服务端注册")
		}
		cfg, err := decodeConfig(d.Body)
		if err != nil {
			return err
		}
		if cfg, err = spec.Validate(cfg); err != nil {
			return err
		}
		body, _ := json.Marshal(cfg)
		version, err = s.release(tx, u, a, d, body, "publish", 0, note)
		return err
	})
	return version, err
}

type RollbackInput struct {
	Version  int64  `json:"version"`
	Expected int64  `json:"expected"`
	Note     string `json:"note"`
}

func (s *Service) Rollback(ctx context.Context, u User, alias string, in RollbackInput) (int64, error) {
	if !u.CanEdit(alias) {
		return 0, ErrForbidden
	}
	note, err := checkNote(in.Note)
	if err != nil {
		return 0, err
	}
	var version int64
	err = s.repo.Tx(ctx, func(tx Tx) error {
		a, err := tx.App(alias)
		if err != nil {
			return err
		}
		if a.Published != in.Expected {
			return ErrConflict
		}
		if in.Version == a.Published {
			return invalid("该版本已是当前版本")
		}
		r, err := tx.Release(alias, in.Version)
		if err != nil {
			return err
		}
		d, err := tx.Draft(alias)
		if err != nil {
			return err
		}
		spec, ok := s.catalog.Spec(a.Game)
		if !ok {
			return invalid("玩法未在服务端注册")
		}
		cfg, err := decodeConfig(r.Body)
		if err != nil {
			return err
		}
		if cfg, err = spec.Validate(cfg); err != nil {
			return err
		}
		body, _ := json.Marshal(cfg)
		version, err = s.release(tx, u, a, d, body, "rollback", in.Version, note)
		return err
	})
	return version, err
}

func (s *Service) release(tx Tx, u User, a App, d Draft, body []byte, source string, from int64, note string) (int64, error) {
	now := s.ms()
	v := a.Published + 1
	if err := tx.InsertRelease(Release{App: a.Alias, Version: v, Body: body, Source: source, FromVersion: from,
		Note: note, PublishedBy: u.Name, PublishedAt: now}); err != nil {
		return 0, err
	}
	a.Published = v
	a.UpdatedAt = now
	if err := tx.UpdateApp(a); err != nil {
		return 0, err
	}
	if err := tx.SaveDraft(Draft{App: a.Alias, Body: body, Revision: d.Revision + 1, Base: v, UpdatedBy: u.Name, UpdatedAt: now}); err != nil {
		return 0, err
	}
	detail := ""
	if from > 0 {
		detail = "from=" + strconv.FormatInt(from, 10)
	}
	return v, s.audit(tx, u.Name, "config."+source, a.Alias, strconv.FormatInt(v, 10), "ok", detail)
}

type RoomView struct {
	Room          string          `json:"room"`
	Version       int64           `json:"version"`
	At            int64           `json:"at"`
	Match         string          `json:"match"`
	Round         int             `json:"round"`
	Phase         string          `json:"phase"`
	ConfigVersion int64           `json:"config_version"`
	Players       int             `json:"players"`
	State         json.RawMessage `json:"state,omitempty"`
	Config        *Config         `json:"config,omitempty"`
}

func roomView(prefix string, snap p.Snapshot, detail bool) RoomView {
	v := RoomView{Room: strings.TrimPrefix(snap.Key, prefix), Version: snap.Version, At: snap.At}
	inner, frozen := splitFrozen(snap.State)
	var st struct {
		Match   string            `json:"match"`
		Round   int               `json:"round"`
		Phase   string            `json:"phase"`
		Players []json.RawMessage `json:"players"`
		Votes   map[string]string `json:"votes"`
	}
	_ = json.Unmarshal(inner, &st)
	v.Match, v.Round, v.Phase = st.Match, st.Round, st.Phase
	v.Players = len(st.Players) + len(st.Votes)
	if frozen != nil {
		v.ConfigVersion = frozen.Version
	}
	if detail {
		v.State = inner
		if frozen != nil {
			v.Config = &frozen.Config
		}
	}
	return v
}

func roomPrefix(a App) string { return a.Alias + "/" + a.Game + "/" }

func (s *Service) ListRooms(ctx context.Context, alias string) ([]RoomView, bool, error) {
	a, err := s.app(ctx, alias)
	if err != nil {
		return nil, false, err
	}
	out := []RoomView{}
	if s.rooms == nil {
		return out, false, nil
	}
	prefix := roomPrefix(a)
	rows, err := s.rooms.List(ctx, prefix, 200)
	if err != nil {
		return nil, true, err
	}
	for _, r := range rows {
		if strings.HasPrefix(r.Key, prefix) {
			out = append(out, roomView(prefix, r, false))
		}
	}
	return out, true, nil
}

func (s *Service) GetRoom(ctx context.Context, alias, room string) (RoomView, error) {
	a, err := s.app(ctx, alias)
	if err != nil {
		return RoomView{}, err
	}
	if s.rooms == nil {
		return RoomView{}, ErrUnavailable
	}
	if room == "" || strings.Contains(room, "/") || len(room) > 64 {
		return RoomView{}, ErrNotFound
	}
	prefix := roomPrefix(a)
	snap, err := s.rooms.Get(ctx, prefix+room)
	if err != nil {
		return RoomView{}, err
	}
	if snap.Version == 0 {
		return RoomView{}, ErrNotFound
	}
	return roomView(prefix, snap, true), nil
}

type ReviewView struct {
	ID        string `json:"id"`
	EventID   string `json:"event_id"`
	Category  string `json:"category"`
	Detail    string `json:"detail"`
	CreatedAt int64  `json:"created_at"`
}

func (s *Service) ListReviews(ctx context.Context, alias string) ([]ReviewView, bool, error) {
	a, err := s.app(ctx, alias)
	if err != nil {
		return nil, false, err
	}
	out := []ReviewView{}
	if s.reviews == nil || a.OfficialAppID == "" {
		return out, false, nil
	}
	rows, err := s.reviews.List(ctx, a.OfficialAppID, 200)
	if err != nil {
		return nil, true, err
	}
	for _, r := range rows {
		if r.AppID == a.OfficialAppID {
			out = append(out, ReviewView{ID: r.ID, EventID: r.EventID, Category: r.Category, Detail: r.Detail, CreatedAt: r.CreatedAt})
		}
	}
	return out, true, nil
}

type ResolveInput struct {
	Action string `json:"action"`
	Note   string `json:"note"`
}

func (s *Service) ResolveReview(ctx context.Context, u User, alias, id string, in ResolveInput) error {
	if !u.CanEdit(alias) {
		return ErrForbidden
	}
	if in.Action != fulfillment.ResolveRetry && in.Action != fulfillment.ResolveClose {
		return invalid("只支持重试或关闭")
	}
	note, err := checkNote(in.Note)
	if err != nil {
		return err
	}
	a, err := s.app(ctx, alias)
	if err != nil {
		return err
	}
	if s.reviews == nil || a.OfficialAppID == "" {
		return ErrUnavailable
	}
	// 先落审计再执行，保证处理动作有记录。
	if err := s.record(ctx, u.Name, "review."+in.Action, alias, id, "requested", note); err != nil {
		return err
	}
	err = s.reviews.Resolve(ctx, a.OfficialAppID, id, in.Action, u.Name, note)
	outcome := "ok"
	if err != nil {
		outcome = "failed"
	}
	_ = s.record(context.WithoutCancel(ctx), u.Name, "review."+in.Action, alias, id, outcome, "")
	switch {
	case errors.Is(err, fulfillment.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, fulfillment.ErrReceipt), errors.Is(err, fulfillment.ErrSession):
		return fmt.Errorf("%w: 当前状态不能执行该操作", ErrConflict)
	}
	return err
}

func (s *Service) ListAudits(ctx context.Context, alias string) ([]Audit, error) {
	var out []Audit
	err := s.repo.Tx(ctx, func(tx Tx) (err error) { out, err = tx.Audits(alias, 100); return })
	return out, err
}

// InitArena 仅供部署命令使用，复用创建事务、默认草稿和审计，不启动后台或创建登录账号。
func InitArena(ctx context.Context, repo Repo, catalog *Catalog, id string) error {
	if id == "" {
		return invalid("缺少官方应用标识")
	}
	s := &Service{repo: repo, catalog: catalog, now: time.Now}
	_, err := s.CreateApp(ctx, User{Name: "bootstrap", Owner: true}, AppInput{
		Alias: "arena", OfficialAppID: id, Game: "wuxing", Enabled: true,
	})
	return err
}
