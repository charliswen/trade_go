package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/pkg/userprofile"
)

type fakeUserBindingModel struct {
	byID  map[uint64]*model.TChannelUserBinding
	byKey map[string]*model.TChannelUserBinding
	next  uint64
}

func newFakeUserBindingModel() *fakeUserBindingModel {
	return &fakeUserBindingModel{
		byID:  make(map[uint64]*model.TChannelUserBinding),
		byKey: make(map[string]*model.TChannelUserBinding),
		next:  1,
	}
}

func (f *fakeUserBindingModel) key(pNo, ch, acct string, biz int64) string {
	return fmt.Sprintf("%s|%s|%s|%d", pNo, ch, acct, biz)
}

type fakeBindingResult int64

func (r fakeBindingResult) LastInsertId() (int64, error) { return int64(r), nil }
func (r fakeBindingResult) RowsAffected() (int64, error) { return 1, nil }

func (f *fakeUserBindingModel) Insert(_ context.Context, data *model.TChannelUserBinding) (sql.Result, error) {
	k := f.key(data.PlatformUserNo, data.ChannelCode, data.AccountCode, data.BizType)
	if _, ok := f.byKey[k]; ok {
		return nil, errors.New("Error 1062: Duplicate entry")
	}
	cp := *data
	cp.Id = f.next
	f.next++
	f.byID[cp.Id] = &cp
	f.byKey[k] = &cp
	return fakeBindingResult(cp.Id), nil
}

func (f *fakeUserBindingModel) FindOne(_ context.Context, id uint64) (*model.TChannelUserBinding, error) {
	row, ok := f.byID[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (f *fakeUserBindingModel) FindOneByPlatformUserNoChannelCodeAccountCodeBizType(_ context.Context, platformUserNo, channelCode, accountCode string, bizType int64) (*model.TChannelUserBinding, error) {
	row, ok := f.byKey[f.key(platformUserNo, channelCode, accountCode, bizType)]
	if !ok {
		return nil, model.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (f *fakeUserBindingModel) Update(_ context.Context, data *model.TChannelUserBinding) error {
	cp := *data
	f.byID[cp.Id] = &cp
	f.byKey[f.key(cp.PlatformUserNo, cp.ChannelCode, cp.AccountCode, cp.BizType)] = &cp
	return nil
}

func (f *fakeUserBindingModel) Delete(_ context.Context, id uint64) error {
	delete(f.byID, id)
	return nil
}

// TestChannelUserBindingReuseAndIsolation 验证通道用户绑定表按 (platform_user_no, channel_code, account_code, biz_type) 隔离，
// 命中有效绑定时优先复用已存上游用户编号与建档资料快照，且失效绑定不参与复用并在重建后自动刷新。
func TestChannelUserBindingReuseAndIsolation(t *testing.T) {
	store := newFakeUserBindingModel()
	svcCtx := &svc.ServiceContext{UserBindingModel: store}
	ctx := context.Background()

	// 1. 首次查询未命中 -> 返回规范化后资料且 reused=false
	firstProfile, upID, reused := resolveChannelUser(
		ctx, svcCtx, 2, "PP_OUT_US", "PP_MID_1", "EU261212000010", "PO_1",
		userprofile.Profile{
			FullName:    "Alice Walker",
			Email:       "alice.orig@example.com",
			Phone:       "+14155551111",
			CountryCode: "US",
			State:       "CA",
			City:        "San Francisco",
			Street1:     "535 Mission St",
			PostalCode:  "94105",
		},
	)
	if reused || upID != "" || firstProfile.Email != "alice.orig@example.com" {
		t.Fatalf("unexpected cache miss result: reused=%v upID=%q profile=%+v", reused, upID, firstProfile)
	}

	// 2. 落库上游返回的受益人编号
	saveChannelUserBindingSafe(ctx, nil, svcCtx, 2, "PP_OUT_US", "PP_MID_1", "EU261212000010", 1001, "m_u_10", "BEN_100", firstProfile)

	// 3. 同一通道+同子商户+同业务类型再次查询：即便商户新传了不同邮箱，仍优先复用已建档资料与 BEN_100
	reusedProfile, reusedUpID, hit := resolveChannelUser(
		ctx, svcCtx, 2, "PP_OUT_US", "PP_MID_1", "EU261212000010", "PO_2",
		userprofile.Profile{
			FullName:    "Alice New",
			Email:       "alice.new@example.com",
			CountryCode: "US",
		},
	)
	if !hit || reusedUpID != "BEN_100" || reusedProfile.Email != "alice.orig@example.com" {
		t.Fatalf("expected cache hit reusing BEN_100 and original profile, got hit=%v upID=%q email=%q", hit, reusedUpID, reusedProfile.Email)
	}

	// 4. 切换到另一通道子商户（PP_MID_2）或代收业务（bizType=1）：隔离不串用，生效主档案的新合法资料
	otherProfile, otherUpID, otherHit := resolveChannelUser(
		ctx, svcCtx, 2, "PP_OUT_US", "PP_MID_2", "EU261212000010", "PO_3",
		userprofile.Profile{
			FullName:    "Alice New",
			Email:       "alice.new@example.com",
			CountryCode: "US",
		},
	)
	if otherHit || otherUpID != "" || otherProfile.Email != "alice.new@example.com" {
		t.Fatalf("expected isolation for PP_MID_2 using new profile, got hit=%v upID=%q email=%q", otherHit, otherUpID, otherProfile.Email)
	}

	// 5. 绑定失效（status=2）后不再复用，重新保存新 upstream_user_id 后自动恢复 status=1
	rec, _ := store.FindOneByPlatformUserNoChannelCodeAccountCodeBizType(ctx, "EU261212000010", "PP_OUT_US", "PP_MID_1", 2)
	rec.Status = 2
	_ = store.Update(ctx, rec)
	_, _, hitDisabled := resolveChannelUser(ctx, svcCtx, 2, "PP_OUT_US", "PP_MID_1", "EU261212000010", "PO_4", otherProfile)
	if hitDisabled {
		t.Fatal("disabled binding (status=2) must not be reused")
	}
	saveChannelUserBindingSafe(ctx, nil, svcCtx, 2, "PP_OUT_US", "PP_MID_1", "EU261212000010", 1001, "m_u_10", "BEN_200", otherProfile)
	_, reactivatedID, hitAgain := resolveChannelUser(ctx, svcCtx, 2, "PP_OUT_US", "PP_MID_1", "EU261212000010", "PO_5", firstProfile)
	if !hitAgain || reactivatedID != "BEN_200" {
		t.Fatalf("expected reactivated binding BEN_200, got hit=%v id=%q", hitAgain, reactivatedID)
	}
}
