package handler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/payin/rpc/payin"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/app/webhook/internal/config"
	"trade_go/app/webhook/internal/svc"
	"trade_go/pkg/health"
)

type stubPayinDisputeRPC struct {
	payin.Payin
	preDisputeCalls int
	disputeCalls    int
	lastPreReq      *payinpb.CreatePayinPreDisputeReq
	lastDisputeReq  *payinpb.CreatePayinDisputeReq
	err             error
}

func (s *stubPayinDisputeRPC) CreatePayinPreDispute(_ context.Context, in *payinpb.CreatePayinPreDisputeReq, _ ...grpc.CallOption) (*payinpb.CreatePayinPreDisputeResp, error) {
	s.preDisputeCalls++
	s.lastPreReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.CreatePayinPreDisputeResp{}, nil
}

func (s *stubPayinDisputeRPC) CreatePayinDispute(_ context.Context, in *payinpb.CreatePayinDisputeReq, _ ...grpc.CallOption) (*payinpb.CreatePayinDisputeResp, error) {
	s.disputeCalls++
	s.lastDisputeReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.CreatePayinDisputeResp{}, nil
}

// TestDispatchDisputeWebhookRouting 验证争议回调按事件类型路由至预拒付或正式拒付，并透传下游失败触发上游重试。
func TestDispatchDisputeWebhookRouting(t *testing.T) {
	stub := &stubPayinDisputeRPC{}
	svcCtx := &svc.ServiceContext{PayinRpc: stub}

	// 1. Ethoca/RDR 预警 -> 预拒付单
	err := dispatchDisputeWebhook(context.Background(), svcCtx, "tr-1", &chpb.ParseCallbackResp{
		ChannelCode:    "payplus",
		OrderNo:        "PI202612120001",
		ChannelOrderNo: "CH-1001",
		Currency:       "USD",
		Amount:         "88.00",
		RawCode:        "ETHOCA_ALERT",
		FailReason:     "Ethoca fraud alert",
	})
	if err != nil {
		t.Fatalf("pre-dispute dispatch failed: %v", err)
	}
	if stub.preDisputeCalls != 1 || stub.disputeCalls != 0 {
		t.Fatalf("want pre=1 dispute=0, got pre=%d dispute=%d", stub.preDisputeCalls, stub.disputeCalls)
	}
	if stub.lastPreReq.UpstreamEventId != "WH:payplus:CH-1001:ETHOCA_ALERT" {
		t.Fatalf("unexpected deterministic event id: %s", stub.lastPreReq.UpstreamEventId)
	}

	// 2. 正式拒付（含 CHARGEBACK 即使携带 fraud 原因也归类正式拒付）-> 正式拒付单
	err = dispatchDisputeWebhook(context.Background(), svcCtx, "tr-2", &chpb.ParseCallbackResp{
		ChannelCode:    "payplus",
		OrderNo:        "PI202612120002",
		ChannelOrderNo: "CH-1002",
		Currency:       "USD",
		Amount:         "120.00",
		RawCode:        "10.4",
		FailReason:     "CHARGEBACK_FRAUD_CARD_ABSENT",
	})
	if err != nil {
		t.Fatalf("formal dispute dispatch failed: %v", err)
	}
	if stub.disputeCalls != 1 || stub.lastDisputeReq.DisputeAmount != "120.00" {
		t.Fatalf("want dispute=1 amount=120.00, got calls=%d req=%+v", stub.disputeCalls, stub.lastDisputeReq)
	}

	// 3. 下游 RPC 报错必须向上透传，严禁静默返回 200 ACK
	stub.err = errors.New("db temporarily unavailable")
	if err := dispatchDisputeWebhook(context.Background(), svcCtx, "tr-3", &chpb.ParseCallbackResp{
		ChannelCode:    "payplus",
		ChannelOrderNo: "CH-1003",
		RawCode:        "4837",
	}); err == nil {
		t.Fatalf("expected downstream error to propagate for PSP retry")
	}
}

// TestRegisterHandlersProModeDisablesIMRoute 验证 Mode == "pro" 下公网 webhook 不注册 /webhook/im/* 路由。
func TestRegisterHandlersProModeDisablesIMRoute(t *testing.T) {
	srv := rest.MustNewServer(rest.RestConf{
		Host: "127.0.0.1",
		Port: 0,
	})
	defer srv.Stop()

	var cfg config.Config
	cfg.Mode = "pro"
	RegisterHandlers(srv, &svc.ServiceContext{
		Config:      cfg,
		HealthProbe: health.NewProbe("webhook-test", time.Second),
	})

	for _, rt := range srv.Routes() {
		if rt.Path == "/webhook/im/:platform/:bot_code" {
			t.Fatalf("pro mode must not register /webhook/im route: %+v", rt)
		}
	}
}
