package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// UpsertPayoutMerchantKeyLogic 新增或更新商户代付独立验签密钥（对称密钥经 AEAD 加密落库，绝不回显明文）。
type UpsertPayoutMerchantKeyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutMerchantKeyLogic 创建代付密钥维护处理器。
func NewUpsertPayoutMerchantKeyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutMerchantKeyLogic {
	return &UpsertPayoutMerchantKeyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutMerchantKey 按 key_no 新增或更新 t_payout_merchant_key。
func (l *UpsertPayoutMerchantKeyLogic) UpsertPayoutMerchantKey(in *pb.UpsertPayoutMerchantKeyReq) (*pb.UpsertPayoutMerchantKeyResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	signAlg := strings.ToUpper(strings.TrimSpace(in.SignAlg))
	if signAlg == "" {
		signAlg = "HMAC-SHA256"
	}
	if signAlg != "RSA2" && signAlg != "HMAC-SHA256" && signAlg != "ED25519" {
		return nil, status.Errorf(codes.InvalidArgument, "unsupported sign_alg %q", signAlg)
	}
	keyNo := strings.TrimSpace(in.KeyNo)
	if keyNo == "" {
		keyNo = l.svcCtx.IDGen.Next("OK")
	}
	env := int64(in.Env)
	if env != 1 && env != 2 {
		env = 2
	}
	st := int64(in.Status)
	if st <= 0 {
		st = 1
	}
	bits := int64(in.KeyBits)
	if bits <= 0 {
		bits = 2048
	}

	var cipherStr sql.NullString
	if plain := strings.TrimSpace(in.HmacSecretPlain); plain != "" {
		enc, err := l.svcCtx.AEAD.Encrypt([]byte(plain))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "encrypt payout hmac secret: %v", err)
		}
		cipherStr = sql.NullString{String: enc, Valid: true}
	}

	existing, err := l.svcCtx.MerchantKeyModel.FindOneByKeyNo(l.ctx, keyNo)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payout merchant key: %v", err)
	}
	if existing != nil {
		existing.AppId = int64(in.AppId)
		existing.Env = env
		existing.KeyName = strings.TrimSpace(in.KeyName)
		existing.SignAlg = signAlg
		existing.KeyBits = bits
		if strings.TrimSpace(in.PublicKey) != "" {
			existing.PublicKey = sql.NullString{String: strings.TrimSpace(in.PublicKey), Valid: true}
		}
		if cipherStr.Valid {
			existing.SecretCiphertext = cipherStr
		}
		existing.Status = st
		existing.UpdatedBy = int64(in.OperatorId)
		if err := l.svcCtx.MerchantKeyModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payout merchant key: %v", err)
		}
		return &pb.UpsertPayoutMerchantKeyResp{Key: keyToPB(existing)}, nil
	}

	if signAlg == "RSA2" && strings.TrimSpace(in.PublicKey) == "" {
		return nil, status.Error(codes.InvalidArgument, "public_key is required for RSA2")
	}
	if signAlg == "HMAC-SHA256" && !cipherStr.Valid {
		return nil, status.Error(codes.InvalidArgument, "hmac_secret_plain is required for HMAC-SHA256")
	}

	row := &model.TPayoutMerchantKey{
		KeyNo:            keyNo,
		MerchantId:       int64(in.MerchantId),
		AppId:            int64(in.AppId),
		Env:              env,
		KeyName:          strings.TrimSpace(in.KeyName),
		SignAlg:          signAlg,
		KeyBits:          bits,
		PublicKey:        sql.NullString{String: strings.TrimSpace(in.PublicKey), Valid: strings.TrimSpace(in.PublicKey) != ""},
		SecretCiphertext: cipherStr,
		Status:           st,
		CreatedBy:        int64(in.OperatorId),
		UpdatedBy:        int64(in.OperatorId),
	}
	res, err := l.svcCtx.MerchantKeyModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payout merchant key: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	row.CreatedAt = time.Now().UTC()
	return &pb.UpsertPayoutMerchantKeyResp{Key: keyToPB(row)}, nil
}

func keyToPB(k *model.TPayoutMerchantKey) *pb.PayoutMerchantKeyInfo {
	return &pb.PayoutMerchantKeyInfo{
		Id:         uint64(k.Id),
		KeyNo:      k.KeyNo,
		MerchantId: uint64(k.MerchantId),
		AppId:      uint64(k.AppId),
		Env:        int32(k.Env),
		KeyName:    k.KeyName,
		SignAlg:    k.SignAlg,
		KeyBits:    uint32(k.KeyBits),
		PublicKey:  k.PublicKey.String,
		HasSecret:  k.SecretCiphertext.Valid && strings.TrimSpace(k.SecretCiphertext.String) != "",
		Status:     int32(k.Status),
		CreatedAt:  k.CreatedAt.UTC().Format(time.RFC3339),
	}
}
