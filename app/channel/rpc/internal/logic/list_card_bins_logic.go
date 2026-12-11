package logic

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/dbx"
)

// ListCardBinsLogic 查询卡 BIN 字典（t_card_bin），支持按 BIN 前缀、卡组织、发卡行国家与卡类型分页筛选。
type ListCardBinsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCardBinsLogic 创建卡 BIN 字典查询处理器。
func NewListCardBinsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCardBinsLogic {
	return &ListCardBinsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCardBins 分页检索 t_card_bin 记录。
func (l *ListCardBinsLogic) ListCardBins(in *pb.ListCardBinsReq) (*pb.ListCardBinsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if bp := strings.TrimSpace(in.BinPrefix); bp != "" {
		cond = append(cond, sq.Like{"bin": bp + "%"})
	}
	if cs := strings.ToUpper(strings.TrimSpace(in.CardScheme)); cs != "" {
		cond = append(cond, sq.Eq{"card_scheme": cs})
	}
	if ic := strings.ToUpper(strings.TrimSpace(in.IssuerCountry)); ic != "" {
		cond = append(cond, sq.Eq{"issuer_country": ic})
	}
	if ct := cardTypeCodeToString(in.CardType); ct != "" {
		cond = append(cond, sq.Eq{"card_type": ct})
	}

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(1)").From("t_card_bin").Where(cond).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build card bin count sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count card bins failed: %v", err)
	}
	if total == 0 {
		return &pb.ListCardBinsResp{Total: 0}, nil
	}

	listSQL, listArgs, err := dbx.Builder().
		Select("id", "bin", "bin_len", "card_scheme", "card_type", "card_tier", "issuer_name",
			"issuer_country", "currency", "is_commercial", "status", "created_at", "updated_at").
		From("t_card_bin").
		Where(cond).
		OrderBy("bin ASC").
		Limit(size).
		Offset(offset).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build card bin list sql failed: %v", err)
	}
	var rows []model.TCardBin
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query card bins failed: %v", err)
	}

	items := make([]*pb.CardBinInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildCardBinInfo(&rows[i]))
	}
	return &pb.ListCardBinsResp{Total: total, Items: items}, nil
}

func buildCardBinInfo(r *model.TCardBin) *pb.CardBinInfo {
	if r == nil {
		return nil
	}
	return &pb.CardBinInfo{
		Id:            uint64(r.Id),
		Bin:           r.Bin,
		CardScheme:    r.CardScheme,
		CardType:      cardTypeStringToCode(r.CardType),
		IsCommercial:  r.IsCommercial == 1,
		IssuerName:    r.IssuerName,
		IssuerCountry: r.IssuerCountry,
		CardCurrency:  r.Currency,
		CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func cardTypeCodeToString(code int32) string {
	switch code {
	case 1:
		return "DEBIT"
	case 2:
		return "CREDIT"
	case 3:
		return "PREPAID"
	default:
		return ""
	}
}

func cardTypeStringToCode(raw string) int32 {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "DEBIT":
		return 1
	case "CREDIT":
		return 2
	case "PREPAID":
		return 3
	default:
		return 0
	}
}
