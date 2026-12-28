package openapi

import (
	"context"
	"errors"

	"livegame/internal/douyin/credential"
	"livegame/internal/fulfillment"
)

// Reporter 把官方履约接口适配为发件箱的上报器。
type Reporter struct{ c *Client }

func (c *Client) Reporter() Reporter { return Reporter{c} }

func (r Reporter) Ack(ctx context.Context, appID, roomID string, ackType int64, data string) error {
	err := r.c.Ack(ctx, appID, roomID, ackType, data)
	if err == nil {
		return nil
	}
	var ue *UpstreamError
	switch {
	case errors.As(err, &ue):
		return &fulfillment.UpstreamError{Code: ue.Code}
	case errors.Is(err, credential.ErrConfig), errors.Is(err, credential.ErrUnknownApp), errors.Is(err, credential.ErrDisabled):
		return &fulfillment.UpstreamError{Kind: fulfillment.FailAuth}
	case errors.Is(err, credential.ErrRefresh), errors.Is(err, credential.ErrCache),
		errors.Is(err, credential.ErrLockLost), errors.Is(err, credential.ErrWaitTimeout):
		return &fulfillment.UpstreamError{Kind: fulfillment.FailTransient}
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, ErrUpstream):
		return &fulfillment.UpstreamError{Kind: fulfillment.FailTransient}
	}
	return &fulfillment.UpstreamError{Kind: fulfillment.FailPermanent}
}
