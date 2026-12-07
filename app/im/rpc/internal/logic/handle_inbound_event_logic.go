package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/command"
	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/idgen"
)

// HandleInboundEventLogic 处理来自 Telegram/Lark/Slack 的群双向指令与代付审批交互：
// 按消息唯一 ID 幂等去重 -> 匹配绑定群与功能开关 -> 校验审批白名单 -> 调用 ledger/payin/payout RPC -> 写审计日志。
type HandleInboundEventLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewHandleInboundEventLogic 创建 IM 入站事件处理器。
func NewHandleInboundEventLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandleInboundEventLogic {
	return &HandleInboundEventLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// HandleInboundEvent 解析群指令并安全路由至对应业务域 RPC 执行。
func (l *HandleInboundEventLogic) HandleInboundEvent(in *pb.HandleInboundEventReq) (*pb.HandleInboundEventResp, error) {
	chatID := strings.TrimSpace(in.ExternalChatId)
	msgID := strings.TrimSpace(in.ExternalMsgId)
	if chatID == "" {
		return nil, status.Error(codes.InvalidArgument, "external_chat_id is required")
	}
	if msgID == "" {
		msgID = l.svcCtx.IDGen.Next("EM")
	}

	// 1. 消息唯一 ID 幂等防重
	if dup, err := l.svcCtx.CommandLogModel.FindOneByImPlatformExternalChatIdExternalMsgId(l.ctx, int64(in.ImPlatform), chatID, msgID); err == nil && dup != nil {
		return &pb.HandleInboundEventResp{
			CmdNo:      dup.CmdNo,
			ExecStatus: 5, // 5: 重复忽略
			ReplyText:  dup.ReplySummary,
		}, nil
	}

	// 2. 解析指令与匹配绑定群
	parsed := command.Parse(in.RawText)
	cmdNo := l.svcCtx.IDGen.Next(idgen.PrefixIMCommand)

	var grp *model.TImGroup
	if botCode := strings.TrimSpace(in.BotCode); botCode != "" {
		if bot, err := l.svcCtx.BotModel.FindOneByBotCode(l.ctx, botCode); err == nil && bot != nil {
			if g, gErr := l.svcCtx.GroupModel.FindOneByImPlatformExternalChatIdBotId(l.ctx, int64(in.ImPlatform), chatID, bot.Id); gErr == nil {
				grp = g
			}
		}
	}
	if grp == nil {
		var rows []model.TImGroup
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
			"SELECT `id`,`group_code`,`group_name`,`group_type`,`im_platform`,`bot_id`,`external_chat_id`,`merchant_id`,`channel_code`,`locale`,`subscribed_scenes`,`enable_balance_query`,`enable_order_query`,`enable_success_rate`,`enable_fail_reason`,`enable_payout_confirm`,`enable_deposit_cmd`,`authorized_users`,`status`,`remark`,`updated_by`,`created_at`,`updated_at` FROM `t_im_group` WHERE `im_platform` = ? AND `external_chat_id` = ? AND `status` = 1 LIMIT 1",
			in.ImPlatform, chatID,
		); err == nil && len(rows) > 0 {
			grp = &rows[0]
		}
	}

	execStatus := int64(1) // 1: 成功
	reply := ""
	var groupID, merchantID int64
	if grp == nil {
		execStatus = 2 // 2: 鉴权/开关拒绝
		reply = "group not registered or disabled"
	} else {
		groupID = grp.Id
		merchantID = grp.MerchantId
		execStatus, reply = l.executeCommand(grp, parsed, in)
	}

	_, _ = l.svcCtx.CommandLogModel.Insert(l.ctx, &model.TImCommandLog{
		CmdNo:          cmdNo,
		ImPlatform:     int64(in.ImPlatform),
		GroupId:        groupID,
		ExternalChatId: chatID,
		ExternalMsgId:  msgID,
		SenderUserId:   strings.TrimSpace(in.SenderUserId),
		SenderUsername: strings.TrimSpace(in.SenderUsername),
		CommandType:    parsed.Type,
		MerchantId:     merchantID,
		BizRefNo:       truncateStr(parsed.Target, 64),
		RawText:        truncateStr(strings.TrimSpace(in.RawText), 1000),
		ExecStatus:     execStatus,
		ReplySummary:   truncateStr(reply, 500),
		TraceId:        strings.TrimSpace(in.TraceId),
	})

	return &pb.HandleInboundEventResp{
		CmdNo:      cmdNo,
		ExecStatus: int32(execStatus),
		ReplyText:  reply,
	}, nil
}

