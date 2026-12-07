package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

type groupCountRow struct {
	GroupId int64 `db:"group_id"`
	Cnt     int64 `db:"cnt"`
}

// ListMerchantGroupsLogic 负责分页查询商户分组及关联商户数量。
type ListMerchantGroupsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantGroupsLogic 创建商户分组列表查询逻辑处理器。
func NewListMerchantGroupsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantGroupsLogic {
	return &ListMerchantGroupsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantGroups 按状态与关键词分页查询商户分组，并批量统计各组绑定的商户数量。
func (l *ListMerchantGroupsLogic) ListMerchantGroups(in *pb.ListMerchantGroupsReq) (*pb.ListMerchantGroupsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		like := "%" + kw + "%"
		cond = append(cond, sq.Or{
			sq.Like{"group_code": like},
			sq.Like{"group_name": like},
		})
	}

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(*)").From("`t_merchant_group`").Where(cond).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build group count sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count merchant groups failed: %v", err)
	}
	if total == 0 {
		return &pb.ListMerchantGroupsResp{Total: 0}, nil
	}

	listSQL, listArgs, err := dbx.Builder().
		Select("`id`", "`group_code`", "`group_name`", "`status`", "`remark`", "`created_at`", "`updated_at`").
		From("`t_merchant_group`").
		Where(cond).
		OrderBy("`id` DESC").
		Limit(size).
		Offset(offset).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build group list sql failed: %v", err)
	}

	var rows []model.TMerchantGroup
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list merchant groups failed: %v", err)
	}

	groupIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		groupIDs = append(groupIDs, r.Id)
	}
	countMap := make(map[int64]int64, len(groupIDs))
	if len(groupIDs) > 0 {
		cntSQL, cntArgs, err := dbx.Builder().
			Select("`group_id`", "COUNT(*) AS `cnt`").
			From("`t_merchant_group_rel`").
			Where(sq.Eq{"group_id": groupIDs}).
			GroupBy("`group_id`").
			ToSql()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "build group rel count sql failed: %v", err)
		}
		var cntRows []groupCountRow
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &cntRows, cntSQL, cntArgs...); err != nil {
			return nil, status.Errorf(codes.Internal, "count merchant group members failed: %v", err)
		}
		for _, c := range cntRows {
			countMap[c.GroupId] = c.Cnt
		}
	}

	items := make([]*pb.MerchantGroupInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toMerchantGroupInfo(&rows[i], countMap[rows[i].Id]))
	}
	return &pb.ListMerchantGroupsResp{
		Total: total,
		Items: items,
	}, nil
}
