package logic

import (
	"context"
	"database/sql"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// GetAccountPolicyLogic 负责查询账户结算周期、保证金、预支额度与提现手续费策略。
type GetAccountPolicyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetAccountPolicyLogic 创建账户策略查询处理器。
func NewGetAccountPolicyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAccountPolicyLogic {
	return &GetAccountPolicyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetAccountPolicy 返回指定账户的策略配置；未配置时返回 exists=false 与默认 T+0 视图。
func (l *GetAccountPolicyLogic) GetAccountPolicy(in *pb.GetAccountPolicyReq) (*pb.GetAccountPolicyResp, error) {
	if in.AccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "account_id is required")
	}
	acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, in.AccountId)
	if err != nil {
		return nil, err
	}

	p, err := l.svcCtx.AccountPolicyModel.FindOneByAccountId(l.ctx, int64(in.AccountId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) || errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
			return &pb.GetAccountPolicyResp{
				Exists: false,
				Policy: defaultAccountPolicyPB(acc),
			}, nil
		}
		return nil, status.Errorf(codes.Internal, "query account policy failed: %v", err)
	}
	return &pb.GetAccountPolicyResp{
		Exists: true,
		Policy: toAccountPolicyInfo(p),
	}, nil
}
