package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/payutil"
)

// UpsertCardBinLogic 负责新增或更新卡 BIN 字典（严格强制 BIN 长度 6~8 位纯数字，严防误入明文卡号违反 PCI 规范）。
type UpsertCardBinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertCardBinLogic 创建卡 BIN 写入处理器。
func NewUpsertCardBinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertCardBinLogic {
	return &UpsertCardBinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ValidateCardBIN 校验卡 BIN 必须为 6~8 位纯数字（PCI 红线：绝不允许保存超 8 位的卡号片段）。
func ValidateCardBIN(raw string) (string, error) {
	bin := strings.TrimSpace(raw)
	if len(bin) < 6 || len(bin) > 8 || countASCIIDigits(bin) != len(bin) {
		return "", status.Errorf(codes.InvalidArgument, "bin must be 6 to 8 digits (PCI BIN limit), got %q", raw)
	}
	return bin, nil
}

// UpsertCardBin 按唯一 BIN 编码新增或更新 t_card_bin 记录并写入审计日志。
func (l *UpsertCardBinLogic) UpsertCardBin(in *pb.UpsertCardBinReq) (*pb.UpsertCardBinResp, error) {
	bin, err := ValidateCardBIN(in.Bin)
	if err != nil {
		return nil, err
	}
	scheme := strings.ToUpper(strings.TrimSpace(in.CardScheme))
	if scheme == "" {
		return nil, status.Error(codes.InvalidArgument, "card_scheme is required")
	}
	cardTypeStr := cardTypeCodeToString(in.CardType)
	if cardTypeStr == "" {
		cardTypeStr = "CREDIT"
	}
	issuerCountry := ""
	if strings.TrimSpace(in.IssuerCountry) != "" {
		issuerCountry = payutil.NormalizeCountryCode(in.IssuerCountry)
		if issuerCountry == "" {
			return nil, status.Errorf(codes.InvalidArgument, "invalid issuer_country %q", in.IssuerCountry)
		}
	}
	cardCcy := ""
	if strings.TrimSpace(in.CardCurrency) != "" {
		cardCcy = payutil.NormalizeCurrencyCode(in.CardCurrency)
		if cardCcy == "" {
			return nil, status.Errorf(codes.InvalidArgument, "invalid card_currency %q", in.CardCurrency)
		}
	}

	existing, findErr := l.svcCtx.CardBinModel.FindOneByBin(l.ctx, bin)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query card bin %q failed: %v", bin, findErr)
	}

	row := &model.TCardBin{
		Bin:           bin,
		BinLen:        int64(len(bin)),
		CardScheme:    scheme,
		CardType:      cardTypeStr,
		IssuerName:    strings.TrimSpace(in.IssuerName),
		IssuerCountry: issuerCountry,
		Currency:      cardCcy,
		IsCommercial:  boolToInt64(in.IsCommercial),
		Status:        1,
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, insErr := l.svcCtx.CardBinModel.Insert(l.ctx, row)
		if insErr != nil {
			return nil, status.Errorf(codes.Internal, "insert card bin %q failed: %v", bin, insErr)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, mErr := json.Marshal(existing); mErr == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		row.CardTier = existing.CardTier
		if updErr := l.svcCtx.CardBinModel.Update(l.ctx, row); updErr != nil {
			return nil, status.Errorf(codes.Internal, "update card bin %q failed: %v", bin, updErr)
		}
	}

	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			ChannelCode:   "CARD_BIN_DICT",
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        "upsert card bin " + bin,
		})
	}

	if reloaded, rErr := l.svcCtx.CardBinModel.FindOneByBin(l.ctx, bin); rErr == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertCardBinResp{CardBin: buildCardBinInfo(row)}, nil
}
