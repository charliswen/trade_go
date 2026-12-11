package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/domain"
	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/crypto"
	"trade_go/pkg/outbox"
)

const (
	// systemRootRoleID 为 trade_merchant 种子数据内置最高权限角色 ID。
	systemRootRoleID int64 = 1000
	// defaultMasterPasswordLen 为新开户默认主账号生成的一次性随机密码长度。
	defaultMasterPasswordLen = 12
)

// CreateMerchantLogic 负责新建商户/代理/介绍人档案，并在同一本地事务内写入开通币种、分组、初始主账号与 Outbox 建户事件。
type CreateMerchantLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateMerchantLogic 创建商户开户逻辑处理器。
func NewCreateMerchantLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateMerchantLogic {
	return &CreateMerchantLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateMerchant 校验基础资料、自动生成或查重商户号、拼接多级代理路径 agent_ids，
// 并在单事务内原子落库商户记录、开通币种、分组关联、默认主账号及 trade.merchant.created 事件。
func (l *CreateMerchantLogic) CreateMerchant(in *pb.CreateMerchantReq) (*pb.CreateMerchantResp, error) {
	merchantName := strings.TrimSpace(in.MerchantName)
	if merchantName == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_name is required")
	}

	merchantNo, err := l.resolveMerchantNo(in.MerchantNo)
	if err != nil {
		return nil, err
	}

	mType := in.MerchantType
	if mType < 1 || mType > 3 {
		mType = 2 // 1:代理 2:直客商户(默认) 3:介绍人
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	locale := strings.TrimSpace(in.Locale)
	if locale == "" {
		locale = "en-US"
	}

	switches := domain.BusinessPermissions{Payin: in.PayinEnabled, Payout: in.PayoutEnabled, Withdraw: in.WithdrawEnabled}
	permissions, err := resolveCurrencyPermissions(in.CurrencyPermissions, in.Currencies, switches)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if len(in.CurrencyPermissions) > 0 {
		switches = domain.AggregateCurrencyPermissions(permissions)
	}
	var currencies []string
	if len(in.Currencies) > 0 || len(permissions) > 0 {
		currencies = make([]string, 0, len(permissions))
	}
	for _, permission := range permissions {
		currencies = append(currencies, permission.Currency)
	}

	groupIDs := domain.NormalizeUniqueIDs(in.GroupIds)
	if err := validateActiveGroups(l.ctx, l.svcCtx.DB, groupIDs); err != nil {
		return nil, err
	}

	ipWhitelist, err := domain.NormalizeAndValidateIPWhitelist(in.IpWhitelist)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if in.EnableIpWhitelist && ipWhitelist == "" {
		return nil, status.Error(codes.InvalidArgument, "ip_whitelist is required when enable_ip_whitelist is true")
	}

	// 若指定了上级代理，校验其存在、类型为主体代理且处于正常状态，并拼接完整物化路径。
	agentIds := ""
	if in.AgentId > 0 {
		parent, pErr := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.AgentId))
		if pErr != nil {
			if errors.Is(pErr, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "parent agent %d not found", in.AgentId)
			}
			return nil, status.Errorf(codes.Internal, "query parent agent failed: %v", pErr)
		}
		if parent.MerchantType != 1 {
			return nil, status.Error(codes.InvalidArgument, "agent_id must refer to an agent merchant")
		}
		if parent.Status != 1 {
			return nil, status.Error(codes.FailedPrecondition, "parent agent is not active")
		}
		if parent.AgentIds != "" {
			agentIds = fmt.Sprintf("%s%d,", parent.AgentIds, parent.Id)
		} else {
			agentIds = fmt.Sprintf(",%d,", parent.Id)
		}
	}

	// 耗时的 PBKDF2 密码哈希在事务外预先计算，避免拉长数据库事务锁持有时间。
	var (
		loginPwdPlain string
		fundsPwdPlain string
		loginPwdHash  string
		fundsPwdHash  string
	)
	if in.CreateMasterUser {
		loginPwdPlain, err = domain.GenerateRandomPassword(defaultMasterPasswordLen)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "generate initial login password failed: %v", err)
		}
		fundsPwdPlain, err = domain.GenerateRandomPassword(defaultMasterPasswordLen)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "generate initial funds password failed: %v", err)
		}
		loginPwdHash, err = crypto.HashPassword(loginPwdPlain)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "hash initial login password failed: %v", err)
		}
		fundsPwdHash, err = crypto.HashPassword(fundsPwdPlain)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "hash initial funds password failed: %v", err)
		}
	}

	email := strings.TrimSpace(in.Email)
	createIP := strings.TrimSpace(in.CreateIp)

	var (
		insertedID   int64
		masterUserID int64
	)
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		const insertMerchantSQL = `INSERT INTO t_merchant
			(merchant_no, merchant_name, merchant_type, business_type, country_code, timezone, locale,
			 email, phone_code, phone, agent_id, agent_ids, status, payin_enabled, payout_enabled, withdraw,
			 enable_ip_whitelist, ip_whitelist, remark, create_ip)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?)`

		res, err := session.ExecCtx(ctx, insertMerchantSQL,
			merchantNo, merchantName, mType, strings.TrimSpace(in.BusinessType),
			strings.ToUpper(strings.TrimSpace(in.CountryCode)), tz, locale,
			email, strings.TrimSpace(in.PhoneCode), strings.TrimSpace(in.Phone),
			in.AgentId, agentIds,
			boolToInt64(switches.Payin), boolToInt64(switches.Payout), boolToInt64(switches.Withdraw),
			boolToInt64(in.EnableIpWhitelist), ipWhitelist,
			strings.TrimSpace(in.Remark), createIP,
		)
		if err != nil {
			if isDuplicateEntryErr(err) {
				return status.Error(codes.AlreadyExists, "merchant_no already exists")
			}
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		insertedID = id

		for _, p := range permissions {
			if _, err := session.ExecCtx(ctx, insertMerchantCurrencySQL, insertedID, p.Currency,
				boolToInt64(p.Payin), boolToInt64(p.Payout), boolToInt64(p.Withdraw)); err != nil {
				return err
			}
		}

		for _, gid := range groupIDs {
			if _, err := session.ExecCtx(ctx,
				"INSERT INTO t_merchant_group_rel (merchant_id, group_id) VALUES (?, ?)",
				insertedID, gid); err != nil {
				return err
			}
		}

		if in.CreateMasterUser {
			const insertUserSQL = `INSERT INTO t_merchant_user
				(merchant_id, user_name, email, role_id, is_master, password, funds_password, must_change_pwd, status, create_ip)
				VALUES (?, ?, ?, ?, 1, ?, ?, 1, 1, ?)`
			uRes, err := session.ExecCtx(ctx, insertUserSQL,
				insertedID, merchantNo, email, systemRootRoleID, loginPwdHash, fundsPwdHash, createIP,
			)
			if err != nil {
				return err
			}
			masterUserID, _ = uRes.LastInsertId()
		}

		// 在同一事务内写入 Outbox 事件，严禁包含任何明文或哈希密码。
		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.created", merchantNo, map[string]any{
			"merchant_id":   insertedID,
			"merchant_no":   merchantNo,
			"merchant_type": mType,
			"currencies":    currencies,
			"group_ids":     groupIDs,
			"operator_id":   in.OperatorId,
		})
	})
	if err != nil {
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		return nil, status.Errorf(codes.Internal, "create merchant failed: %v", err)
	}

	// 事务内直写 SQL 插入后必须主动清理 merchant_no 负缓存（由 resolveMerchantNo/CheckMerchantNo 查重写入），
	// 避免新建商户在缓存过期前被 gateway/portal 误判为 MERCHANT_NOT_FOUND。
	if evictErr := l.svcCtx.MerchantModel.EvictCache(l.ctx, insertedID, merchantNo); evictErr != nil {
		l.Errorf("evict merchant cache after create failed: merchant_id=%d merchant_no=%s err=%v", insertedID, merchantNo, evictErr)
	}

	created, err := l.svcCtx.MerchantModel.FindOne(l.ctx, insertedID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load created merchant failed: %v", err)
	}
	info := toMerchantInfo(created)
	if err := enrichMerchantInfos(l.ctx, l.svcCtx.DB, []*pb.MerchantInfo{info}); err != nil {
		return nil, err
	}

	resp := &pb.CreateMerchantResp{Merchant: info}
	if in.CreateMasterUser {
		resp.InitialUser = &pb.InitialUserCredential{
			UserId:        uint64(masterUserID),
			UserName:      merchantNo,
			LoginPassword: loginPwdPlain,
			FundsPassword: fundsPwdPlain,
		}
	}
	return resp, nil
}

