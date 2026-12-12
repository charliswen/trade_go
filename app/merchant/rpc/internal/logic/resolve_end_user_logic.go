package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/idgen"
	"trade_go/pkg/userprofile"
)

// ResolveEndUserLogic 负责商户终端用户主档案解析、平台统一用户编号（EU）转换以及合规资料校验与增量合并。
type ResolveEndUserLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewResolveEndUserLogic 创建终端用户主档案解析处理器。
func NewResolveEndUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ResolveEndUserLogic {
	return &ResolveEndUserLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ResolveEndUser 按 (merchant_id, merchant_user_id) 幂等查询或新建终端用户档案：
//   - 首次出现时生成平台统一编号 platform_user_no（EU 前缀），并按国家规则校验与补全资料；
//   - 已存在时仅将本次传入的新合法字段增量合并更新至主档案（不以非法/空值覆盖既有合规值），供新通道建档生效。
func (l *ResolveEndUserLogic) ResolveEndUser(in *pb.ResolveEndUserReq) (*pb.ResolveEndUserResp, error) {
	if in == nil || in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	merchantUserID := strings.TrimSpace(in.MerchantUserId)
	if merchantUserID == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_user_id is required")
	}
	if len(merchantUserID) > 128 {
		return nil, status.Error(codes.InvalidArgument, "merchant_user_id length exceeds 128")
	}

	userSource := int64(in.UserSource)
	if userSource != 2 {
		userSource = 1
	}

	incoming := userprofile.Profile{
		FirstName:   in.FirstName,
		LastName:    in.LastName,
		FullName:    in.FullName,
		Email:       in.Email,
		Phone:       in.Phone,
		CountryCode: in.CountryCode,
		State:       in.State,
		City:        in.City,
		Street1:     in.Street1,
		PostalCode:  in.PostalCode,
		Birthday:    in.Birthday,
	}

	existing, err := l.svcCtx.EndUserModel.FindOneByMerchantIdMerchantUserId(l.ctx, in.MerchantId, merchantUserID)
	if err == nil && existing != nil {
		cur := profileFromEndUserRow(existing)
		merged, changed := userprofile.MergeValidIncoming(cur, incoming)
		if changed {
			applyProfileToEndUserRow(existing, merged)
			// 商户以真实合法字段刷新主档案时，尝试剔除对应的自动补全标记；若仍有未替换补全项保持 profile_source=2。
			existing.GeneratedFields, existing.ProfileSource = refreshGeneratedFieldMarkers(existing.GeneratedFields, cur, merged)
			if updErr := l.svcCtx.EndUserModel.Update(l.ctx, existing); updErr != nil {
				l.Errorf("resolve_end_user: update merged profile failed merchant_id=%d user=%s err=%v",
					in.MerchantId, merchantUserID, updErr)
			}
		}
		return &pb.ResolveEndUserResp{
			User:    endUserRowToPB(existing),
			Created: false,
		}, nil
	}
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query merchant end user failed: %v", err)
	}

	// 首次出现该 (merchant_id, merchant_user_id)，生成平台统一用户编号并按目标国家补全缺失或不合规字段。
	platformUserNo := l.svcCtx.IDGen.Next(idgen.PrefixEndUser)
	norm := userprofile.Normalize(platformUserNo, incoming)
	profileSource := int64(1)
	if norm.HasGenerated {
		profileSource = 2
	}

	row := &model.TMerchantEndUser{
		MerchantId:      in.MerchantId,
		MerchantUserId:  merchantUserID,
		PlatformUserNo:  platformUserNo,
		UserSource:      userSource,
		FirstName:       norm.Profile.FirstName,
		LastName:        norm.Profile.LastName,
		FullName:        norm.Profile.FullName,
		Email:           norm.Profile.Email,
		Phone:           norm.Profile.Phone,
		CountryCode:     norm.Profile.CountryCode,
		State:           norm.Profile.State,
		City:            norm.Profile.City,
		Street1:         norm.Profile.Street1,
		PostalCode:      norm.Profile.PostalCode,
		Birthday:        norm.Profile.Birthday,
		ProfileSource:   profileSource,
		GeneratedFields: strings.Join(norm.GeneratedFields, ","),
	}

	res, insErr := l.svcCtx.EndUserModel.Insert(l.ctx, row)
	if insErr != nil {
		// 并发首单幂等兜底：唯一键冲突时回查已落库档案并返回，保证同一商户用户号始终映射唯一 platform_user_no。
		if isEndUserDuplicateErr(insErr) {
			again, qErr := l.svcCtx.EndUserModel.FindOneByMerchantIdMerchantUserId(l.ctx, in.MerchantId, merchantUserID)
			if qErr == nil && again != nil {
				return &pb.ResolveEndUserResp{
					User:    endUserRowToPB(again),
					Created: false,
				}, nil
			}
		}
		return nil, status.Errorf(codes.Internal, "insert merchant end user failed: %v", insErr)
	}
	if res != nil {
		if id, idErr := res.LastInsertId(); idErr == nil && id > 0 {
			row.Id = uint64(id)
		}
	}

	return &pb.ResolveEndUserResp{
		User:    endUserRowToPB(row),
		Created: true,
	}, nil
}

