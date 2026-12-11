package logic

import (
	"context"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/go-sql-driver/mysql"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/domain"
	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/dbx"
)

type merchantBriefRow struct {
	Id           int64  `db:"id"`
	MerchantNo   string `db:"merchant_no"`
	MerchantName string `db:"merchant_name"`
}

type merchantGroupRow struct {
	MerchantId int64  `db:"merchant_id"`
	GroupId    int64  `db:"group_id"`
	GroupCode  string `db:"group_code"`
	GroupName  string `db:"group_name"`
}

type merchantKYBStatusRow struct {
	MerchantID uint64 `db:"merchant_id"`
	Status     int32  `db:"kyb_status"`
}

// enrichMerchantInfos 批量回填直属代理、开通币种、启用分组和 KYB 状态，避免逐户查库。
func enrichMerchantInfos(ctx context.Context, db sqlx.SqlConn, items []*pb.MerchantInfo) error {
	if db == nil || len(items) == 0 {
		return nil
	}

	merchantIDs := make([]uint64, 0, len(items))
	agentIDs := make([]uint64, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		if item.Id > 0 {
			merchantIDs = append(merchantIDs, item.Id)
		}
		if item.AgentId > 0 {
			agentIDs = append(agentIDs, item.AgentId)
		}
	}
	merchantIDs = domain.NormalizeUniqueIDs(merchantIDs)
	agentIDs = domain.NormalizeUniqueIDs(agentIDs)
	if len(merchantIDs) == 0 {
		return nil
	}

	// 1. 批量查询直属上级代理编号与名称。
	agentMap := make(map[uint64]merchantBriefRow, len(agentIDs))
	if len(agentIDs) > 0 {
		sqlStr, args, err := dbx.Builder().
			Select("`id`", "`merchant_no`", "`merchant_name`").
			From("`t_merchant`").
			Where(sq.Eq{"id": agentIDs}).
			ToSql()
		if err != nil {
			return status.Errorf(codes.Internal, "build agent brief query failed: %v", err)
		}
		var agents []merchantBriefRow
		if err := db.QueryRowsCtx(ctx, &agents, sqlStr, args...); err != nil {
			return status.Errorf(codes.Internal, "query agent briefs failed: %v", err)
		}
		for _, a := range agents {
			agentMap[uint64(a.Id)] = a
		}
	}

	// 2. 批量查询启用和停用币种，兼容状态快照与原有的启用权限列表。
	ccySQL, ccyArgs, err := dbx.Builder().
		Select("`merchant_id`", "`currency`", "`payin_enabled`", "`payout_enabled`", "`withdraw_enabled`", "`status`").
		From("`t_merchant_currency`").
		Where(sq.Eq{"merchant_id": merchantIDs}).
		OrderBy("`id` ASC").
		ToSql()
	if err != nil {
		return status.Errorf(codes.Internal, "build merchant currency query failed: %v", err)
	}
	var ccyRows []struct {
		merchantCurrencyRow
		Status int32 `db:"status"`
	}
	if err := db.QueryRowsCtx(ctx, &ccyRows, ccySQL, ccyArgs...); err != nil {
		return status.Errorf(codes.Internal, "query merchant currencies failed: %v", err)
	}
	ccyMap := make(map[uint64][]*pb.MerchantCurrencyPermission, len(merchantIDs))
	configMap := make(map[uint64][]*pb.MerchantCurrencyConfig, len(merchantIDs))
	for _, r := range ccyRows {
		mid := uint64(r.MerchantId)
		p := r.businessPermissions()
		configMap[mid] = append(configMap[mid], &pb.MerchantCurrencyConfig{
			Currency: r.Currency, PayinEnabled: p.Payin, PayoutEnabled: p.Payout, WithdrawEnabled: p.Withdraw, Status: r.Status,
		})
		if r.Status != 1 {
			continue
		}
		ccyMap[mid] = append(ccyMap[mid], &pb.MerchantCurrencyPermission{
			Currency: r.Currency, PayinEnabled: p.Payin, PayoutEnabled: p.Payout, WithdrawEnabled: p.Withdraw,
		})
	}

	// 3. 批量查询商户所属启用分组。
	grpSQL, grpArgs, err := dbx.Builder().
		Select("r.`merchant_id`", "g.`id` AS `group_id`", "g.`group_code`", "g.`group_name`").
		From("`t_merchant_group_rel` r").
		InnerJoin("`t_merchant_group` g ON g.`id` = r.`group_id`").
		Where(sq.And{
			sq.Eq{"r.merchant_id": merchantIDs},
			sq.Eq{"g.status": 1},
		}).
		OrderBy("g.`id` ASC").
		ToSql()
	if err != nil {
		return status.Errorf(codes.Internal, "build merchant group query failed: %v", err)
	}
	var grpRows []merchantGroupRow
	if err := db.QueryRowsCtx(ctx, &grpRows, grpSQL, grpArgs...); err != nil {
		return status.Errorf(codes.Internal, "query merchant groups failed: %v", err)
	}
	grpMap := make(map[uint64][]*pb.MerchantGroupBrief, len(merchantIDs))
	for _, r := range grpRows {
		mid := uint64(r.MerchantId)
		grpMap[mid] = append(grpMap[mid], &pb.MerchantGroupBrief{
			Id:        uint64(r.GroupId),
			GroupCode: r.GroupCode,
			GroupName: r.GroupName,
		})
	}

	kybSQL, kybArgs, err := dbx.Builder().
		Select("merchant_id", "kyb_status").
		From("t_merchant_kyb").
		Where(sq.Eq{"merchant_id": merchantIDs}).
		ToSql()
	if err != nil {
		return status.Errorf(codes.Internal, "build merchant KYB query failed: %v", err)
	}
	var kybRows []merchantKYBStatusRow
	if err := db.QueryRowsCtx(ctx, &kybRows, kybSQL, kybArgs...); err != nil {
		return status.Errorf(codes.Internal, "query merchant KYB statuses failed: %v", err)
	}
	kybMap := make(map[uint64]int32, len(kybRows))
	for _, r := range kybRows {
		kybMap[r.MerchantID] = r.Status
	}

	for _, item := range items {
		if item == nil {
			continue
		}
		if ag, ok := agentMap[item.AgentId]; ok {
			item.AgentNo = ag.MerchantNo
			item.AgentName = ag.MerchantName
		}
		item.CurrencyPermissions, item.CurrencyConfigs = ccyMap[item.Id], configMap[item.Id]
		if len(item.CurrencyPermissions) > 0 {
			item.Currencies = make([]string, 0, len(item.CurrencyPermissions))
			for _, p := range item.CurrencyPermissions {
				item.Currencies = append(item.Currencies, p.Currency)
			}
		}
		if grps := grpMap[item.Id]; len(grps) > 0 {
			item.Groups = grps
		}
		item.KybStatus = kybMap[item.Id]
	}
	return nil
}

