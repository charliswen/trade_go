package logic

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/analytics/model"
	"trade_go/app/analytics/rpc/internal/svc"
	"trade_go/app/analytics/rpc/pb"
	"trade_go/pkg/csvx"
	"trade_go/pkg/idgen"
)

// CreateExportTaskLogic 创建异步统计报表导出任务，并通过 pkg/csvx（带 UTF-8 BOM 与防公式注入转义）生成安全脱敏 CSV 文件。
type CreateExportTaskLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateExportTaskLogic 创建报表导出任务处理器。
func NewCreateExportTaskLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateExportTaskLogic {
	return &CreateExportTaskLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateExportTask 落库 t_report_export_task 并生成日毛利 CSV 导出文件与 SHA-256 摘要。
func (l *CreateExportTaskLogic) CreateExportTask(in *pb.CreateExportTaskReq) (*pb.CreateExportTaskResp, error) {
	reportType := strings.ToUpper(strings.TrimSpace(in.ReportType))
	if reportType == "" {
		reportType = "FINANCE_PROFIT_DAILY"
	}
	fileFmt := strings.ToLower(strings.TrimSpace(in.FileFormat))
	if fileFmt == "" {
		fileFmt = "csv"
	}
	reqType := int64(in.RequesterType)
	if reqType != 1 && reqType != 2 {
		reqType = 1
	}

	exportNo := l.svcCtx.IDGen.Next(idgen.PrefixExport)
	now := time.Now().UTC()
	task := &model.TReportExportTask{
		ExportNo:      exportNo,
		RequesterType: reqType,
		RequesterId:   int64(in.RequesterId),
		MerchantId:    int64(in.MerchantId),
		ReportType:    reportType,
		FileFormat:    fileFmt,
		FilterParams:  sql.NullString{String: in.FilterParams, Valid: in.FilterParams != ""},
		Status:        2, // 2: 生成中
		IsMasked:      1,
		ExpireAt:      sql.NullTime{Time: now.Add(7 * 24 * time.Hour), Valid: true},
	}
	res, err := l.svcCtx.ExportTaskModel.Insert(l.ctx, task)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert export task: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		task.Id = id
	}

	// 解析 FilterParams 筛选条件（租户隔离：请求头/会话指定的 in.MerchantId > 0 时禁止被过滤 JSON 覆盖）
	var filter struct {
		StartDate   string `json:"start_date"`
		EndDate     string `json:"end_date"`
		Currency    string `json:"currency"`
		BizType     int32  `json:"biz_type"`
		ChannelCode string `json:"channel_code"`
		MethodCode  string `json:"method_code"`
		MerchantID  uint64 `json:"merchant_id"`
	}
	if rawFilter := strings.TrimSpace(in.FilterParams); rawFilter != "" {
		_ = json.Unmarshal([]byte(rawFilter), &filter)
	}

	// 查询数据并利用 pkg/csvx 生成防公式注入 CSV
	conds := []string{"1=1"}
	var args []any
	effectiveMerchantID := in.MerchantId
	if effectiveMerchantID == 0 && filter.MerchantID > 0 {
		effectiveMerchantID = filter.MerchantID
	}
	if effectiveMerchantID > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, effectiveMerchantID)
	}
	if sd := strings.TrimSpace(filter.StartDate); sd != "" {
		conds = append(conds, "`stat_date` >= ?")
		args = append(args, sd)
	}
	if ed := strings.TrimSpace(filter.EndDate); ed != "" {
		conds = append(conds, "`stat_date` <= ?")
		args = append(args, ed)
	}
	if ccy := strings.ToUpper(strings.TrimSpace(filter.Currency)); ccy != "" {
		conds = append(conds, "`currency` = ?")
		args = append(args, ccy)
	}
	if filter.BizType > 0 {
		conds = append(conds, "`biz_type` = ?")
		args = append(args, filter.BizType)
	}
	if ch := strings.TrimSpace(filter.ChannelCode); ch != "" {
		conds = append(conds, "`channel_code` = ?")
		args = append(args, ch)
	}
	if mc := strings.TrimSpace(filter.MethodCode); mc != "" {
		conds = append(conds, "`method_code` = ?")
		args = append(args, mc)
	}
	var rows []model.TStatsTradeDaily
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`stat_date`,`biz_type`,`merchant_id`,`agent_id`,`channel_code`,`channel_account_id`,`method_code`,`country_code`,`currency`,`total_count`,`success_count`,`partial_success_count`,`fail_count`,`create_fail_count`,`total_amount`,`success_amount`,`refund_count`,`refund_amount`,`pre_dispute_count`,`pre_dispute_amount`,`dispute_count`,`dispute_amount`,`merchant_income`,`channel_cost`,`agent_comm`,`channel_rebate`,`final_profit`,`usd_fx_rate`,`success_amount_usd`,`final_profit_usd`,`avg_latency_ms`,`p95_latency_ms`,`recalc_version`,`created_at`,`updated_at` FROM `t_stats_trade_daily` WHERE "+strings.Join(conds, " AND ")+" ORDER BY `stat_date` DESC LIMIT 5000",
		args...,
	); err != nil {
		task.Status = 4
		task.ErrorMsg = err.Error()
		_ = l.svcCtx.ExportTaskModel.Update(l.ctx, task)
		return nil, status.Errorf(codes.Internal, "query rows for export: %v", err)
	}

	headers := []string{"stat_date", "biz_type", "merchant_id", "channel_code", "method_code", "currency", "total_count", "success_count", "success_amount", "merchant_income", "channel_cost", "agent_comm", "channel_rebate", "final_profit"}
	csvRows := make([][]string, 0, len(rows))
	for _, r := range rows {
		csvRows = append(csvRows, []string{
			r.StatDate.UTC().Format("2006-01-02"),
			strconv.FormatInt(r.BizType, 10),
			strconv.FormatInt(r.MerchantId, 10),
			r.ChannelCode,
			r.MethodCode,
			r.Currency,
			strconv.FormatInt(r.TotalCount, 10),
			strconv.FormatInt(r.SuccessCount, 10),
			r.SuccessAmount.String(),
			r.MerchantIncome.String(),
			r.ChannelCost.String(),
			r.AgentComm.String(),
			r.ChannelRebate.String(),
			r.FinalProfit.String(),
		})
	}
	content, err := csvx.EncodeBytes(headers, csvRows, true)
	if err != nil {
		task.Status = 4
		task.ErrorMsg = err.Error()
		_ = l.svcCtx.ExportTaskModel.Update(l.ctx, task)
		return nil, status.Errorf(codes.Internal, "encode csv: %v", err)
	}

	exportDir := strings.TrimSpace(l.svcCtx.Config.ExportDir)
	if exportDir == "" {
		exportDir = "/tmp/trade_exports"
	}
	_ = os.MkdirAll(exportDir, 0o750)
	outPath := filepath.Join(exportDir, exportNo+".csv")
	if err := os.WriteFile(outPath, content, 0o600); err != nil {
		task.Status = 4
		task.ErrorMsg = err.Error()
		_ = l.svcCtx.ExportTaskModel.Update(l.ctx, task)
		return nil, status.Errorf(codes.Internal, "write export file: %v", err)
	}

	sum := sha256.Sum256(content)
	shaHex := hex.EncodeToString(sum[:])
	task.Status = 3 // 3: 已完成
	task.RowCount = int64(len(csvRows))
	task.FileSizeBytes = int64(len(content))
	task.StoragePath = outPath
	task.FileSha256 = shaHex
	task.FinishedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
	_ = l.svcCtx.ExportTaskModel.Update(l.ctx, task)

	return &pb.CreateExportTaskResp{
		ExportNo:    exportNo,
		Status:      3,
		RowCount:    uint64(len(csvRows)),
		StoragePath: outPath,
		FileSha256:  shaHex,
	}, nil
}
