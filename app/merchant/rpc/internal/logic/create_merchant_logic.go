package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/outbox"
)

// CreateMerchantLogic 负责新建商户/代理/介绍人档案，并在同一本地事务内写入 Outbox 建户事件。
type CreateMerchantLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateMerchantLogic 创建商户开户逻辑处理器。
func NewCreateMerchantLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateMerchantLogic {
	return &CreateMerchantLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateMerchant 校验基础资料、自动拼接多级代理路径 agent_ids，并在事务内落库商户记录与 trade.merchant.created 事件。
func (l *CreateMerchantLogic) CreateMerchant(in *pb.CreateMerchantReq) (*pb.CreateMerchantResp, error) {
	merchantNo := strings.TrimSpace(in.MerchantNo)
	merchantName := strings.TrimSpace(in.MerchantName)
	if merchantNo == "" || merchantName == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_no and merchant_name are required")
	}

	mType := in.MerchantType
	if mType < 1 || mType > 3 {
		mType = 2 // 1:代理 2:直客商户(默认) 3:介绍人
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	locale := strings.TrimSpace(in.Locale)
	if locale == "" {
		locale = "en-US"
	}

	// 若指定了上级代理，则拼接完整的多级代理物化路径（如 ",1,5,"），便于后续按级分润与下级查询
	agentIds := ""
	if in.AgentId > 0 {
		parent, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.AgentId))
		if err != nil {
			return nil, status.Errorf(codes.NotFound, "parent agent %d not found", in.AgentId)
		}
		if parent.AgentIds != "" {
			agentIds = fmt.Sprintf("%s%d,", parent.AgentIds, parent.Id)
		} else {
			agentIds = fmt.Sprintf(",%d,", parent.Id)
		}
	}

	var insertedID int64
	err := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		const insertMerchantSQL = `INSERT INTO t_merchant
			(merchant_no, merchant_name, merchant_type, business_type, country_code, timezone, locale,
			 email, phone_code, phone, agent_id, agent_ids, status, payin_enabled, payout_enabled, withdraw,
			 remark, create_ip)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?)`

		res, err := session.ExecCtx(ctx, insertMerchantSQL,
			merchantNo, merchantName, mType, strings.TrimSpace(in.BusinessType),
			strings.ToUpper(strings.TrimSpace(in.CountryCode)), tz, locale,
			strings.TrimSpace(in.Email), strings.TrimSpace(in.PhoneCode), strings.TrimSpace(in.Phone),
			in.AgentId, agentIds,
			boolToInt64(in.PayinEnabled), boolToInt64(in.PayoutEnabled), boolToInt64(in.WithdrawEnabled),
			strings.TrimSpace(in.Remark), strings.TrimSpace(in.CreateIp),
		)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		insertedID = id

		// 在同一事务内写入 Outbox 事件，供账务/风控/报表等下游服务异步初始化商户数据
		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.created", merchantNo, map[string]any{
			"merchant_id":   insertedID,
			"merchant_no":   merchantNo,
			"merchant_type": mType,
			"operator_id":   in.OperatorId,
		})
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "create merchant failed: %v", err)
	}

	created, err := l.svcCtx.MerchantModel.FindOne(l.ctx, insertedID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load created merchant failed: %v", err)
	}
	return &pb.CreateMerchantResp{Merchant: toMerchantInfo(created)}, nil
}

var _ *model.TMerchant
