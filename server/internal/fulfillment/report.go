package fulfillment

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
)

// Reporter 调用 /api/live_data/ack。只有上游确认成功才返回 nil。
type Reporter interface {
	Ack(ctx context.Context, appID, roomID string, ackType int64, data string) error
}

// UpstreamError 携带上游错误码。
type UpstreamError struct {
	Code string
	Kind string
}

func (e *UpstreamError) Error() string { return "履约上报失败 " + e.Kind + " " + e.Code }

type ackItem struct {
	MsgID      string `json:"msg_id"`
	MsgType    string `json:"msg_type"`
	ClientTime int64  `json:"client_time"`
}

// Classify 归类上报失败。
func Classify(err error) (kind, code string) {
	var ue *UpstreamError
	if errors.As(err, &ue) {
		if ue.Kind != "" {
			return ue.Kind, ue.Code
		}
		return classifyCode(ue.Code), ue.Code
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return FailTimeout, ""
	}
	var ne net.Error
	if errors.As(err, &ne) {
		if ne.Timeout() {
			return FailTimeout, ""
		}
		return FailTransient, ""
	}
	if errors.Is(err, context.Canceled) {
		return FailTransient, ""
	}
	return FailUnknown, ""
}

func classifyCode(code string) string {
	switch code {
	case "4001015":
		return FailPermanent
	case "1":
		return FailUpstream
	case "401", "403":
		return FailAuth
	case "408", "429":
		return FailTransient
	}
	if n, err := strconv.Atoi(code); err == nil && n >= 500 && n < 600 {
		return FailTransient
	}
	return FailUnknown
}

// ReportDue 发送到期的履约上报，返回成功条数。
func (s *Service) ReportDue(ctx context.Context) (int, error) {
	if s.reporter == nil {
		return 0, ErrReporterDisabled
	}
	var list []Report
	if err := s.repo.Tx(ctx, func(tx Tx) (err error) {
		list, err = tx.DueReports(s.now(), s.opt.BatchSize)
		return err
	}); err != nil {
		return 0, err
	}
	sent := 0
	for _, cand := range list {
		if err := ctx.Err(); err != nil {
			return sent, err
		}
		ok, err := s.reportOne(ctx, cand)
		if err != nil && !errors.Is(err, ErrLeaseLost) {
			return sent, err
		}
		if ok {
			sent++
		}
	}
	return sent, nil
}

