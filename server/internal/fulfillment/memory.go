package fulfillment

import (
	"context"
	"errors"
	"maps"
	"sort"
	"sync"

	p "livegame/internal/platform"
)

type memState struct {
	follows    map[string]FollowState
	rooms      map[string]Room
	sessions   map[string]Session
	events     map[string]Event
	deliveries map[string]Delivery
	reports    map[string]Report
	reviews    map[string]Review
	games      map[string]p.Snapshot
	gameEvents map[string]p.Event
}

func newMemState() *memState {
	return &memState{
		follows: map[string]FollowState{}, rooms: map[string]Room{}, sessions: map[string]Session{}, events: map[string]Event{},
		deliveries: map[string]Delivery{}, reports: map[string]Report{}, reviews: map[string]Review{},
		games: map[string]p.Snapshot{}, gameEvents: map[string]p.Event{},
	}
}

func (m *memState) clone() *memState {
	return &memState{
		follows: maps.Clone(m.follows), rooms: maps.Clone(m.rooms), sessions: maps.Clone(m.sessions), events: maps.Clone(m.events),
		deliveries: maps.Clone(m.deliveries), reports: maps.Clone(m.reports), reviews: maps.Clone(m.reviews),
		games: maps.Clone(m.games), gameEvents: maps.Clone(m.gameEvents),
	}
}

// MemoryRepo 是测试用的事务内存实现。
type MemoryRepo struct {
	mu    sync.Mutex
	state *memState
	// Fault 在每次写入和提交前调用，返回错误则整笔回滚。
	Fault func(op string) error
}

func NewMemoryRepo() *MemoryRepo { return &MemoryRepo{state: newMemState()} }

func (r *MemoryRepo) Tx(ctx context.Context, fn func(Tx) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t := &memTx{s: r.state.clone(), fault: r.Fault}
	if err := fn(t); err != nil {
		return err
	}
	if err := t.check("commit"); err != nil {
		return err
	}
	r.state = t.s
	return nil
}

func (r *MemoryRepo) SetFault(f func(string) error) {
	r.mu.Lock()
	r.Fault = f
	r.mu.Unlock()
}

func (r *MemoryRepo) PutGame(v p.Snapshot) {
	r.mu.Lock()
	r.state.games[v.Key] = v
	r.mu.Unlock()
}

func (r *MemoryRepo) GameState(key string) p.Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state.games[key]
}

type memTx struct {
	s     *memState
	fault func(string) error
}

func (t *memTx) check(op string) error {
	if t.fault == nil {
		return nil
	}
	return t.fault(op)
}

func get[T any](m map[string]T, id string) (T, bool, error) {
	v, ok := m[id]
	return v, ok, nil
}

func put[T any](t *memTx, op string, m map[string]T, id string, v T) error {
	if err := t.check(op); err != nil {
		return err
	}
	m[id] = v
	return nil
}

func (t *memTx) Room(id string) (Room, bool, error) { return get(t.s.rooms, id) }
func (t *memTx) EnsureRoom(r Room) (Room, error) {
	if old, ok := t.s.rooms[r.ID]; ok {
		return old, nil
	}
	return r, put(t, "room", t.s.rooms, r.ID, r)
}
func (t *memTx) SaveRoom(r Room) error { return put(t, "room", t.s.rooms, r.ID, r) }

func (t *memTx) Session(id string) (Session, bool, error) { return get(t.s.sessions, id) }
func (t *memTx) SessionByToken(hash string) (Session, bool, error) {
	for _, s := range t.s.sessions {
		if s.TokenHash == hash {
			return s, true, nil
		}
	}
	return Session{}, false, nil
}
func (t *memTx) SaveSession(s Session) error { return put(t, "session", t.s.sessions, s.ID, s) }

func (t *memTx) Event(id string) (Event, bool, error)       { return get(t.s.events, id) }
func (t *memTx) PeekEvent(id string) (Event, bool, error)   { return get(t.s.events, id) }
func (t *memTx) PeekReview(id string) (Review, bool, error) { return get(t.s.reviews, id) }
func (t *memTx) InsertEvent(e Event) error {
	if _, ok := t.s.events[e.ID]; ok {
		return errors.New("重复事件")
	}
	return put(t, "event", t.s.events, e.ID, e)
}

func (t *memTx) Delivery(id string) (Delivery, bool, error) { return get(t.s.deliveries, id) }
func (t *memTx) SaveDelivery(d Delivery) error {
	return put(t, "delivery", t.s.deliveries, d.ID, d)
}
func (t *memTx) OpenDeliveries(sessionID string, after, dueAt int64, limit int) ([]Delivery, error) {
	var out []Delivery
	for _, d := range t.s.deliveries {
		if d.SessionID == sessionID && openDelivery(d) && d.Seq > after && (dueAt == 0 || d.NextAt <= dueAt) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out[:min(limit, len(out))], nil
}
func (t *memTx) ExpiredDeliveries(now int64, limit int) ([]Delivery, error) {
	var out []Delivery
	for _, d := range t.s.deliveries {
		if openDelivery(d) && d.DeadlineAt <= now {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DeadlineAt < out[j].DeadlineAt })
	return out[:min(limit, len(out))], nil
}

func (t *memTx) Report(id string) (Report, bool, error) { return get(t.s.reports, id) }
func (t *memTx) SaveReport(r Report) error              { return put(t, "report", t.s.reports, r.ID, r) }
func (t *memTx) DueReports(now int64, limit int) ([]Report, error) {
	var out []Report
	for _, r := range t.s.reports {
		if reportDue(r, now) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].NextAt != out[j].NextAt {
			return out[i].NextAt < out[j].NextAt
		}
		return out[i].ID < out[j].ID
	})
	return out[:min(limit, len(out))], nil
}
func (t *memTx) BlockedReports(sessionID string) ([]Report, error) {
	var out []Report
	for _, r := range t.s.reports {
		if r.SessionID == sessionID && r.State == ReportBlocked {
			out = append(out, r)
		}
	}
	return out, nil
}

func (t *memTx) Review(id string) (Review, bool, error) { return get(t.s.reviews, id) }
func (t *memTx) SaveReview(r Review) error              { return put(t, "review", t.s.reviews, r.ID, r) }
func (t *memTx) Reviews(state string, limit int) ([]Review, error) {
	var out []Review
	for _, r := range t.s.reviews {
		if r.State == state {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
	})
	return out[:min(limit, len(out))], nil
}

func (t *memTx) Game(key string) (p.Snapshot, bool, error) { return get(t.s.games, key) }
func (t *memTx) SaveGame(v p.Snapshot, ev p.Event) error {
	k := ev.Room + "\x00" + ev.ID
	if _, ok := t.s.gameEvents[k]; ok {
		return errors.New("重复玩法事件")
	}
	if err := put(t, "game", t.s.gameEvents, k, ev); err != nil {
		return err
	}
	t.s.games[v.Key] = v
	return nil
}

func reportDue(r Report, now int64) bool {
	return (r.State == ReportPending && r.NextAt <= now) || (r.State == ReportInflight && r.LeaseUntil <= now)
}
