package openapi

import (
	"context"
	"testing"

	"github.com/alibabacloud-go/tea/tea"
	sdk "github.com/bytedance/douyin-openapi-sdk-go/client"
	"livegame/internal/douyin/credential"
	"livegame/internal/fulfillment"
)

type ackSDK struct {
	fakeSDK
	resp *sdk.LiveDataAckResponse
	err  error
}

func (a *ackSDK) LiveDataAck(*sdk.LiveDataAckRequest) (*sdk.LiveDataAckResponse, error) {
	return a.resp, a.err
}

func TestReporterRequiresExplicitSuccess(t *testing.T) {
	api := &ackSDK{}
	c := &Client{cfg: credential.Config{Mode: credential.ModeSelf, Environment: "test"}, provider: fixed{credential.NewSecret(randomHex())}, api: api}
	r := c.Reporter()
	send := func() error { return r.Ack(context.Background(), "ttA", "1", 1, "[]") }

	api.resp = &sdk.LiveDataAckResponse{}
	if send() == nil {
		t.Fatal("缺少 err_no 不能算成功")
	}
	api.resp = &sdk.LiveDataAckResponse{ErrNo: tea.Int32(4001015)}
	if kind, _ := fulfillment.Classify(send()); kind != fulfillment.FailPermanent {
		t.Fatal("参数错误分类异常")
	}
	api.resp, api.err = nil, tea.NewSDKError(map[string]interface{}{"code": "1", "message": "x"})
	if kind, _ := fulfillment.Classify(send()); kind != fulfillment.FailUpstream {
		t.Fatal("上报错误分类异常")
	}
	api.resp, api.err = &sdk.LiveDataAckResponse{ErrNo: tea.Int32(0)}, nil
	if err := send(); err != nil {
		t.Fatal(err)
	}
}
