package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

// HandleInboundEventLogic 处理来自 Telegram/Lark/Slack/Custom 的群双向指令与代付审批交互：
// 按 bot_code 解密密钥并强制验签 -> 按平台协议解析报文 -> 消息唯一 ID 幂等去重 -> 匹配绑定群与功能开关 ->
// 校验审批白名单 -> 调用 ledger/payin/payout RPC -> 写审计日志。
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

// HandleInboundEvent 先校验机器人状态与平台入站签名（fail-closed），再解析群指令并安全路由至业务域 RPC。
func (l *HandleInboundEventLogic) HandleInboundEvent(in *pb.HandleInboundEventReq) (*pb.HandleInboundEventResp, error) {
	botCode := strings.TrimSpace(in.BotCode)
	if botCode == "" {
		return nil, status.Error(codes.InvalidArgument, "bot_code is required")
	}

	// 1. 强校验机器人存在、启用、平台一致并解密入站验签密钥（fail-closed）
	bot, err := l.svcCtx.BotModel.FindOneByBotCode(l.ctx, botCode)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "im bot %q not found", botCode)
		}
		return nil, status.Errorf(codes.Internal, "query im bot: %v", err)
	}
	if bot.Status != 1 {
		return nil, status.Errorf(codes.PermissionDenied, "im bot %q is disabled", botCode)
	}
	if bot.ImPlatform != int64(in.ImPlatform) {
		return nil, status.Errorf(codes.PermissionDenied, "im bot %q platform mismatch", botCode)
	}
	if !bot.SecretCiphertext.Valid || strings.TrimSpace(bot.SecretCiphertext.String) == "" {
		return nil, status.Errorf(codes.PermissionDenied, "im bot %q inbound secret not configured", botCode)
	}
	secretPlain, err := l.svcCtx.AEAD.Decrypt(bot.SecretCiphertext.String)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "decrypt im bot secret: %v", err)
	}
	if err := command.VerifyInboundSignature(in.ImPlatform, string(secretPlain), in.Headers, in.RawPayload, time.Now().UTC()); err != nil {
		return nil, status.Errorf(codes.PermissionDenied, "verify im inbound signature: %v", err)
	}

	// 2. 从平台原始 JSON 解析事件字段（若调用方已显式传入则仅补齐空字段）
	chatID := strings.TrimSpace(in.ExternalChatId)
	msgID := strings.TrimSpace(in.ExternalMsgId)
	senderUserID := strings.TrimSpace(in.SenderUserId)
	senderUsername := strings.TrimSpace(in.SenderUsername)
	rawText := strings.TrimSpace(in.RawText)

	if len(in.RawPayload) > 0 {
		evt, parseErr := command.ParseInboundPayload(in.ImPlatform, in.RawPayload)
		if parseErr != nil {
			if chatID == "" {
				return nil, status.Errorf(codes.InvalidArgument, "parse im payload: %v", parseErr)
			}
		} else if evt != nil {
			if chatID == "" {
				chatID = evt.ExternalChatID
			}
			if msgID == "" {
				msgID = evt.ExternalMsgID
			}
			if senderUserID == "" {
				senderUserID = evt.SenderUserID
			}
			if senderUsername == "" {
				senderUsername = evt.SenderUsername
			}
			if rawText == "" {
				rawText = evt.RawText
			}
		}
	}
	if chatID == "" {
		return nil, status.Error(codes.InvalidArgument, "external_chat_id is required")
	}
	if msgID == "" {
		msgID = l.svcCtx.IDGen.Next("EM")
	}

	// 3. 消息唯一 ID 幂等防重
	if dup, err := l.svcCtx.CommandLogModel.FindOneByImPlatformExternalChatIdExternalMsgId(l.ctx, int64(in.ImPlatform), chatID, msgID); err == nil && dup != nil {
		return &pb.HandleInboundEventResp{
			CmdNo:      dup.CmdNo,
			ExecStatus: 5, // 5: 重复忽略
			ReplyText:  dup.ReplySummary,
		}, nil
	}

	// 4. 解析指令并严格按 (platform, chat_id, bot.Id) 匹配绑定群，禁止跨机器人越权操作
	parsed := command.Parse(rawText)
	cmdNo := l.svcCtx.IDGen.Next(idgen.PrefixIMCommand)

	var grp *model.TImGroup
	if g, gErr := l.svcCtx.GroupModel.FindOneByImPlatformExternalChatIdBotId(l.ctx, int64(in.ImPlatform), chatID, bot.Id); gErr == nil && g != nil && g.Status == 1 {
		grp = g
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
		execStatus, reply = l.executeCommand(grp, parsed, strings.TrimSpace(in.TraceId), in.ImPlatform, senderUserID, senderUsername)
	}

	_, _ = l.svcCtx.CommandLogModel.Insert(l.ctx, &model.TImCommandLog{
		CmdNo:          cmdNo,
		ImPlatform:     int64(in.ImPlatform),
		GroupId:        groupID,
		ExternalChatId: chatID,
		ExternalMsgId:  msgID,
		SenderUserId:   senderUserID,
		SenderUsername: senderUsername,
		CommandType:    parsed.Type,
		MerchantId:     merchantID,
		BizRefNo:       truncateStr(parsed.Target, 64),
		RawText:        truncateStr(rawText, 1000),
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

func (l *HandleInboundEventLogic) executeCommand(grp *model.TImGroup, parsed command.Parsed, traceID string, imPlatform int32, senderUserID, senderUsername string) (int64, string) {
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
		if !command.IsAuthorizedUser(grp.AuthorizedUsers.String, senderUserID, senderUsername) {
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
			TraceId:       traceID,
			Approved:      approved,
			ConfirmedBy:   firstNonEmpty(senderUsername, senderUserID),
			SourceChannel: imPlatform + 1, // 2:Telegram; 3:Lark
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
