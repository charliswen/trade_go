package logic

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
	"trade_go/pkg/idgen"
)

// BroadcastMerchantMessageLogic 负责向多个商户服务群或指定群批量发送通知（按 BotId+ChatId 去重防止重复刷屏）。
type BroadcastMerchantMessageLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewBroadcastMerchantMessageLogic 创建商户批量通知广播处理器。
func NewBroadcastMerchantMessageLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BroadcastMerchantMessageLogic {
	return &BroadcastMerchantMessageLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// BroadcastMerchantMessage 校验目标商户/群并去重投递通知，逐条记录投递结果。
func (l *BroadcastMerchantMessageLogic) BroadcastMerchantMessage(in *pb.BroadcastMerchantMessageReq) (*pb.BroadcastMerchantMessageResp, error) {
	content := strings.TrimSpace(in.Content)
	if content == "" {
		return nil, status.Error(codes.InvalidArgument, "content is required")
	}
	if len(in.MerchantIds) == 0 && len(in.GroupIds) == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_ids or group_ids is required")
	}
	if len(in.MerchantIds)+len(in.GroupIds) > 200 {
		return nil, status.Error(codes.InvalidArgument, "total target count exceeds limit 200")
	}

	var orConds []string
	var args []any
	if len(in.MerchantIds) > 0 {
		placeholders := make([]string, 0, len(in.MerchantIds))
		for _, mid := range in.MerchantIds {
			if mid == 0 {
				continue
			}
			placeholders = append(placeholders, "?")
			args = append(args, mid)
		}
		if len(placeholders) > 0 {
			orConds = append(orConds, fmt.Sprintf("(`group_type` = 2 AND `merchant_id` IN (%s))", strings.Join(placeholders, ",")))
		}
	}
	if len(in.GroupIds) > 0 {
		placeholders := make([]string, 0, len(in.GroupIds))
		for _, gid := range in.GroupIds {
			if gid == 0 {
				continue
			}
			placeholders = append(placeholders, "?")
			args = append(args, gid)
		}
		if len(placeholders) > 0 {
			orConds = append(orConds, fmt.Sprintf("`id` IN (%s)", strings.Join(placeholders, ",")))
		}
	}
	if len(orConds) == 0 {
		return nil, status.Error(codes.InvalidArgument, "no valid merchant_ids or group_ids provided")
	}

	query := fmt.Sprintf(
		"SELECT `id`,`group_code`,`group_name`,`group_type`,`im_platform`,`bot_id`,`external_chat_id`,`merchant_id`,`channel_code`,`locale`,`subscribed_scenes`,`enable_balance_query`,`enable_order_query`,`enable_success_rate`,`enable_fail_reason`,`enable_payout_confirm`,`enable_deposit_cmd`,`authorized_users`,`status`,`remark`,`updated_by`,`created_at`,`updated_at` FROM `t_im_group` WHERE `status` = 1 AND (%s) ORDER BY `id` ASC",
		strings.Join(orConds, " OR "),
	)
	var groups []model.TImGroup
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &groups, query, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query target im groups: %v", err)
	}
	if len(groups) == 0 {
		return nil, status.Error(codes.NotFound, "no enabled im groups matched targets")
	}

	sev := int64(in.Severity)
	if sev <= 0 {
		sev = 1
	}
	title := truncateStr(strings.TrimSpace(in.Title), 250)
	remark := strings.TrimSpace(in.Remark)
	bizRefNo := fmt.Sprintf("BC:%d", in.OperatorId)
	if remark != "" {
		bizRefNo = truncateStr(bizRefNo+":"+remark, 64)
	}

	resp := &pb.BroadcastMerchantMessageResp{
		TargetGroups: int64(len(groups)),
		Results:      make([]*pb.BroadcastTargetResult, 0, len(groups)),
	}
	seenTargets := make(map[string]string, len(groups)) // key: botId:externalChatId -> msgNo

	for i := range groups {
		grp := &groups[i]
		dedupKey := fmt.Sprintf("%d:%s", grp.BotId, strings.TrimSpace(grp.ExternalChatId))
		if prevMsgNo, dup := seenTargets[dedupKey]; dup {
			resp.DeduplicatedCount++
			resp.Results = append(resp.Results, &pb.BroadcastTargetResult{
				GroupId:        uint64(grp.Id),
				GroupCode:      grp.GroupCode,
				GroupName:      grp.GroupName,
				MerchantId:     uint64(grp.MerchantId),
				ExternalChatId: grp.ExternalChatId,
				MsgNo:          prevMsgNo,
				Status:         5, // 5: 同群去重跳过
				Deduplicated:   true,
			})
			continue
		}

		msgNo := l.svcCtx.IDGen.Next(idgen.PrefixNotifyIM)
		now := time.Now().UTC()
		idemKey := fmt.Sprintf("BC:%s:%d:%d:%d", grp.GroupCode, in.OperatorId, now.UnixNano(), grp.Id)
		task := &model.TImMessageTask{
			MsgNo:          msgNo,
			IdempotencyKey: idemKey,
			SceneCode:      "MERCHANT_BROADCAST",
			Severity:       sev,
			GroupId:        grp.Id,
			ImPlatform:     grp.ImPlatform,
			ExternalChatId: grp.ExternalChatId,
			BizRefNo:       bizRefNo,
			Title:          title,
			Content:        sql.NullString{String: content, Valid: true},
			Status:         1, // 1: 待发送
			NextRetryAt:    now,
		}
		res, err := l.svcCtx.MessageTaskModel.Insert(l.ctx, task)
		if err != nil {
			resp.FailedCount++
			resp.Results = append(resp.Results, &pb.BroadcastTargetResult{
				GroupId:        uint64(grp.Id),
				GroupCode:      grp.GroupCode,
				GroupName:      grp.GroupName,
				MerchantId:     uint64(grp.MerchantId),
				ExternalChatId: grp.ExternalChatId,
				Status:         4,
				Error:          truncateStr(err.Error(), 240),
			})
			continue
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			task.Id = id
		}

		deliverTaskMessage(l.ctx, l.svcCtx, grp, task, now)
		seenTargets[dedupKey] = msgNo

		if task.Status == 2 {
			resp.SentCount++
		} else if task.Status == 3 || task.Status == 4 {
			resp.FailedCount++
		}
		resp.Results = append(resp.Results, &pb.BroadcastTargetResult{
			GroupId:        uint64(grp.Id),
			GroupCode:      grp.GroupCode,
			GroupName:      grp.GroupName,
			MerchantId:     uint64(grp.MerchantId),
			ExternalChatId: grp.ExternalChatId,
			MsgNo:          msgNo,
			Status:         int32(task.Status),
			Error:          task.LastError,
		})
	}

	return resp, nil
}
