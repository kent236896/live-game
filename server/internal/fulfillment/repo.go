package fulfillment

import (
	"context"

	p "livegame/internal/platform"
)

type Repo interface {
	Tx(ctx context.Context, fn func(Tx) error) error
}

// Tx 内的读取在 MySQL 上加行锁。调用方总是先锁 Room。
type Tx interface {
	Follow(id string) (FollowState, bool, error)
	SaveFollow(FollowState) error
	Room(id string) (Room, bool, error)
	EnsureRoom(r Room) (Room, error)
	SaveRoom(r Room) error

	Session(id string) (Session, bool, error)
	SessionByToken(hash string) (Session, bool, error)
	SaveSession(s Session) error

	Event(id string) (Event, bool, error)
	// PeekEvent 与 PeekReview 不加锁，只用于定位所属房间。
	PeekEvent(id string) (Event, bool, error)
	PeekReview(id string) (Review, bool, error)
	InsertEvent(e Event) error

	Delivery(id string) (Delivery, bool, error)
	SaveDelivery(d Delivery) error
	// OpenDeliveries 返回 seq 大于 after 的未完成投递；dueAt > 0 时只取到期项。
	OpenDeliveries(sessionID string, after, dueAt int64, limit int) ([]Delivery, error)
	ExpiredDeliveries(now int64, limit int) ([]Delivery, error)

	Report(id string) (Report, bool, error)
	SaveReport(r Report) error
	DueReports(now int64, limit int) ([]Report, error)
	BlockedReports(sessionID string) ([]Report, error)

	Review(id string) (Review, bool, error)
	SaveReview(r Review) error
	Reviews(state string, limit int) ([]Review, error)

	Game(key string) (p.Snapshot, bool, error)
	SaveGame(v p.Snapshot, ev p.Event) error
}

func openDelivery(d Delivery) bool {
	return d.State == DeliveryPending || d.State == DeliveryReceived
}
