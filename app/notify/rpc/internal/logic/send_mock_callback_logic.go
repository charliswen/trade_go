package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/app/notify/rpc/pb"
	"trade_go/pkg/httpx"
	"trade_go/pkg/idgen"
)

// SendMockCallbackLogic 负责发送授权测试模拟回调（严格隔离真实订单与账务），并完整落库审计记录。
type SendMockCallbackLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSendMockCallbackLogic 创建授权模拟回调处理器。
func NewSendMockCallbackLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendMockCallbackLogic {
	return &SendMockCallbackLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SendMockCallback 构造携带 X-Mock-Callback: true 标识的模拟报文推送至目标联调地址，并落库 t_notify_mock_log。
func (l *SendMockCallbackLogic) SendMockCallback(in *pb.SendMockCallbackReq) (*pb.SendMockCallbackResp, error) {
	targetURL := strings.TrimSpace(in.TargetUrl)
	if in.MerchantId == 0 || in.BizType <= 0 || targetURL == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id, biz_type and target_url are required")
	}
	// 入口先执行 SSRF 与传输协议校验，阻断内网探测与云元数据回显
	if err := httpx.ValidateOutboundURL(targetURL, l.svcCtx.OutboundURLOpts); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid target_url: %v", err)
	}

	mockNo := l.svcCtx.IDGen.Next(idgen.PrefixNotifyMock)
	mockOrderNo := strings.TrimSpace(in.MockOrderNo)
	if mockOrderNo == "" {
		mockOrderNo = "MOCK_" + mockNo
	}
	mockStatus := strings.ToUpper(strings.TrimSpace(in.MockStatus))
	if mockStatus == "" {
		mockStatus = "SUCCESS"
	}

	payloadJSON := strings.TrimSpace(in.PayloadJson)
	if payloadJSON == "" {
		raw, _ := json.Marshal(map[string]any{
			"mock":          true,
			"mock_no":       mockNo,
			"merchant_id":   in.MerchantId,
			"biz_type":      in.BizType,
			"mock_order_no": mockOrderNo,
			"status":        mockStatus,
		})
		payloadJSON = string(raw)
	}

	signType := dispatcher.SignTypeHMACSHA256
	if l.svcCtx.RSAPrivateKey != nil {
		signType = dispatcher.SignTypeRSA2
	}
	res := l.svcCtx.Dispatcher.Deliver(l.ctx, dispatcher.DeliverRequest{
		NotifyNo:      mockNo,
		EventType:     "MOCK_" + mockStatus,
		TargetURL:     targetURL,
		SignType:      signType,
		KeyVersion:    l.svcCtx.PlatformKeyVersion,
		RSAPrivateKey: l.svcCtx.RSAPrivateKey,
		SignSecret:    l.svcCtx.Config.Webhook.SignSecret,
		Payload:       []byte(payloadJSON),
		TraceID:       strings.TrimSpace(in.TraceId),
		IsMock:        true,
	})

	var isSucc int64
	if res.IsSuccess {
		isSucc = 1
	}
	opSource := in.OperatorSource
	if opSource != 1 && opSource != 2 {
		opSource = 1
	}

	_, err := l.svcCtx.MockLogModel.Insert(l.ctx, &model.TNotifyMockLog{
		MockNo:         mockNo,
		MerchantId:     int64(in.MerchantId),
		BizType:        int64(in.BizType),
		MockOrderNo:    mockOrderNo,
		MockStatus:     mockStatus,
		TargetUrl:      targetURL,
		PayloadJson:    sql.NullString{String: payloadJSON, Valid: true},
		HttpStatus:     int64(res.HTTPStatus),
		ResponseBody:   sql.NullString{String: res.ResponseBody, Valid: res.ResponseBody != ""},
		IsSuccess:      isSucc,
		ErrorMsg:       truncateStr(res.ErrorMsg, 500),
		CostMs:         maxInt64(res.CostMs, 0),
		OperatorId:     int64(in.OperatorId),
		OperatorSource: int64(opSource),
		ClientIp:       strings.TrimSpace(in.ClientIp),
		Reason:         truncateStr(strings.TrimSpace(in.Reason), 250),
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert mock callback audit log: %v", err)
	}

	return &pb.SendMockCallbackResp{
		MockNo:       mockNo,
		HttpStatus:   int32(res.HTTPStatus),
		IsSuccess:    res.IsSuccess,
		ResponseBody: res.ResponseBody,
	}, nil
}