func (s *Service) reportOne(ctx context.Context, cand Report) (bool, error) {
	owner := randomID(16)
	var r Report
	var e Event
	claimed := false
	err := s.repo.Tx(ctx, func(tx Tx) error {
		claimed = false
		now := s.now()
		if _, _, err := tx.Room(cand.RoomKey); err != nil {
			return err
		}
		cur, ok, err := tx.Report(cand.ID)
		if err != nil || !ok || !reportDue(cur, now) {
			return err
		}
		e, ok, err = tx.Event(cur.EventID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		if cur.ClientTime <= 0 || !Supported(e.MsgType) {
			return s.failReport(tx, cur, e.AppID, FailPermanent, "", now, true)
		}
		if cur.Attempts >= s.opt.ReportMaxTries {
			kind := cur.LastFail
			if kind == "" {
				kind = FailTimeout
			}
			return s.failReport(tx, cur, e.AppID, kind, cur.LastCode, now, true)
		}
		cur.State = ReportInflight
		cur.Attempts++
		cur.LeaseOwner = owner
		cur.LeaseUntil = now + s.opt.ReportLease.Milliseconds()
		if err := tx.SaveReport(cur); err != nil {
			return err
		}
		r, claimed = cur, true
		return nil
	})
	if err != nil || !claimed {
		return false, err
	}

	data, _ := json.Marshal([]ackItem{{MsgID: e.MsgID, MsgType: e.MsgType, ClientTime: r.ClientTime}})
	sendErr := s.send(ctx, e.AppID, e.RoomID, r.AckType, string(data))

	err = s.repo.Tx(context.WithoutCancel(ctx), func(tx Tx) error {
		now := s.now()
		if _, _, err := tx.Room(r.RoomKey); err != nil {
			return err
		}
		cur, ok, err := tx.Report(r.ID)
		if err != nil {
			return err
		}
		if !ok || cur.State != ReportInflight || cur.LeaseOwner != owner {
			return ErrLeaseLost
		}
		if sendErr != nil {
			kind, code := Classify(sendErr)
			return s.failReport(tx, cur, e.AppID, kind, code, now, kind == FailPermanent || cur.Attempts >= s.opt.ReportMaxTries)
		}
		cur.State, cur.DoneAt, cur.LeaseOwner, cur.LeaseUntil = ReportSucceeded, now, "", 0
		cur.LastFail, cur.LastCode = "", ""
		if err := tx.SaveReport(cur); err != nil {
			return err
		}
		if cur.AckType == AckReceived {
			next, ok, err := tx.Report(reportID(cur.EventID, AckProcessed))
			if err != nil {
				return err
			}
			if ok && next.State == ReportWaiting {
				next.State, next.NextAt = ReportPending, now
				return tx.SaveReport(next)
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return sendErr == nil, nil
}

func (s *Service) send(ctx context.Context, appID, roomID string, ackType int64, data string) error {
	ctx, cancel := context.WithTimeout(ctx, s.opt.ReportTimeout)
	defer cancel()
	ch := make(chan error, 1)
	go func() { ch <- s.reporter.Ack(ctx, appID, roomID, ackType, data) }()
	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) failReport(tx Tx, r Report, appID, kind, code string, now int64, final bool) error {
	r.LastFail, r.LastCode, r.LeaseOwner, r.LeaseUntil = kind, code, "", 0
	if final {
		r.State = ReportReview
		if err := tx.SaveReport(r); err != nil {
			return err
		}
		detail := "ack_type=" + strconv.FormatInt(r.AckType, 10)
		if code != "" {
			detail += " code=" + code
		}
		return s.review(tx, r.EventID, r.RoomKey, appID, kind, r.ID, detail, now)
	}
	r.State = ReportPending
	r.NextAt = now + backoff(s.opt.ReportBackoff, s.opt.ReportMaxWait, r.Attempts).Milliseconds()
	return tx.SaveReport(r)
}

func (s *Service) OpenReviews(ctx context.Context, limit int) ([]Review, error) {
	var out []Review
	err := s.repo.Tx(ctx, func(tx Tx) (err error) {
		out, err = tx.Reviews(ReviewOpen, limit)
		return err
	})
	return out, err
}

const (
	ResolveRetry = "retry"
	ResolveClose = "close"
)

// ResolveReview 只允许重试已有真实回执的环节或关闭，不能把任何环节标记为成功。
func (s *Service) ResolveReview(ctx context.Context, id, action, operator, note string) error {
	if operator == "" || len(operator) > 64 || (action != ResolveRetry && action != ResolveClose) {
		return ErrReceipt
	}
	now := s.now()
	return s.repo.Tx(ctx, func(tx Tx) error {
		peek, ok, err := tx.PeekReview(id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		room, _, err := tx.Room(peek.RoomKey)
		if err != nil {
			return err
		}
		rv, _, err := tx.Review(id)
		if err != nil {
			return err
		}
		if rv.State != ReviewOpen {
			return ErrReceipt
		}
		e, ok, err := tx.Event(rv.EventID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		switch {
		case rv.Subject != rv.EventID:
			r, ok, err := tx.Report(rv.Subject)
			if err != nil {
				return err
			}
			if !ok || r.State != ReportReview {
				return ErrReceipt
			}
			if action == ResolveRetry {
				if r.ClientTime <= 0 {
					return ErrReceipt
				}
				r.State, r.Attempts, r.NextAt = ReportPending, 0, now
				err = tx.SaveReport(r)
			} else {
				err = closeReports(tx, e.ID, r.AckType, true)
			}
			if err != nil {
				return err
			}
		case rv.Category == FailDelivery:
			d, ok, err := tx.Delivery(e.ID)
			if err != nil {
				return err
			}
			if !ok || d.State != DeliveryReview {
				return ErrReceipt
			}
			if action == ResolveRetry {
				if room.SessionID != d.SessionID {
					return ErrSession
				}
				d.State = DeliveryPending
				if d.ReceivedAt != 0 {
					d.State = DeliveryReceived
				}
				d.Attempts = min(d.Attempts, 1)
				d.NextAt, d.DeadlineAt = now, now+s.opt.DeliveryDeadline.Milliseconds()
			} else {
				d.State = DeliveryClosed
				if err := closeReports(tx, e.ID, AckReceived, false); err != nil {
					return err
				}
			}
			if err := tx.SaveDelivery(d); err != nil {
				return err
			}
		default:
			if action == ResolveRetry {
				return ErrReceipt
			}
			if err := closeReports(tx, e.ID, AckReceived, rv.Category == FailBusiness); err != nil {
				return err
			}
			if rv.Category == FailSessionEnded {
				if err := closeReview(tx, e.ID+":"+FailDelivery, ResolveClose, operator, note, now); err != nil {
					return err
				}
			}
		}
		return closeReview(tx, id, action, operator, note, now)
	})
}

// closeReports 关闭尚未放行或已转人工的上报，已放行的真实回执继续上报。
func closeReports(tx Tx, eventID string, from int64, withReview bool) error {
	for ack := from; ack <= AckProcessed; ack++ {
		r, ok, err := tx.Report(reportID(eventID, ack))
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		state := r.State
		if state == ReportReview && !withReview {
			continue
		}
		if state == ReportWaiting && !withReview {
			continue
		}
		switch state {
		case ReportBlocked, ReportReview, ReportWaiting:
			r.State = ReportClosed
			if err := tx.SaveReport(r); err != nil {
				return err
			}
		}
	}
	return nil
}
