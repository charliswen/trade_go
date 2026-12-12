package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/pkg/userprofile"
)

// parseExtraJSON 将 RPC 透传的 extra_json 字符串反序列化为适配器扩展参数 map（非法或空串返回 nil）。
func parseExtraJSON(raw string) map[string]any {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil
	}
	return out
}

// resolveChannelUser 解析本次上游下单应使用的用户资料与已缓存的上游用户/受益人编号：
//   - 若 (platform_user_no, channel_code, account_code, biz_type) 已存在生效绑定记录且含 upstream_user_id，
//     优先复用已保存的 upstream_user_id 与上传资料快照（uploaded_profile_json），避免上游重复建档；
//   - 否则基于传入资料执行合规兜底校验，确保上传上游的姓名、邮箱、手机号与地址均符合国家规范。
func resolveChannelUser(
	ctx context.Context,
	svcCtx *svc.ServiceContext,
	bizType int64,
	channelCode, accountCode, platformUserNo, fallbackSeed string,
	incoming userprofile.Profile,
) (profile userprofile.Profile, upstreamUserID string, reused bool) {
	pNo := strings.TrimSpace(platformUserNo)
	chCode := strings.TrimSpace(channelCode)
	acctCode := strings.TrimSpace(accountCode)

	seed := pNo
	if seed == "" {
		seed = strings.TrimSpace(fallbackSeed)
	}

	if pNo != "" && chCode != "" && svcCtx != nil && svcCtx.UserBindingModel != nil {
		binding, err := svcCtx.UserBindingModel.FindOneByPlatformUserNoChannelCodeAccountCodeBizType(
			ctx, pNo, chCode, acctCode, bizType,
		)
		if err == nil && binding != nil && binding.Status == 1 && strings.TrimSpace(binding.UpstreamUserId) != "" {
			saved := incoming
			if binding.UploadedProfileJson.Valid && strings.TrimSpace(binding.UploadedProfileJson.String) != "" {
				var parsed userprofile.Profile
				if uErr := json.Unmarshal([]byte(binding.UploadedProfileJson.String), &parsed); uErr == nil {
					if parsed.CountryCode == "" {
						parsed.CountryCode = incoming.CountryCode
					}
					saved = parsed
				}
			}
			norm := userprofile.Normalize(seed, saved)
			return norm.Profile, strings.TrimSpace(binding.UpstreamUserId), true
		}
	}

	norm := userprofile.Normalize(seed, incoming)
	return norm.Profile, "", false
}

// saveChannelUserBindingSafe 在上游返回用户/受益人编号后，幂等写入或刷新 t_channel_user_binding 绑定记录，
// 便于同一平台用户在同通道/同子商户再次拉单时直接复用；落库失败仅记录告警日志，不阻断主交易响应。
func saveChannelUserBindingSafe(
	ctx context.Context,
	logger logx.Logger,
	svcCtx *svc.ServiceContext,
	bizType int64,
	channelCode, accountCode, platformUserNo string,
	merchantID uint64,
	merchantUserID, upstreamUserID string,
	uploadedProfile userprofile.Profile,
) {
	pNo := strings.TrimSpace(platformUserNo)
	uID := strings.TrimSpace(upstreamUserID)
	chCode := strings.TrimSpace(channelCode)
	acctCode := strings.TrimSpace(accountCode)
	if pNo == "" || uID == "" || chCode == "" || svcCtx == nil || svcCtx.UserBindingModel == nil {
		return
	}

	profileJSON, _ := json.Marshal(uploadedProfile)
	existing, err := svcCtx.UserBindingModel.FindOneByPlatformUserNoChannelCodeAccountCodeBizType(
		ctx, pNo, chCode, acctCode, bizType,
	)
	if err == nil && existing != nil {
		needUpdate := existing.UpstreamUserId != uID || existing.Status != 1 || !existing.UploadedProfileJson.Valid
		if needUpdate {
			existing.UpstreamUserId = uID
			existing.Status = 1
			existing.UploadedProfileJson = sql.NullString{String: string(profileJSON), Valid: len(profileJSON) > 0}
			if existing.MerchantId == 0 && merchantID > 0 {
				existing.MerchantId = merchantID
			}
			if existing.MerchantUserId == "" && merchantUserID != "" {
				existing.MerchantUserId = merchantUserID
			}
			if updErr := svcCtx.UserBindingModel.Update(ctx, existing); updErr != nil && logger != nil {
				logger.Errorf("save_channel_user_binding: update failed platform_user_no=%s channel=%s acct=%s err=%v",
					pNo, chCode, acctCode, updErr)
			}
		}
		return
	}
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		if logger != nil {
			logger.Errorf("save_channel_user_binding: query failed platform_user_no=%s channel=%s err=%v", pNo, chCode, err)
		}
		return
	}

	rec := &model.TChannelUserBinding{
		PlatformUserNo:      pNo,
		MerchantId:          merchantID,
		MerchantUserId:      strings.TrimSpace(merchantUserID),
		ChannelCode:         chCode,
		AccountCode:         acctCode,
		BizType:             bizType,
		UpstreamUserId:      uID,
		UploadedProfileJson: sql.NullString{String: string(profileJSON), Valid: len(profileJSON) > 0},
		Status:              1,
	}
	if _, insErr := svcCtx.UserBindingModel.Insert(ctx, rec); insErr != nil {
		if !isBindingDuplicateErr(insErr) && logger != nil {
			logger.Errorf("save_channel_user_binding: insert failed platform_user_no=%s channel=%s acct=%s err=%v",
				pNo, chCode, acctCode, insErr)
		}
	}
}

func isBindingDuplicateErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate entry") || strings.Contains(msg, "1062")
}