func profileFromEndUserRow(row *model.TMerchantEndUser) userprofile.Profile {
	return userprofile.Profile{
		FirstName:   row.FirstName,
		LastName:    row.LastName,
		FullName:    row.FullName,
		Email:       row.Email,
		Phone:       row.Phone,
		CountryCode: row.CountryCode,
		State:       row.State,
		City:        row.City,
		Street1:     row.Street1,
		PostalCode:  row.PostalCode,
		Birthday:    row.Birthday,
	}
}

func applyProfileToEndUserRow(row *model.TMerchantEndUser, p userprofile.Profile) {
	row.FirstName = p.FirstName
	row.LastName = p.LastName
	row.FullName = p.FullName
	row.Email = p.Email
	row.Phone = p.Phone
	row.CountryCode = p.CountryCode
	row.State = p.State
	row.City = p.City
	row.Street1 = p.Street1
	row.PostalCode = p.PostalCode
	row.Birthday = p.Birthday
}

func endUserRowToPB(row *model.TMerchantEndUser) *pb.EndUserProfileInfo {
	if row == nil {
		return nil
	}
	return &pb.EndUserProfileInfo{
		Id:              row.Id,
		MerchantId:      row.MerchantId,
		MerchantUserId:  row.MerchantUserId,
		PlatformUserNo:  row.PlatformUserNo,
		UserSource:      int32(row.UserSource),
		FirstName:       row.FirstName,
		LastName:        row.LastName,
		FullName:        row.FullName,
		Email:           row.Email,
		Phone:           row.Phone,
		CountryCode:     row.CountryCode,
		State:           row.State,
		City:            row.City,
		Street1:         row.Street1,
		PostalCode:      row.PostalCode,
		Birthday:        row.Birthday,
		ProfileSource:   int32(row.ProfileSource),
		GeneratedFields: row.GeneratedFields,
	}
}

// refreshGeneratedFieldMarkers 在商户通过新合法资料覆盖字段后，移除对应的自动生成标记。
func refreshGeneratedFieldMarkers(raw string, before, after userprofile.Profile) (string, int64) {
	if strings.TrimSpace(raw) == "" {
		return "", 1
	}
	replaced := map[string]bool{
		"country_code": before.CountryCode != after.CountryCode,
		"name":         before.FullName != after.FullName || before.FirstName != after.FirstName || before.LastName != after.LastName,
		"email":        before.Email != after.Email,
		"phone":        before.Phone != after.Phone,
		"state":        before.State != after.State,
		"city":         before.City != after.City,
		"street1":      before.Street1 != after.Street1,
		"postal_code":  before.PostalCode != after.PostalCode,
		"birthday":     before.Birthday != after.Birthday,
	}
	var kept []string
	for _, item := range strings.Split(raw, ",") {
		f := strings.TrimSpace(item)
		if f == "" || replaced[f] {
			continue
		}
		kept = append(kept, f)
	}
	if len(kept) == 0 {
		return "", 1
	}
	return strings.Join(kept, ","), 2
}

func isEndUserDuplicateErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate entry") || strings.Contains(msg, "1062")
}
