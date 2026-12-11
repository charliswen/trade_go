package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
)

// ListConfigsLogic 实现平台全局 KV 参数的分页查询（敏感配置恒定脱敏）。
type ListConfigsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListConfigsLogic 创建全局配置列表查询逻辑实例。
func NewListConfigsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListConfigsLogic {
	return &ListConfigsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListConfigs 查询平台全局参数列表，敏感项值强制返回掩码占位符。
func (l *ListConfigsLogic) ListConfigs(in *pb.ListConfigsReq) (*pb.ListConfigsResp, error) {
	var rows []model.TOpsConfig
	const q = "SELECT `id`,`config_group`,`config_key`,`config_value`,`value_type`,`is_secret`,`status`,`version`,`description`,`updated_by`,`created_at`,`updated_at` " +
		"FROM `t_ops_config` ORDER BY `config_group` ASC, `config_key` ASC"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q); err != nil {
		return nil, err
	}

	groupFilter := strings.ToLower(strings.TrimSpace(in.GetConfigGroup()))
	kwFilter := strings.ToLower(strings.TrimSpace(in.GetKeyword()))
	filtered := make([]*pb.OpsConfigInfo, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		if groupFilter != "" && strings.ToLower(strings.TrimSpace(r.ConfigGroup)) != groupFilter {
			continue
		}
		if in.GetStatus() > 0 && r.Status != int64(in.GetStatus()) {
			continue
		}
		if kwFilter != "" {
			if !strings.Contains(strings.ToLower(r.ConfigKey), kwFilter) &&
				!strings.Contains(strings.ToLower(r.ConfigGroup), kwFilter) &&
				!strings.Contains(strings.ToLower(r.Description), kwFilter) {
				continue
			}
		}
		filtered = append(filtered, configModelToPB(r, "", false))
	}

	total := int64(len(filtered))
	page, pageSize := normalizePage(in.GetPage(), in.GetPageSize())
	start := int((page - 1) * pageSize)
	if start >= len(filtered) {
		return &pb.ListConfigsResp{Items: nil, Total: total}, nil
	}
	end := start + int(pageSize)
	if end > len(filtered) {
		end = len(filtered)
	}
	return &pb.ListConfigsResp{
		Items: filtered[start:end],
		Total: total,
	}, nil
}
