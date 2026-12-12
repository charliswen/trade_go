package logic

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/money"
	"trade_go/pkg/userprofile"
)

// CreatePayoutLogic 负责调用上游适配器发起代付出款，并记录 T1~T4 分段耗时与脱敏报文到 t_channel_payout_log。
type CreatePayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreatePayoutLogic 创建上游代付出款逻辑处理器。
func NewCreatePayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayoutLogic {
	return &CreatePayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreatePayout 向指定上游渠道发起代付请求，并在网络异常或超时时严格返回 UNKNOWN，避免误触发余额退回。
func (l *CreatePayoutLogic) CreatePayout(in *pb.CreatePayoutReq) (*pb.CreatePayoutResp, error) {
	amt, err := money.Parse(in.Amount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid amount: %v", err)
	}

	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	// 记录分段耗时锚点：T1 接单时刻，T2 发起上游请求时刻
	t1 := time.Now().UTC()
	if in.T1UnixMs > 0 {
		t1 = time.UnixMilli(in.T1UnixMs).UTC()
	}
	t2 := time.Now().UTC()

	// 派发前通过 t_channel_bank 自动将平台标准银行码转换为上游渠道银行码
	mappedBankCode := resolveUpstreamBankCode(l.ctx, l.svcCtx, in.ChannelCode, in.CountryCode, in.BankCode)

	// 查询通道用户绑定复用或补全标准化收款人资料（如已缓存上游受益人编号则优先复用，免重复建档）
	chKey := strings.TrimSpace(in.ChannelCode)
	if chKey == "" {
		chKey = targetCode
	}
	resolvedProfile, cachedUpstreamUserID, reusedBinding := resolveChannelUser(
		l.ctx, l.svcCtx, 2, chKey, in.AccountCode, in.PlatformUserNo, in.OrderNo,
		userprofile.Profile{
			FirstName:   in.PayeeFirstName,
			LastName:    in.PayeeLastName,
			FullName:    in.AccountName,
			Email:       in.PayeeEmail,
			Phone:       in.PayeePhone,
			CountryCode: strings.ToUpper(in.CountryCode),
			State:       in.PayeeState,
			City:        in.PayeeCity,
			Street1:     in.PayeeStreet1,
			PostalCode:  in.PayeePostalCode,
			Birthday:    in.PayeeBirthday,
		},
	)
	accountName := strings.TrimSpace(in.AccountName)
	if accountName == "" {
		accountName = resolvedProfile.FullName
	}

	// 仅传入自定义通道/账号编码，由 Dispatcher 自动查库、校验启用状态、解密密钥并路由到对应适配器
	resp, callErr := l.svcCtx.Dispatcher.CreatePayout(l.ctx, targetCode, adapter.PayoutRequest{
		OrderNo:     in.OrderNo,
		MethodCode:  in.MethodCode,
		CountryCode: strings.ToUpper(in.CountryCode),
		Currency:    strings.ToUpper(in.Currency),
		MinorUnit:   in.MinorUnit,
		Amount:      amt,
		NotifyURL:   in.NotifyUrl,
		Beneficiary: adapter.BeneficiaryInfo{
			UserID:         in.MerchantUserId,
			PlatformUserNo: in.PlatformUserNo,
			UpstreamUserID: cachedUpstreamUserID,
			AccountType:    in.PayeeType,
			BankCode:       mappedBankCode,
			BankName:       in.BankName,
			BranchName:     in.BankBranch,
			AccountNo:      in.AccountNo,
			AccountName:    accountName,
			FirstName:      resolvedProfile.FirstName,
			LastName:       resolvedProfile.LastName,
			SWIFT:          in.SwiftBic,
			RoutingCode:    in.RoutingNo,
			Phone:          resolvedProfile.Phone,
			Email:          resolvedProfile.Email,
			Birthday:       resolvedProfile.Birthday,
			Address: &adapter.AddressInfo{
				Country:    resolvedProfile.CountryCode,
				State:      resolvedProfile.State,
				City:       resolvedProfile.City,
				Street1:    resolvedProfile.Street1,
				PostalCode: resolvedProfile.PostalCode,
			},
		},
		Extra: parseExtraJSON(in.ExtraJson),
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}

	t3 := time.Now().UTC()
	upstreamMs := t3.Sub(t2).Milliseconds()
	preMs := maxInt64(t2.Sub(t1).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chOrderNo, rawCode, rawMsg, reqPayload, respPayload, errMsg string
		bankRefNo, claimURL, claimToken                             string
		successAmtStr, failedAmtStr                                 string
		upstreamUserID                                              = cachedUpstreamUserID
		unclaimed, cancelable                                       bool
		httpStatus                                                  int64
		adapterErr                                                  *adapter.NormalizedError
	)
	if callErr != nil {
		// 资金安全铁律：代付传输失败/超时绝不可触发自动解冻退回，必须保留 UNKNOWN 由查单任务核实终态
		errMsg = callErr.Error()
		stdStatus = adapter.StatusUnknown
	} else if resp != nil {
		chOrderNo = resp.ChannelOrderNo
		stdStatus = resp.Status
		bankRefNo = resp.BankReferenceNo
		claimURL = resp.ClaimURL
		claimToken = resp.ClaimToken
		unclaimed = resp.Unclaimed
		cancelable = resp.Cancelable
		if strings.TrimSpace(resp.UpstreamUserID) != "" {
			upstreamUserID = strings.TrimSpace(resp.UpstreamUserID)
			if !reusedBinding || upstreamUserID != cachedUpstreamUserID {
				saveChannelUserBindingSafe(
					l.ctx, l.Logger, l.svcCtx, 2, chKey, in.AccountCode,
					in.PlatformUserNo, in.MerchantId, in.MerchantUserId, upstreamUserID, resolvedProfile,
				)
			}
		}
		if resp.SuccessAmount.IsPositive() {
			successAmtStr = resp.SuccessAmount.String()
		}
		if resp.FailedAmount.IsPositive() {
			failedAmtStr = resp.FailedAmount.String()
		}
		if resp.Error != nil {
			adapterErr = resp.Error
			rawCode = resp.Error.RawCode
			rawMsg = resp.Error.RawMessage
		}
		reqPayload = resp.Transport.MaskedRequest
		respPayload = resp.Transport.MaskedResponse
		httpStatus = int64(resp.Transport.HTTPStatus)
	}

	// 通过 t_channel_error_mapping 归一化代付错误码（若映射指示非终态失败，强制降级 UNKNOWN 保资金安全），
	// 并同步驱动滑动窗口熔断统计与日/月限额累计
	stdStatus, normErr := normalizeUpstreamError(l.ctx, l.svcCtx, in.ChannelCode, 2, rawCode, stdStatus, adapterErr)
	healthy := isChannelCallHealthy(callErr, stdStatus, normErr)
	recordCircuitOutcome(l.ctx, l.Logger, l.svcCtx, 2, in.ChannelCode, in.AccountCode, in.MethodCode, in.Currency, healthy, upstreamMs)
	recordAcceptedQuotaUsage(l.ctx, l.Logger, l.svcCtx, in.AccountCode, 2, in.MethodCode, in.CountryCode, in.Currency, in.ProductId, in.ProductCode, stdStatus, amt)

	t4 := time.Now().UTC()
	postMs := maxInt64(t4.Sub(t3).Milliseconds(), 0)
	totalMs := maxInt64(t4.Sub(t1).Milliseconds(), 0)
	var isTimeout int64
	if l.svcCtx.Config.LatencyTimeoutThresholdMs > 0 && upstreamMs >= l.svcCtx.Config.LatencyTimeoutThresholdMs {
		isTimeout = 1
	}

	logRec := &model.TChannelPayoutLog{
		TraceId:        in.TraceId,
		OrderNo:        in.OrderNo,
		MerchantId:     int64(in.MerchantId),
		ChannelOrderNo: chOrderNo,
		ChannelCode:    in.ChannelCode,
		AccountCode:    in.AccountCode,
		MethodCode:     in.MethodCode,
		Currency:       strings.ToUpper(in.Currency),
		Action:         "CREATE",
		TriggerType:    1, // 1: 系统实时触发
		HttpStatus:     httpStatus,
		ConsumeMs:      upstreamMs,
		T1At:           sql.NullTime{Time: t1, Valid: true},
		T2At:           sql.NullTime{Time: t2, Valid: true},
		T3At:           sql.NullTime{Time: t3, Valid: callErr == nil},
		T4At:           sql.NullTime{Time: t4, Valid: true},
		PreMs:          preMs,
		UpstreamMs:     upstreamMs,
		PostMs:         postMs,
		TotalMs:        totalMs,
		IsTimeout:      isTimeout,
		ReqPayload:     sql.NullString{String: reqPayload, Valid: reqPayload != ""},
		RespPayload:    sql.NullString{String: respPayload, Valid: respPayload != ""},
		RawCode:        rawCode,
		StdCode:        normErr.StdCode,
		ErrorMsg:       errMsg,
	}

	logID := insertPayoutLogSafe(l.ctx, l.Logger, l.svcCtx, logRec)

	return &pb.CreatePayoutResp{
		ChannelLogId:    logID,
		ChannelOrderNo:  chOrderNo,
		StandardStatus:  string(stdStatus),
		RawCode:         rawCode,
		RawMessage:      rawMsg,
		UpstreamMs:      upstreamMs,
		BankReferenceNo: bankRefNo,
		ClaimUrl:        claimURL,
		ClaimToken:      claimToken,
		Unclaimed:       unclaimed,
		Cancelable:      cancelable,
		StdCode:         normErr.StdCode,
		ErrorCategory:   normErr.ErrorCategory,
		IsFinalFail:     normErr.IsFinalFail,
		AllowFailover:   normErr.AllowFailover,
		I18NKey:         normErr.I18nKey,
		MappedBankCode:  mappedBankCode,
		SuccessAmount:   successAmtStr,
		FailedAmount:    failedAmtStr,
		UpstreamUserId:  upstreamUserID,
		PlatformUserNo:  in.PlatformUserNo,
	}, nil
}
