package logic

import (
	"context"
	"database/sql"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/domain"
	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
)

// CreatePayoutMerchantKeyLogic 负责为代付商户签发或登记 RSA2 / HMAC-SHA256 API 鉴权凭据。
type CreatePayoutMerchantKeyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreatePayoutMerchantKeyLogic 创建代付商户密钥签发处理器。
func NewCreatePayoutMerchantKeyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayoutMerchantKeyLogic {
	return &CreatePayoutMerchantKeyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreatePayoutMerchantKey 校验签名算法（仅 RSA2/HMAC-SHA256）、RSA2 公钥模长或生成加密 HMAC 密钥并落库；
// 若为 HMAC-SHA256，仅在本次创建响应中一次性返回明文密钥，绝不写入日志或列表缓存。
func (l *CreatePayoutMerchantKeyLogic) CreatePayoutMerchantKey(in *pb.CreatePayoutMerchantKeyReq) (*pb.CreatePayoutMerchantKeyResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	env, err := domain.NormalizeEnv(in.Env)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	alg, err := domain.NormalizeSignAlg(in.SignAlg)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	expiredAt, err := domain.ParseOptionalRFC3339(in.ExpiredAt)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	keyName := strings.TrimSpace(in.KeyName)
	if len(keyName) > 128 {
		return nil, status.Error(codes.InvalidArgument, "key_name exceeds 128 characters")
	}

	var (
		pubKeySQL    sql.NullString
		secretCTSQL  sql.NullString
		keyBits      int64
		hmacPlainOut string
	)
	switch alg {
	case domain.SignAlgRSA2:
		pubPEM, bits, err := domain.ValidateAndNormalizeRSAPublicKey(in.PublicKey)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		pubKeySQL = sql.NullString{String: pubPEM, Valid: true}
		keyBits = int64(bits)
	case domain.SignAlgHMACSHA256:
		if l.svcCtx.AEAD == nil {
			return nil, status.Error(codes.FailedPrecondition, "PAYOUT_CRED_KEY_V1 or CredentialCrypto must be configured to issue HMAC-SHA256 keys")
		}
		plainSecret, err := domain.GenerateHMACSecret()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "generate payout hmac secret failed: %v", err)
		}
		ct, err := l.svcCtx.AEAD.Encrypt([]byte(plainSecret))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "encrypt payout hmac secret failed: %v", err)
		}
		secretCTSQL = sql.NullString{String: ct, Valid: true}
		keyBits = 256
		hmacPlainOut = plainSecret
	}

	keyNo, err := domain.GenerateKeyNo()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "generate payout key_no failed: %v", err)
	}
	if keyName == "" {
		keyName = alg + "-" + keyNo[len(keyNo)-6:]
	}

	rec := &model.TPayoutMerchantKey{
		KeyNo:            keyNo,
		MerchantId:       int64(in.MerchantId),
		AppId:            int64(in.AppId),
		Env:              int64(env),
		KeyName:          keyName,
		SignAlg:          alg,
		KeyBits:          keyBits,
		PublicKey:        pubKeySQL,
		SecretCiphertext: secretCTSQL,
		PlatformKeyVer:   strings.TrimSpace(in.PlatformKeyVer),
		Status:           int64(domain.KeyStatusActive),
		ExpiredAt:        expiredAt,
		CreatedBy:        int64(in.OperatorId),
		UpdatedBy:        int64(in.OperatorId),
	}
	res, err := l.svcCtx.MerchantKeyModel.Insert(l.ctx, rec)
	if err != nil {
		if isDuplicateEntryErr(err) {
			return nil, status.Error(codes.AlreadyExists, "payout key_no conflict, please retry")
		}
		return nil, status.Errorf(codes.Internal, "insert payout merchant key failed: %v", err)
	}
	insertedID, err := res.LastInsertId()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "read inserted payout key id failed: %v", err)
	}
	created, err := l.svcCtx.MerchantKeyModel.FindOne(l.ctx, insertedID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load created payout key failed: %v", err)
	}
	return &pb.CreatePayoutMerchantKeyResp{
		Key:        toPayoutMerchantKeyInfo(created),
		HmacSecret: hmacPlainOut,
	}, nil
}