// resolveMerchantNo 校验手工指定的商户号，或在留空时自动生成不重复的 9 位商户号。
func (l *CreateMerchantLogic) resolveMerchantNo(raw string) (string, error) {
	no := strings.TrimSpace(raw)
	if no != "" {
		if err := domain.ValidateMerchantNo(no); err != nil {
			return "", status.Error(codes.InvalidArgument, err.Error())
		}
		_, err := l.svcCtx.MerchantModel.FindOneByMerchantNo(l.ctx, no)
		if err == nil {
			return "", status.Error(codes.AlreadyExists, "merchant_no already exists")
		}
		if !errors.Is(err, model.ErrNotFound) {
			return "", status.Errorf(codes.Internal, "check merchant_no failed: %v", err)
		}
		return no, nil
	}

	for i := 0; i < 5; i++ {
		candidate, err := domain.GenerateMerchantNo()
		if err != nil {
			return "", status.Errorf(codes.Internal, "generate merchant_no failed: %v", err)
		}
		_, findErr := l.svcCtx.MerchantModel.FindOneByMerchantNo(l.ctx, candidate)
		if errors.Is(findErr, model.ErrNotFound) {
			return candidate, nil
		}
		if findErr != nil {
			return "", status.Errorf(codes.Internal, "check generated merchant_no failed: %v", findErr)
		}
	}
	return "", status.Error(codes.Aborted, "failed to allocate unique merchant_no after retries")
}