// validateActiveGroups 校验传入商户组 ID 是否均存在且处于启用状态（status=1）。
func validateActiveGroups(ctx context.Context, db sqlx.SqlConn, groupIDs []uint64) error {
	ids := domain.NormalizeUniqueIDs(groupIDs)
	if len(ids) == 0 {
		return nil
	}
	sqlStr, args, err := dbx.Builder().
		Select("`id`").
		From("`t_merchant_group`").
		Where(sq.And{
			sq.Eq{"id": ids},
			sq.Eq{"status": 1},
		}).
		ToSql()
	if err != nil {
		return status.Errorf(codes.Internal, "build group check sql failed: %v", err)
	}
	var found []int64
	if err := db.QueryRowsCtx(ctx, &found, sqlStr, args...); err != nil {
		return status.Errorf(codes.Internal, "query merchant groups failed: %v", err)
	}
	if len(found) != len(ids) {
		return status.Error(codes.InvalidArgument, "one or more group_ids do not exist or are disabled")
	}
	return nil
}

// toMerchantAppInfo 将应用表实体转换为 gRPC 消息结构。
func toMerchantAppInfo(a *model.TMerchantApp) *pb.MerchantAppInfo {
	if a == nil {
		return nil
	}
	return &pb.MerchantAppInfo{
		Id:                uint64(a.Id),
		MerchantId:        uint64(a.MerchantId),
		AppNo:             a.AppNo,
		AppName:           a.AppName,
		AppType:           int32(a.AppType),
		Domain:            a.Domain,
		Mcc:               a.Mcc,
		BillingDescriptor: a.BillingDescriptor,
		Status:            int32(a.Status),
		Remark:            a.Remark,
		CreatedAt:         a.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:         a.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// isDuplicateEntryErr 判断是否为 MySQL 1062 唯一索引冲突错误。
func isDuplicateEntryErr(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}
