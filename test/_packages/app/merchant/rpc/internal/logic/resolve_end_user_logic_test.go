package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/idgen"
)

type fakeEndUserModel struct {
	byID       map[uint64]*model.TMerchantEndUser
	byKey      map[string]*model.TMerchantEndUser
	byPlat     map[string]*model.TMerchantEndUser
	nextID     uint64
	dupOnceKey string
	updateCnt  int
}

func newFakeEndUserModel() *fakeEndUserModel {
	return &fakeEndUserModel{
		byID:   make(map[uint64]*model.TMerchantEndUser),
		byKey:  make(map[string]*model.TMerchantEndUser),
		byPlat: make(map[string]*model.TMerchantEndUser),
		nextID: 1,
	}
}

func (f *fakeEndUserModel) key(mid uint64, uid string) string {
	return string(rune(mid)) + "|" + uid
}

type fakeSQLResult int64

func (r fakeSQLResult) LastInsertId() (int64, error) { return int64(r), nil }
func (r fakeSQLResult) RowsAffected() (int64, error) { return 1, nil }

func (f *fakeEndUserModel) Insert(_ context.Context, data *model.TMerchantEndUser) (sql.Result, error) {
	k := f.key(data.MerchantId, data.MerchantUserId)
	if f.dupOnceKey == k {
		f.dupOnceKey = ""
		return nil, errors.New("Error 1062: Duplicate entry for key uk_merchant_user")
	}
	if _, exists := f.byKey[k]; exists {
		return nil, errors.New("Error 1062: Duplicate entry")
	}
	cp := *data
	cp.Id = f.nextID
	f.nextID++
	f.byID[cp.Id] = &cp
	f.byKey[k] = &cp
	f.byPlat[cp.PlatformUserNo] = &cp
	return fakeSQLResult(cp.Id), nil
}

func (f *fakeEndUserModel) FindOne(_ context.Context, id uint64) (*model.TMerchantEndUser, error) {
	row, ok := f.byID[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (f *fakeEndUserModel) FindOneByMerchantIdMerchantUserId(_ context.Context, merchantId uint64, merchantUserId string) (*model.TMerchantEndUser, error) {
	row, ok := f.byKey[f.key(merchantId, merchantUserId)]
	if !ok {
		return nil, model.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (f *fakeEndUserModel) FindOneByPlatformUserNo(_ context.Context, platformUserNo string) (*model.TMerchantEndUser, error) {
	row, ok := f.byPlat[platformUserNo]
	if !ok {
		return nil, model.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (f *fakeEndUserModel) Update(_ context.Context, data *model.TMerchantEndUser) error {
	cp := *data
	f.byID[cp.Id] = &cp
	f.byKey[f.key(cp.MerchantId, cp.MerchantUserId)] = &cp
	f.byPlat[cp.PlatformUserNo] = &cp
	f.updateCnt++
	return nil
}

func (f *fakeEndUserModel) Delete(_ context.Context, id uint64) error {
	delete(f.byID, id)
	return nil
}

// TestResolveEndUserCreateAndIncrementalMerge 验证终端用户首单建档生成 EU 编号并补全不合规资料，
// 以及后续同用户传入合法新字段时增量更新主档案、传入非法/空字段时不覆盖既有合规资料。
func TestResolveEndUserCreateAndIncrementalMerge(t *testing.T) {
	store := newFakeEndUserModel()
	gen, err := idgen.NewGenerator(1)
	if err != nil {
		t.Fatalf("new idgen: %v", err)
	}
	svcCtx := &svc.ServiceContext{
		EndUserModel: store,
		IDGen:        gen,
	}
	l := NewResolveEndUserLogic(context.Background(), svcCtx)

	// 1. 首次创建：传入非法邮箱与缺失地址 -> 生成 EU 编号并按国家补全，profile_source=2
	resp1, err := l.ResolveEndUser(&pb.ResolveEndUserReq{
		MerchantId:     1001,
		MerchantUserId: "m_user_001",
		UserSource:     1,
		CountryCode:    "US",
		FullName:       "John Doe",
		Email:          "not-an-email",
		Phone:          "0000000000",
	})
	if err != nil {
		t.Fatalf("first ResolveEndUser failed: %v", err)
	}
	if !resp1.Created || resp1.User == nil {
		t.Fatalf("expected Created=true and non-nil User, got %+v", resp1)
	}
	if !strings.HasPrefix(resp1.User.PlatformUserNo, idgen.PrefixEndUser) {
		t.Fatalf("expected platform_user_no prefix EU, got %q", resp1.User.PlatformUserNo)
	}
	if resp1.User.ProfileSource != 2 || !strings.Contains(resp1.User.GeneratedFields, "email") || !strings.Contains(resp1.User.GeneratedFields, "phone") {
		t.Fatalf("expected generated markers for email & phone, got source=%d fields=%q", resp1.User.ProfileSource, resp1.User.GeneratedFields)
	}
	origPlatformNo := resp1.User.PlatformUserNo

	// 2. 再次请求：传入合法新邮箱与新手机号 -> 保持原 platform_user_no，增量更新主档案并移除已替换字段的自动生成标记
	resp2, err := l.ResolveEndUser(&pb.ResolveEndUserReq{
		MerchantId:     1001,
		MerchantUserId: "m_user_001",
		CountryCode:    "US",
		Email:          "john.real@example.com",
		Phone:          "+14155559876",
	})
	if err != nil {
		t.Fatalf("second ResolveEndUser failed: %v", err)
	}
	if resp2.Created || resp2.User.PlatformUserNo != origPlatformNo {
		t.Fatalf("expected same platform_user_no %s with Created=false, got %+v", origPlatformNo, resp2)
	}
	if resp2.User.Email != "john.real@example.com" || resp2.User.Phone != "+14155559876" {
		t.Fatalf("expected valid incoming email/phone merged, got email=%q phone=%q", resp2.User.Email, resp2.User.Phone)
	}
	if strings.Contains(resp2.User.GeneratedFields, "email") || strings.Contains(resp2.User.GeneratedFields, "phone") {
		t.Fatalf("expected email/phone removed from generated_fields, got %q", resp2.User.GeneratedFields)
	}

	// 3. 第三次请求：传入非法邮箱与空手机 -> 严禁覆盖已有合规值，且不触发无意义 Update
	updatesBefore := store.updateCnt
	resp3, err := l.ResolveEndUser(&pb.ResolveEndUserReq{
		MerchantId:     1001,
		MerchantUserId: "m_user_001",
		Email:          "bad@@",
		Phone:          "123",
	})
	if err != nil {
		t.Fatalf("third ResolveEndUser failed: %v", err)
	}
	if resp3.User.Email != "john.real@example.com" || resp3.User.Phone != "+14155559876" {
		t.Fatalf("invalid incoming fields must not overwrite valid profile: got email=%q phone=%q", resp3.User.Email, resp3.User.Phone)
	}
	if store.updateCnt != updatesBefore {
		t.Fatalf("expected no DB update when incoming has no valid changes, updates before=%d after=%d", updatesBefore, store.updateCnt)
	}
}
