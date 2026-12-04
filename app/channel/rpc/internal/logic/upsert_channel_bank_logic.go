package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// UpsertChannelBankLogic 负责新增或更新平台银行字典与上游渠道银行编码映射，并广播全集群热更新。
type UpsertChannelBankLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertChannelBankLogic 创建银行编码映射写入处理器。
func NewUpsertChannelBankLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertChannelBankLogic {
	return &UpsertChannelBankLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertChannelBank 按 (country_code, bank_code, channel_code) 幂等写入 t_channel_bank 并淘汰映射缓存。
func (l *UpsertChannelBankLogic) UpsertChannelBank(in *pb.UpsertChannelBankReq) (*pb.UpsertChannelBankResp, error) {
	country := payutil.NormalizeCountryCode(in.CountryCode)
	if country == "" {
		return nil, status.Errorf(codes.InvalidArgument, "valid ISO country_code is required, got %q", in.CountryCode)
	}
	bankCode := strings.ToUpper(strings.TrimSpace(in.BankCode))
	bankName := strings.TrimSpace(in.BankName)
	if bankCode == "" || bankName == "" {
		return nil, status.Error(codes.InvalidArgument, "bank_code and bank_name are required")
	}
	chCode := strings.TrimSpace(in.ChannelCode)
	chBankCode := strings.TrimSpace(in.ChannelBankCode)
	if chCode != "" && chBankCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_bank_code is required when channel_code is specified")
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	existing, findErr := l.svcCtx.BankModel.FindOneByCountryCodeBankCodeChannelCode(l.ctx, country, bankCode, chCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query channel bank failed: %v", findErr)
	}

	row := &model.TChannelBank{
		CountryCode:     country,
		BankCode:        bankCode,
		BankName:        bankName,
		BankShortName:   strings.TrimSpace(in.BankShortName),
		SwiftBic:        strings.ToUpper(strings.TrimSpace(in.SwiftBic)),
		ChannelCode:     chCode,
		ChannelBankCode: chBankCode,
		SupportPayin:    boolToInt64(in.SupportPayin),
		SupportPayout:   boolToInt64(in.SupportPayout),
		Status:          st,
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, err := l.svcCtx.BankModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert channel bank failed: %v", err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, err := json.Marshal(existing); err == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if err := l.svcCtx.BankModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update channel bank failed: %v", err)
		}
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateBanks(l.ctx, chCode, country, "upsert_channel_bank:"+bankCode)
	}
	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			ChannelCode:   chCode,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
		})
	}

	if reloaded, err := l.svcCtx.BankModel.FindOne(l.ctx, row.Id); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertChannelBankResp{Bank: buildChannelBankInfo(row)}, nil
}
