package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListChannelBanksLogic 负责查询平台银行主字典与各上游渠道银行编码映射清单。
type ListChannelBanksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelBanksLogic 创建通道银行编码映射查询处理器。
func NewListChannelBanksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelBanksLogic {
	return &ListChannelBanksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelBanks 按国家码、通道编码、银行码与状态查询 t_channel_bank。
func (l *ListChannelBanksLogic) ListChannelBanks(in *pb.ListChannelBanksReq) (*pb.ListChannelBanksResp, error) {
	where := make([]string, 0, 4)
	args := make([]any, 0, 4)
	if c := strings.ToUpper(strings.TrimSpace(in.CountryCode)); c != "" {
		where = append(where, "`country_code` = ?")
		args = append(args, c)
	}
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, ch)
	}
	if bk := strings.ToUpper(strings.TrimSpace(in.BankCode)); bk != "" {
		where = append(where, "`bank_code` = ?")
		args = append(args, bk)
	}
	if in.Status > 0 {
		where = append(where, "`status` = ?")
		args = append(args, in.Status)
	}

	q := "SELECT `id`,`country_code`,`bank_code`,`bank_name`,`bank_short_name`,`swift_bic`,`channel_code`,`channel_bank_code`," +
		"`support_payin`,`support_payout`,`status`,`created_at`,`updated_at` FROM `t_channel_bank`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY `country_code` ASC, `bank_code` ASC, `channel_code` ASC"

	var rows []model.TChannelBank
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel banks failed: %v", err)
	}

	items := make([]*pb.ChannelBankInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildChannelBankInfo(&rows[i]))
	}
	return &pb.ListChannelBanksResp{Items: items}, nil
}

func buildChannelBankInfo(r *model.TChannelBank) *pb.ChannelBankInfo {
	if r == nil {
		return nil
	}
	return &pb.ChannelBankInfo{
		Id:              uint64(r.Id),
		CountryCode:     r.CountryCode,
		BankCode:        r.BankCode,
		BankName:        r.BankName,
		BankShortName:   r.BankShortName,
		SwiftBic:        r.SwiftBic,
		ChannelCode:     r.ChannelCode,
		ChannelBankCode: r.ChannelBankCode,
		SupportPayin:    r.SupportPayin == 1,
		SupportPayout:   r.SupportPayout == 1,
		Status:          int32(r.Status),
		CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
