package fulfillment

import (
	"context"
	"sort"

	"gorm.io/gorm"
)

// AdminReviews 供运营后台按应用查看和处理核对记录。
type AdminReviews struct {
	repo Repo
	db   *gorm.DB
	svc  *Service
}

func NewAdminReviews(repo Repo) *AdminReviews {
	a := &AdminReviews{repo: repo, svc: &Service{repo: repo, opt: Options{}.defaults(), waiters: map[string]chan struct{}{}}}
	if m, ok := repo.(*MySQLRepo); ok {
		a.db = m.db
	}
	return a
}

func (r *MySQLRepo) Ready() bool { return r.db.Migrator().HasTable(&Review{}) }

func (a *AdminReviews) List(ctx context.Context, appID string, limit int) ([]Review, error) {
	out := []Review{}
	if a.db != nil {
		err := a.db.WithContext(ctx).Where("state = ? AND app_id = ?", ReviewOpen, appID).
			Order("created_at DESC, id").Limit(limit).Find(&out).Error
		return out, err
	}
	m := a.repo.(*MemoryRepo)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.state.reviews {
		if r.State == ReviewOpen && r.AppID == appID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out[:min(limit, len(out))], nil
}

func (a *AdminReviews) Resolve(ctx context.Context, appID, id, action, operator, note string) error {
	err := a.repo.Tx(ctx, func(tx Tx) error {
		r, ok, err := tx.PeekReview(id)
		if err != nil {
			return err
		}
		if !ok || r.AppID != appID {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	return a.svc.ResolveReview(ctx, id, action, operator, note)
}
