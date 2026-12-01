// Package logic 实现 channel-rpc 的核心业务逻辑，包括字典查询、通道管理、上游代收/代付转发及回调验签落库。
package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListCurrenciesLogic 处理全局币种字典列表查询。
type ListCurrenciesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCurrenciesLogic 创建币种查询逻辑处理器。
func NewListCurrenciesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCurrenciesLogic {
	return &ListCurrenciesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCurrencies 按排序字段升序返回币种列表，支持按启用状态筛选。
func (l *ListCurrenciesLogic) ListCurrencies(in *pb.ListCurrenciesReq) (*pb.ListCurrenciesResp, error) {
	sb := dbx.Builder().
		Select("id", "code", "numeric_code", "name", "symbol", "minor_unit", "status", "sort", "created_at", "updated_at").
		From("t_currency").
		OrderBy("sort ASC, id ASC")
	if in.Status > 0 {
		sb = sb.Where(sq.Eq{"status": in.Status})
	}
	query, args, err := sb.ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build currency sql failed: %v", err)
	}
	var rows []*model.TCurrency
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query currencies failed: %v", err)
	}
	items := make([]*pb.CurrencyInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.CurrencyInfo{
			Id:          uint64(r.Id),
			Code:        r.Code,
			NumericCode: r.NumericCode,
			Name:        r.Name,
			Symbol:      r.Symbol,
			MinorUnit:   int32(r.MinorUnit),
			Status:      int32(r.Status),
		})
	}
	return &pb.ListCurrenciesResp{Items: items}, nil
}
