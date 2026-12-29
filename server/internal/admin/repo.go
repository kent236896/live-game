package admin

import (
	"context"
	"errors"
	"maps"
	"sort"
	"sync"

	dbdriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repo interface {
	Tx(ctx context.Context, fn func(Tx) error) error
}

type Tx interface {
	Apps() ([]App, error)
	App(alias string) (App, error)
	OfficialTaken(id, except string) (bool, error)
	InsertApp(a App) error
	UpdateApp(a App) error

	Draft(app string) (Draft, error)
	SaveDraft(d Draft) error

	Release(app string, version int64) (Release, error)
	Releases(app string) ([]Release, error)
	InsertRelease(r Release) error

	Audit(a Audit) error
	Audits(app string, limit int) ([]Audit, error)
}

type memState struct {
	apps     map[string]App
	drafts   map[string]Draft
	releases map[string][]Release
	audits   []Audit
}

type MemoryRepo struct {
	mu sync.Mutex
	s  *memState
}

func NewMemoryRepo() *MemoryRepo {
	return &MemoryRepo{s: &memState{apps: map[string]App{}, drafts: map[string]Draft{}, releases: map[string][]Release{}}}
}

func (r *MemoryRepo) Tx(ctx context.Context, fn func(Tx) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	next := &memState{apps: maps.Clone(r.s.apps), drafts: maps.Clone(r.s.drafts), releases: maps.Clone(r.s.releases),
		audits: append([]Audit(nil), r.s.audits...)}
	if err := fn(next); err != nil {
		return err
	}
	r.s = next
	return nil
}

func (m *memState) Apps() ([]App, error) {
	out := make([]App, 0, len(m.apps))
	for _, a := range m.apps {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Alias < out[j].Alias })
	return out, nil
}
func (m *memState) App(alias string) (App, error) {
	a, ok := m.apps[alias]
	if !ok {
		return a, ErrNotFound
	}
	return a, nil
}
func (m *memState) OfficialTaken(id, except string) (bool, error) {
	for _, a := range m.apps {
		if a.OfficialAppID == id && a.Alias != except {
			return true, nil
		}
	}
	return false, nil
}
func (m *memState) InsertApp(a App) error {
	if _, ok := m.apps[a.Alias]; ok {
		return ErrDuplicate
	}
	m.apps[a.Alias] = a
	return nil
}
func (m *memState) UpdateApp(a App) error { m.apps[a.Alias] = a; return nil }
func (m *memState) Draft(app string) (Draft, error) {
	d, ok := m.drafts[app]
	if !ok {
		return d, ErrNotFound
	}
	return d, nil
}
func (m *memState) SaveDraft(d Draft) error { m.drafts[d.App] = d; return nil }
func (m *memState) Release(app string, v int64) (Release, error) {
	for _, r := range m.releases[app] {
		if r.Version == v {
			return r, nil
		}
	}
	return Release{}, ErrNotFound
}
func (m *memState) Releases(app string) ([]Release, error) {
	src := m.releases[app]
	out := make([]Release, 0, len(src))
	for i := len(src) - 1; i >= 0; i-- {
		out = append(out, src[i])
	}
	return out, nil
}
func (m *memState) InsertRelease(r Release) error {
	if _, err := m.Release(r.App, r.Version); err == nil {
		return ErrConflict
	}
	m.releases[r.App] = append(append([]Release(nil), m.releases[r.App]...), r)
	return nil
}
func (m *memState) Audit(a Audit) error {
	a.ID = int64(len(m.audits) + 1)
	m.audits = append(m.audits, a)
	return nil
}
func (m *memState) Audits(app string, limit int) ([]Audit, error) {
	out := []Audit{}
	for i := len(m.audits) - 1; i >= 0 && len(out) < limit; i-- {
		if app == "" || m.audits[i].App == app {
			out = append(out, m.audits[i])
		}
	}
	return out, nil
}

// MySQLRepo 使用 server/migrations/0002_admin 定义的表。
type MySQLRepo struct{ db *gorm.DB }

func NewMySQLRepo(db *gorm.DB) *MySQLRepo { return &MySQLRepo{db} }

func (r *MySQLRepo) Ready() bool {
	m := r.db.Migrator()
	return m.HasTable(&App{}) && m.HasColumn(&App{}, "AppSecret") && m.HasColumn(&App{}, "PushSecret")
}

func (r *MySQLRepo) Tx(ctx context.Context, fn func(Tx) error) error {
	err := r.db.WithContext(ctx).Transaction(func(db *gorm.DB) error { return fn(&sqlTx{db}) })
	var me *dbdriver.MySQLError
	if errors.As(err, &me) && (me.Number == 1213 || me.Number == 1205) {
		return ErrConflict
	}
	return err
}

type sqlTx struct{ db *gorm.DB }

func sqlErr(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	var me *dbdriver.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return ErrDuplicate
	}
	return err
}

func (t *sqlTx) lock() *gorm.DB { return t.db.Clauses(clause.Locking{Strength: "UPDATE"}) }

func (t *sqlTx) Apps() ([]App, error) {
	out := []App{}
	err := t.db.Order("alias").Find(&out).Error
	return out, err
}
func (t *sqlTx) App(alias string) (App, error) {
	var a App
	err := t.lock().Where("alias = ?", alias).Take(&a).Error
	return a, sqlErr(err)
}
func (t *sqlTx) OfficialTaken(id, except string) (bool, error) {
	var n int64
	err := t.db.Model(&App{}).Where("official_app_id = ? AND alias <> ?", id, except).Count(&n).Error
	return n > 0, err
}
func (t *sqlTx) InsertApp(a App) error { return sqlErr(t.db.Create(&a).Error) }
func (t *sqlTx) UpdateApp(a App) error {
	return sqlErr(t.db.Model(&App{}).Where("alias = ?", a.Alias).Select("*").Omit("alias").Updates(a).Error)
}
func (t *sqlTx) Draft(app string) (Draft, error) {
	var d Draft
	err := t.lock().Where("app = ?", app).Take(&d).Error
	return d, sqlErr(err)
}
func (t *sqlTx) SaveDraft(d Draft) error {
	return t.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&d).Error
}
func (t *sqlTx) Release(app string, v int64) (Release, error) {
	var r Release
	err := t.db.Where("app = ? AND version = ?", app, v).Take(&r).Error
	return r, sqlErr(err)
}
func (t *sqlTx) Releases(app string) ([]Release, error) {
	out := []Release{}
	err := t.db.Where("app = ?", app).Order("version DESC").Limit(100).Find(&out).Error
	return out, err
}
func (t *sqlTx) InsertRelease(r Release) error {
	err := sqlErr(t.db.Create(&r).Error)
	if errors.Is(err, ErrDuplicate) {
		return ErrConflict
	}
	return err
}
func (t *sqlTx) Audit(a Audit) error { return t.db.Create(&a).Error }
func (t *sqlTx) Audits(app string, limit int) ([]Audit, error) {
	out := []Audit{}
	q := t.db.Order("id DESC").Limit(limit)
	if app != "" {
		q = q.Where("app = ?", app)
	}
	err := q.Find(&out).Error
	return out, err
}
