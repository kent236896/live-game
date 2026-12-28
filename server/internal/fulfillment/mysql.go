package fulfillment

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	p "livegame/internal/platform"
	"livegame/internal/storage"
)

// MySQLRepo 与 lg_rooms、lg_events 共用同一数据库事务。表结构由 server/migrations 提供。
type MySQLRepo struct {
	db        *gorm.DB
	OnApplied func(*gorm.DB, p.Snapshot, Event) error
}
type watchedTx struct {
	*sqlTx
	game p.Snapshot
	repo *MySQLRepo
}

func (t *watchedTx) SaveGame(v p.Snapshot, ev p.Event) error {
	t.game = v
	return t.sqlTx.SaveGame(v, ev)
}
func (t *watchedTx) InsertEvent(e Event) error {
	if err := t.sqlTx.InsertEvent(e); err != nil {
		return err
	}
	if e.Business == BizApplied && t.game.Key != "" {
		return t.repo.OnApplied(t.db, t.game, e)
	}
	return nil
}

func NewMySQLRepo(s *storage.Store) (*MySQLRepo, error) {
	db, err := s.MySQL()
	if err != nil {
		return nil, err
	}
	return &MySQLRepo{db: db}, nil
}

func (r *MySQLRepo) Tx(ctx context.Context, fn func(Tx) error) error {
	return r.db.WithContext(ctx).Transaction(func(db *gorm.DB) error {
		if r.OnApplied != nil {
			return fn(&watchedTx{sqlTx: &sqlTx{db}, repo: r})
		}
		return fn(&sqlTx{db})
	})
}

type sqlTx struct{ db *gorm.DB }

func lockOne[T any](db *gorm.DB, id string) (T, bool, error) {
	var v T
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return v, false, nil
	}
	return v, err == nil, err
}

func upsert(db *gorm.DB, v any) error {
	return db.Clauses(clause.OnConflict{UpdateAll: true}).Create(v).Error
}

func (t *sqlTx) Room(id string) (Room, bool, error) { return lockOne[Room](t.db, id) }
func (t *sqlTx) EnsureRoom(r Room) (Room, error) {
	if err := t.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&r).Error; err != nil {
		return Room{}, err
	}
	out, _, err := t.Room(r.ID)
	return out, err
}
func (t *sqlTx) SaveRoom(r Room) error { return upsert(t.db, &r) }

func (t *sqlTx) Session(id string) (Session, bool, error) { return lockOne[Session](t.db, id) }
func (t *sqlTx) SessionByToken(hash string) (Session, bool, error) {
	var s Session
	err := t.db.Where("token_hash = ?", hash).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s, false, nil
	}
	return s, err == nil, err
}
func (t *sqlTx) SaveSession(s Session) error { return upsert(t.db, &s) }

func (t *sqlTx) Event(id string) (Event, bool, error) { return lockOne[Event](t.db, id) }
func (t *sqlTx) InsertEvent(e Event) error            { return t.db.Create(&e).Error }

func peekOne[T any](db *gorm.DB, id string) (T, bool, error) {
	var v T
	err := db.Where("id = ?", id).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return v, false, nil
	}
	return v, err == nil, err
}
func (t *sqlTx) PeekEvent(id string) (Event, bool, error)   { return peekOne[Event](t.db, id) }
func (t *sqlTx) PeekReview(id string) (Review, bool, error) { return peekOne[Review](t.db, id) }

func (t *sqlTx) Delivery(id string) (Delivery, bool, error) { return lockOne[Delivery](t.db, id) }
func (t *sqlTx) SaveDelivery(d Delivery) error              { return upsert(t.db, &d) }
func (t *sqlTx) OpenDeliveries(sessionID string, after, dueAt int64, limit int) ([]Delivery, error) {
	var out []Delivery
	q := t.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("session_id = ? AND seq > ? AND state IN ?", sessionID, after, []string{DeliveryPending, DeliveryReceived})
	if dueAt > 0 {
		q = q.Where("next_at <= ?", dueAt)
	}
	err := q.Order("seq").Limit(limit).Find(&out).Error
	return out, err
}
func (t *sqlTx) ExpiredDeliveries(now int64, limit int) ([]Delivery, error) {
	var out []Delivery
	err := t.db.Where("state IN ? AND deadline_at <= ?", []string{DeliveryPending, DeliveryReceived}, now).
		Order("deadline_at").Limit(limit).Find(&out).Error
	return out, err
}

func (t *sqlTx) Report(id string) (Report, bool, error) { return lockOne[Report](t.db, id) }
func (t *sqlTx) SaveReport(r Report) error              { return upsert(t.db, &r) }
func (t *sqlTx) DueReports(now int64, limit int) ([]Report, error) {
	var out []Report
	err := t.db.Where("(state = ? AND next_at <= ?) OR (state = ? AND lease_until <= ?)",
		ReportPending, now, ReportInflight, now).Order("next_at, id").Limit(limit).Find(&out).Error
	return out, err
}
func (t *sqlTx) BlockedReports(sessionID string) ([]Report, error) {
	var out []Report
	err := t.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("session_id = ? AND state = ?", sessionID, ReportBlocked).Find(&out).Error
	return out, err
}

func (t *sqlTx) Review(id string) (Review, bool, error) { return lockOne[Review](t.db, id) }
func (t *sqlTx) SaveReview(r Review) error              { return upsert(t.db, &r) }
func (t *sqlTx) Reviews(state string, limit int) ([]Review, error) {
	var out []Review
	err := t.db.Where("state = ?", state).Order("created_at, id").Limit(limit).Find(&out).Error
	return out, err
}

func (t *sqlTx) Game(key string) (p.Snapshot, bool, error) { return storage.LockRoom(t.db, key) }
func (t *sqlTx) SaveGame(v p.Snapshot, ev p.Event) error   { return storage.SaveRoom(t.db, v, ev) }
