package logic

import (
	"context"
	"database/sql"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/dbx"
)

type merchantKYBListRow struct {
	Id           int64          `db:"id"`
	MerchantId   int64          `db:"merchant_id"`
	MerchantNo   string         `db:"merchant_no"`
	MerchantName string         `db:"merchant_name"`
	LegalName    string         `db:"legal_name"`
	DbaName      string         `db:"dba_name"`
	EntityType   int64          `db:"entity_type"`
	RegCountry   string         `db:"reg_country"`
	RegNo        string         `db:"reg_no"`
	TaxId        string         `db:"tax_id"`
	Mcc          string         `db:"mcc"`
	WebsiteUrl   string         `db:"website_url"`
	RegAddress   string         `db:"reg_address"`
	ContactName  string         `db:"contact_name"`
	ContactEmail string         `db:"contact_email"`
	UboInfo      sql.NullString `db:"ubo_info"`
	Documents    sql.NullString `db:"documents"`
	KybStatus    int64          `db:"kyb_status"`
	RejectReason string         `db:"reject_reason"`
	ReviewedBy   int64          `db:"reviewed_by"`
	ReviewedAt   sql.NullTime   `db:"reviewed_at"`
	CreatedAt    time.Time      `db:"created_at"`
	UpdatedAt    time.Time      `db:"updated_at"`
}

// ListMerchantKYBsLogic 分页查询商户 KYB 企业合规资质审核列表。
type ListMerchantKYBsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantKYBsLogic 创建商户 KYB 列表查询处理器。
func NewListMerchantKYBsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantKYBsLogic {
	return &ListMerchantKYBsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantKYBs 支持按商户 ID、KYB 状态、注册国家与关键词分页查询 t_merchant_kyb。
func (l *ListMerchantKYBsLogic) ListMerchantKYBs(in *pb.ListMerchantKYBsReq) (*pb.ListMerchantKYBsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"k.`merchant_id`": in.MerchantId})
	}
	if in.FilterStatus || in.KybStatus > 0 {
		if in.KybStatus >= 0 {
			cond = append(cond, sq.Eq{"k.`kyb_status`": in.KybStatus})
		}
	}
	if rc := strings.ToUpper(strings.TrimSpace(in.RegCountry)); rc != "" {
		cond = append(cond, sq.Eq{"k.`reg_country`": rc})
	}
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		like := "%" + dbx.EscapeLike(kw) + "%"
		cond = append(cond, sq.Or{
			sq.Like{"k.`legal_name`": like},
			sq.Like{"k.`dba_name`": like},
			sq.Like{"k.`reg_no`": like},
			sq.Like{"m.`merchant_no`": like},
			sq.Like{"m.`merchant_name`": like},
		})
	}

	countSQL, countArgs, err := dbx.Builder().
		Select("COUNT(*)").
		From("`t_merchant_kyb` k").
		LeftJoin("`t_merchant` m ON m.`id` = k.`merchant_id`").
		Where(cond).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build kyb count sql: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count merchant kybs: %v", err)
	}
	if total == 0 {
		return &pb.ListMerchantKYBsResp{Total: 0}, nil
	}

	querySQL, queryArgs, err := dbx.Builder().
		Select(
			"k.`id`", "k.`merchant_id`",
			"COALESCE(m.`merchant_no`, '') AS `merchant_no`",
			"COALESCE(m.`merchant_name`, '') AS `merchant_name`",
			"k.`legal_name`", "k.`dba_name`", "k.`entity_type`", "k.`reg_country`",
			"k.`reg_no`", "k.`tax_id`", "k.`mcc`", "k.`website_url`", "k.`reg_address`",
			"k.`contact_name`", "k.`contact_email`", "k.`ubo_info`", "k.`documents`",
			"k.`kyb_status`", "k.`reject_reason`", "k.`reviewed_by`", "k.`reviewed_at`",
			"k.`created_at`", "k.`updated_at`",
		).
		From("`t_merchant_kyb` k").
		LeftJoin("`t_merchant` m ON m.`id` = k.`merchant_id`").
		Where(cond).
		OrderBy("k.`updated_at` DESC, k.`id` DESC").
		Limit(uint64(size)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build kyb list sql: %v", err)
	}
	var rows []merchantKYBListRow
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, querySQL, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant kybs: %v", err)
	}

	items := make([]*pb.MerchantKYBInfo, 0, len(rows))
	for _, r := range rows {
		reviewedAt := ""
		if r.ReviewedAt.Valid {
			reviewedAt = r.ReviewedAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, &pb.MerchantKYBInfo{
			Id:           uint64(r.Id),
			MerchantId:   uint64(r.MerchantId),
			MerchantNo:   r.MerchantNo,
			MerchantName: r.MerchantName,
			LegalName:    r.LegalName,
			DbaName:      r.DbaName,
			EntityType:   int32(r.EntityType),
			RegCountry:   r.RegCountry,
			RegNo:        r.RegNo,
			TaxId:        r.TaxId,
			Mcc:          r.Mcc,
			WebsiteUrl:   r.WebsiteUrl,
			RegAddress:   r.RegAddress,
			ContactName:  r.ContactName,
			ContactEmail: r.ContactEmail,
			UboInfo:      r.UboInfo.String,
			Documents:    r.Documents.String,
			KybStatus:    int32(r.KybStatus),
			RejectReason: r.RejectReason,
			ReviewedBy:   uint64(r.ReviewedBy),
			ReviewedAt:   reviewedAt,
			CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:    r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListMerchantKYBsResp{Total: total, Items: items}, nil
}
