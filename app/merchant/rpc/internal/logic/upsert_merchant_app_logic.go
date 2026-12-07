package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/domain"
	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/outbox"
)

// UpsertMerchantAppLogic 负责新增或更新商户应用与独立站配置。
type UpsertMerchantAppLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertMerchantAppLogic 创建商户应用新增/编辑逻辑处理器。
func NewUpsertMerchantAppLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertMerchantAppLogic {
	return &UpsertMerchantAppLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertMerchantApp 按 id=0 新增（自动生成或校验 app_no）或按 id>0 编辑商户应用，写 Outbox 并失效缓存。
func (l *UpsertMerchantAppLogic) UpsertMerchantApp(in *pb.UpsertMerchantAppReq) (*pb.UpsertMerchantAppResp, error) {
	appName := strings.TrimSpace(in.AppName)
	if in.MerchantId == 0 || appName == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id and app_name are required")
	}
	if err := domain.ValidateMCC(in.Mcc); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if _, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId)); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}

	appType := in.AppType
	if appType < 1 || appType > 4 {
		appType = 1 // 1:Web独立站(默认)
	}
	st := in.Status
	if st < 1 || st > 3 {
		st = 1 // 1:正常(默认)
	}
	mcc := strings.TrimSpace(in.Mcc)
	domainVal := strings.TrimSpace(in.Domain)
	billingDesc := strings.TrimSpace(in.BillingDescriptor)
	remark := strings.TrimSpace(in.Remark)

	if in.Id == 0 {
		appNo, err := l.resolveAppNo(in.AppNo)
		if err != nil {
			return nil, err
		}
		var insertedID int64
		err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
			res, err := session.ExecCtx(ctx,
				`INSERT INTO t_merchant_app
					(merchant_id, app_no, app_name, app_type, domain, mcc, billing_descriptor, status, remark)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				in.MerchantId, appNo, appName, appType, domainVal, mcc, billingDesc, st, remark,
			)
			if err != nil {
				if isDuplicateEntryErr(err) {
					return status.Error(codes.AlreadyExists, "app_no already exists")
				}
				return err
			}
			id, err := res.LastInsertId()
			if err != nil {
				return err
			}
			insertedID = id

			eventID := l.svcCtx.IDGen.Next("EV")
			return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.app_upserted", appNo, map[string]any{
				"app_id":      insertedID,
				"app_no":      appNo,
				"merchant_id": in.MerchantId,
				"status":      st,
				"operator_id": in.OperatorId,
			})
		})
		if err != nil {
			if _, ok := status.FromError(err); ok {
				return nil, err
			}
			return nil, status.Errorf(codes.Internal, "create merchant app failed: %v", err)
		}

		created, err := l.svcCtx.AppModel.FindOne(l.ctx, insertedID)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load created merchant app failed: %v", err)
		}
		return &pb.UpsertMerchantAppResp{App: toMerchantAppInfo(created)}, nil
	}

	current, err := l.svcCtx.AppModel.FindOne(l.ctx, int64(in.Id))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant app not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant app failed: %v", err)
	}
	if current.MerchantId != int64(in.MerchantId) {
		return nil, status.Error(codes.NotFound, "merchant app not found for this merchant")
	}

	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		// app_no 创建后保持不可变，避免破坏已分配的 OpenAPI / 路由引用关系。
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_merchant_app
			 SET app_name = ?, app_type = ?, domain = ?, mcc = ?, billing_descriptor = ?, status = ?, remark = ?
			 WHERE id = ? AND merchant_id = ?`,
			appName, appType, domainVal, mcc, billingDesc, st, remark, current.Id, current.MerchantId,
		); err != nil {
			return err
		}

		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.app_upserted", current.AppNo, map[string]any{
			"app_id":      current.Id,
			"app_no":      current.AppNo,
			"merchant_id": current.MerchantId,
			"status":      st,
			"operator_id": in.OperatorId,
		})
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "update merchant app failed: %v", err)
	}

	if evictErr := l.svcCtx.AppModel.EvictCache(l.ctx, current.Id, current.AppNo); evictErr != nil {
		l.Errorf("evict merchant app cache failed: id=%d err=%v", current.Id, evictErr)
	}

	updated, err := l.svcCtx.AppModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload merchant app failed: %v", err)
	}
	return &pb.UpsertMerchantAppResp{App: toMerchantAppInfo(updated)}, nil
}

// resolveAppNo 校验手工指定的 app_no，或在留空时自动生成不重复的应用编号。
func (l *UpsertMerchantAppLogic) resolveAppNo(raw string) (string, error) {
	appNo := strings.TrimSpace(raw)
	if appNo != "" {
		if err := domain.ValidateAppNo(appNo); err != nil {
			return "", status.Error(codes.InvalidArgument, err.Error())
		}
		_, err := l.svcCtx.AppModel.FindOneByAppNo(l.ctx, appNo)
		if err == nil {
			return "", status.Error(codes.AlreadyExists, "app_no already exists")
		}
		if !errors.Is(err, model.ErrNotFound) {
			return "", status.Errorf(codes.Internal, "check app_no failed: %v", err)
		}
		return appNo, nil
	}

	for i := 0; i < 5; i++ {
		candidate, err := domain.GenerateAppNo()
		if err != nil {
			return "", status.Errorf(codes.Internal, "generate app_no failed: %v", err)
		}
		_, findErr := l.svcCtx.AppModel.FindOneByAppNo(l.ctx, candidate)
		if errors.Is(findErr, model.ErrNotFound) {
			return candidate, nil
		}
		if findErr != nil {
			return "", status.Errorf(codes.Internal, "check generated app_no failed: %v", findErr)
		}
	}
	return "", status.Error(codes.Aborted, "failed to allocate unique app_no after retries")
}