func (l *HandleInboundEventLogic) executeCommand(grp *model.TImGroup, parsed command.Parsed, in *pb.HandleInboundEventReq) (int64, string) {
	switch parsed.Type {
	case command.CmdBalanceQuery:
		if grp.EnableBalanceQuery != 1 || grp.MerchantId == 0 {
			return 2, "balance query disabled or group not bound to merchant"
		}
		if l.svcCtx.LedgerRpc == nil {
			return 4, "ledger service unavailable"
		}
		resp, err := l.svcCtx.LedgerRpc.ListAccounts(l.ctx, &ledgerpb.ListAccountsReq{
			Page: 1, PageSize: 20, OwnerType: 1, OwnerId: uint64(grp.MerchantId), Currency: parsed.Target,
		})
		if err != nil {
			return 4, "query balance failed: " + err.Error()
		}
		if len(resp.Items) == 0 {
			return 1, "no active balance account found"
		}
		var parts []string
		for _, a := range resp.Items {
			parts = append(parts, fmt.Sprintf("%s: avail=%s frozen=%s pending=%s", a.Currency, a.AvailableBalance, a.FrozenBalance, a.PendingBalance))
		}
		return 1, strings.Join(parts, " | ")

	case command.CmdOrderQuery:
		if grp.EnableOrderQuery != 1 {
			return 2, "order query disabled in this group"
		}
		if parsed.Target == "" {
			return 3, "usage: /order <PI...|PO...>"
		}
		if strings.HasPrefix(strings.ToUpper(parsed.Target), "PO") {
			if l.svcCtx.PayoutRpc == nil {
				return 4, "payout service unavailable"
			}
			resp, err := l.svcCtx.PayoutRpc.GetPayoutOrder(l.ctx, &payoutpb.GetPayoutOrderReq{
				OrderNo: parsed.Target, MerchantId: uint64(grp.MerchantId),
			})
			if err != nil {
				return 4, "query payout failed: " + err.Error()
			}
			o := resp.Order
			return 1, fmt.Sprintf("Payout %s | status=%d | apply=%s %s | success=%s", o.OrderNo, o.Status, o.ApplyAmount, o.Currency, o.SuccessAmount)
		}
		if l.svcCtx.PayinRpc == nil {
			return 4, "payin service unavailable"
		}
		resp, err := l.svcCtx.PayinRpc.GetPayinOrder(l.ctx, &payinpb.GetPayinOrderReq{
			OrderNo: parsed.Target, MerchantId: uint64(grp.MerchantId),
		})
		if err != nil {
			return 4, "query payin failed: " + err.Error()
		}
		o := resp.Order
		return 1, fmt.Sprintf("Payin %s | status=%d | amount=%s %s | paid=%s", o.OrderNo, o.Status, o.Amount, o.Currency, o.ActualPaidAmount)

	case command.CmdPayoutApprove, command.CmdPayoutReject:
		if grp.EnablePayoutConfirm != 1 {
			return 2, "payout confirmation disabled in this group"
		}
		if !command.IsAuthorizedUser(grp.AuthorizedUsers.String, in.SenderUserId, in.SenderUsername) {
			return 2, "sender not in authorized_users whitelist"
		}
		if parsed.Target == "" {
			return 3, "usage: /approve <CF...|PO...> [remark]"
		}
		if l.svcCtx.PayoutRpc == nil {
			return 4, "payout service unavailable"
		}
		approved := parsed.Type == command.CmdPayoutApprove
		req := &payoutpb.ApproveConfirmReq{
			TraceId:       strings.TrimSpace(in.TraceId),
			Approved:      approved,
			ConfirmedBy:   firstNonEmpty(strings.TrimSpace(in.SenderUsername), strings.TrimSpace(in.SenderUserId)),
			SourceChannel: int32(in.ImPlatform) + 1, // 2:Telegram; 3:Lark
			Remark:        parsed.ExtraArg,
		}
		if strings.HasPrefix(strings.ToUpper(parsed.Target), "CF") {
			req.ConfirmNo = parsed.Target
		} else {
			req.OrderNo = parsed.Target
		}
		resp, err := l.svcCtx.PayoutRpc.ApproveConfirm(l.ctx, req)
		if err != nil {
			return 4, "approve confirm failed: " + err.Error()
		}
		return 1, fmt.Sprintf("confirm=%s result confirm_status=%d order_status=%d", parsed.Target, resp.ConfirmStatus, resp.OrderStatus)

	default:
		return 3, "unsupported command (use /balance, /order, /approve, /reject)"
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
