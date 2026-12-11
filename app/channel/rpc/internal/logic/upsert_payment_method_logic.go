package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// UpsertPaymentMethodLogic 负责维护全局支付方式字典（t_payment_method），支持新增、编辑与启停状态切换。
type UpsertPaymentMethodLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPaymentMethodLogic 创建支付方式字典写入处理器。
func NewUpsertPaymentMethodLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPaymentMethodLogic {
	return &UpsertPaymentMethodLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPaymentMethod 按 method_code 新增或更新支付方式及其代收/代付/退款/3DS 能力与启停状态。
func (l *UpsertPaymentMethodLogic) UpsertPaymentMethod(in *pb.UpsertPaymentMethodReq) (*pb.UpsertPaymentMethodResp, error) {
	code := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	name := strings.TrimSpace(in.Name)
	if code == "" {
		return nil, status.Error(codes.InvalidArgument, "method_code is required")
	}

	existing, findErr := l.svcCtx.MethodModel.FindOneByMethodCode(l.ctx, code)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payment method %q failed: %v", code, findErr)
	}
	if existing == nil && name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required when creating payment method")
	}

	cat := int64(in.Category)
	if cat <= 0 {
		if existing != nil {
			cat = existing.Category
		} else {
			cat = 2
		}
	}
	if name == "" && existing != nil {
		name = existing.Name
	}

	var bizScene int64
	switch {
	case in.SupportPayin && in.SupportPayout:
		bizScene = 3
	case in.SupportPayin:
		bizScene = 1
	case in.SupportPayout:
		bizScene = 2
	default:
		if existing != nil {
			bizScene = existing.BizScene
		} else {
			bizScene = 1
		}
	}

	st := int64(in.Status)
	if st != 1 && st != 2 {
		if existing != nil {
			st = existing.Status
		} else {
			st = 1
		}
	}
	sortVal := int64(in.Sort)
	if sortVal <= 0 && existing != nil {
		sortVal = existing.Sort
	}

	row := &model.TPaymentMethod{
		MethodCode:     code,
		Category:       cat,
		BizScene:       bizScene,
		Name:           name,
		I18nKey:        strings.TrimSpace(in.I18NKey),
		LogoUrl:        strings.TrimSpace(in.LogoUrl),
		SupportRefund:  boolToInt64(in.SupportRefund),
		SupportPreauth: boolToInt64(in.SupportPreauth),
		Support3Ds:     boolToInt64(in.Support_3Ds),
		Status:         st,
		Sort:           sortVal,
		Remark:         strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, insErr := l.svcCtx.MethodModel.Insert(l.ctx, row)
		if insErr != nil {
			return nil, status.Errorf(codes.Internal, "insert payment method %q failed: %v", code, insErr)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, mErr := json.Marshal(existing); mErr == nil {
			beforeSnap = string(b)
		}
		if row.I18nKey == "" {
			row.I18nKey = existing.I18nKey
		}
		if row.LogoUrl == "" {
			row.LogoUrl = existing.LogoUrl
		}
		row.Id = existing.Id
		if updErr := l.svcCtx.MethodModel.Update(l.ctx, row); updErr != nil {
			return nil, status.Errorf(codes.Internal, "update payment method %q failed: %v", code, updErr)
		}
	}

	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			ChannelCode:   "PAYMENT_METHOD_DICT",
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	return &pb.UpsertPaymentMethodResp{
		Method: &pb.PaymentMethodInfo{
			Id:            uint64(row.Id),
			MethodCode:    row.MethodCode,
			Category:      strconv.FormatInt(row.Category, 10),
			Name:          row.Name,
			SupportPayin:  row.BizScene == 1 || row.BizScene == 3,
			SupportPayout: row.BizScene == 2 || row.BizScene == 3,
			SupportRefund: row.SupportRefund == 1,
			Support_3Ds:   row.Support3Ds == 1,
			Status:        int32(row.Status),
		},
	}, nil
}
