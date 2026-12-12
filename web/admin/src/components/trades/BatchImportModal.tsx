import { useMemo, useRef, useState } from 'react';
import { CheckCircle2, Download, FileSpreadsheet, Sparkles, Upload, XCircle } from 'lucide-react';
import type { BatchImportResp } from '@/lib/tradeApi';
import { downloadTextFile, parseCsvRows } from '@/components/trades/tradeMeta';
import { Alert, Badge, Button, Label, Modal, Textarea } from '@/components/ui';

export interface PreviewValidationResult {
  keyLabel: string;
  amountLabel?: string;
  summary: string;
  ok: boolean;
  reason?: string;
}

interface BatchImportModalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle: string;
  templateFilename: string;
  templateCsv: string;
  /** 可选前端逐行预校验函数（用于提交前展示原型同款“共解析 / 可导入 / 异常”预览表） */
  validateRow?: (row: Record<string, string>, idx: number) => PreviewValidationResult;
  onSubmitRows: (rows: Record<string, string>[]) => Promise<BatchImportResp>;
  onImported: () => void;
}

export function BatchImportModal({
  open,
  onClose,
  title,
  subtitle,
  templateFilename,
  templateCsv,
  validateRow,
  onSubmitRows,
  onImported,
}: BatchImportModalProps) {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [csvText, setCsvText] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [report, setReport] = useState<BatchImportResp | null>(null);

  const parsedRows = useMemo(() => parseCsvRows(csvText), [csvText]);

  const previewRows = useMemo(() => {
    return parsedRows.map((row, idx) => {
      if (validateRow) return validateRow(row, idx);
      const orderKey = row.order_no || row.merchant_order_no || row.channel_order_no || row.upstream_case_no || '—';
      const amt = row.refund_amount || row.pre_dispute_amount || row.dispute_amount || '—';
      const cur = row.currency || '';
      return {
        keyLabel: orderKey,
        amountLabel: cur ? `${cur} ${amt}` : amt,
        summary: row.reason_desc || row.reason_detail || row.channel_code || '准备导入',
        ok: orderKey !== '—',
        reason: orderKey === '—' ? '缺少定位单号' : undefined,
      };
    });
  }, [parsedRows, validateRow]);

  const validCount = useMemo(() => previewRows.filter((r) => r.ok).length, [previewRows]);
  const invalidCount = previewRows.length - validCount;

  const handleFileChange = async (file?: File | null) => {
    if (!file) return;
    try {
      const text = await file.text();
      setCsvText(text);
      setError('');
      setReport(null);
    } catch {
      setError('读取 CSV 文件失败，请检查文件编码（推荐使用 UTF-8 CSV）。');
    }
  };

  const handleSubmit = async () => {
    if (parsedRows.length === 0) {
      setError('请先上传 CSV 文件或粘贴包含表头的数据行（至少 1 条数据行）。');
      return;
    }
    setSubmitting(true);
    setError('');
    try {
      const res = await onSubmitRows(parsedRows);
      setReport(res);
      if (res.succeeded > 0) {
        onImported();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '批量导入失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleResetAndClose = () => {
    setCsvText('');
    setError('');
    setReport(null);
    onClose();
  };

  return (
    <Modal
      open={open}
      onClose={handleResetAndClose}
      title={title}
      subtitle={subtitle}
      size="lg"
      footer={
        <>
          <Button type="button" variant="secondary" onClick={handleResetAndClose}>
            关闭
          </Button>
          <Button
            type="button"
            disabled={submitting || parsedRows.length === 0}
            onClick={() => void handleSubmit()}
          >
            <Upload className="h-4 w-4" />
            {submitting
              ? '导入处理中…'
              : `确认批量导入（${validCount > 0 ? validCount : parsedRows.length} 条）`}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {/* 原型同款虚线上传区 */}
        <div className="rounded-apple-md border-2 border-dashed border-apple-hairline bg-apple-surface-pearl px-5 py-4 text-center space-y-2.5">
          <div className="inline-flex h-9 w-9 items-center justify-center rounded-apple-md border border-apple-hairline bg-apple-canvas text-apple-primary">
            <FileSpreadsheet className="h-4 w-4" />
          </div>
          <div className="text-xs font-medium text-apple-ink">
            支持上传 UTF-8 CSV 文件，或直接从 Excel / 上游邮件复制粘贴（单批最多 500 行，逐行幂等）
          </div>
          <div className="flex flex-wrap items-center justify-center gap-2">
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => fileRef.current?.click()}
            >
              <Upload className="h-3.5 w-3.5" />
              选择 CSV 文件
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => {
                setCsvText(templateCsv);
                setReport(null);
                setError('');
              }}
            >
              <Sparkles className="h-3.5 w-3.5" />
              填充示例数据
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => downloadTextFile(templateFilename, templateCsv)}
            >
              <Download className="h-3.5 w-3.5" />
              下载 CSV 模板
            </Button>
            <input
              ref={fileRef}
              type="file"
              accept=".csv,.txt,text/csv"
              className="hidden"
              onChange={(e) => {
                void handleFileChange(e.target.files?.[0]);
                e.target.value = '';
              }}
            />
          </div>
        </div>

        <div>
          <Label htmlFor="batch-csv-input">CSV 文本内容（首行为字段表头，支持逗号或 Tab 分隔）</Label>
          <Textarea
            id="batch-csv-input"
            rows={6}
            className="mt-1.5 font-mono text-xs"
            placeholder={templateCsv}
            value={csvText}
            onChange={(e) => {
              setCsvText(e.target.value);
              setReport(null);
            }}
          />
        </div>

        {error && <Alert tone="red">{error}</Alert>}

        {/* 提交前：原型同款预校验摘要与预览表 */}
        {!report && previewRows.length > 0 && (
          <div className="space-y-2.5 rounded-apple-md border border-apple-hairline bg-apple-canvas p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-semibold text-apple-ink">预校验预览</span>
                <Badge tone="slate">共解析 {previewRows.length} 行</Badge>
                <Badge tone="green">可导入 {validCount} 行</Badge>
                {invalidCount > 0 && <Badge tone="amber">待核查 {invalidCount} 行</Badge>}
              </div>
              <span className="text-apple-ink-muted-48">提交后由后端逐行执行严格校验与幂等入库</span>
            </div>
            <div className="max-h-48 overflow-y-auto rounded-apple-sm border border-apple-hairline">
              <table className="w-full text-left text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 sticky top-0">
                  <tr>
                    <th className="px-3 py-2 font-medium">#</th>
                    <th className="px-3 py-2 font-medium">定位单号 / 案件号</th>
                    <th className="px-3 py-2 font-medium">金额</th>
                    <th className="px-3 py-2 font-medium">摘要</th>
                    <th className="px-3 py-2 font-medium">预校验</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {previewRows.slice(0, 50).map((r, idx) => (
                    <tr key={idx}>
                      <td className="px-3 py-1.5 font-mono text-apple-ink-muted-48">{idx + 1}</td>
                      <td className="px-3 py-1.5 font-mono text-apple-ink">{r.keyLabel}</td>
                      <td className="px-3 py-1.5 font-mono text-apple-ink">{r.amountLabel || '—'}</td>
                      <td className="px-3 py-1.5 text-apple-ink-muted-80 max-w-xs truncate">{r.summary}</td>
                      <td className="px-3 py-1.5">
                        {r.ok ? (
                          <Badge tone="green">就绪</Badge>
                        ) : (
                          <Badge tone="amber">{r.reason || '待补全'}</Badge>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}

        {/* 提交后：逐行执行结果表 */}
        {report && (
          <div className="space-y-3 rounded-apple-md border border-apple-hairline bg-apple-canvas p-4">
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <span className="font-semibold text-apple-ink">导入执行报告</span>
              <Badge tone="slate">总计 {report.total} 行</Badge>
              <Badge tone="green">成功 {report.succeeded} 行</Badge>
              <Badge tone={report.failed > 0 ? 'red' : 'slate'}>失败 {report.failed} 行</Badge>
            </div>
            <div className="max-h-56 overflow-y-auto rounded-apple-sm border border-apple-hairline">
              <table className="w-full text-left text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 sticky top-0">
                  <tr>
                    <th className="px-3 py-2 font-medium">行号</th>
                    <th className="px-3 py-2 font-medium">原订单号</th>
                    <th className="px-3 py-2 font-medium">生成单号</th>
                    <th className="px-3 py-2 font-medium">结果</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {report.results.map((r) => (
                    <tr key={`${r.row_no}-${r.order_no}`}>
                      <td className="px-3 py-2 font-mono">{r.row_no}</td>
                      <td className="px-3 py-2 font-mono">{r.order_no || '—'}</td>
                      <td className="px-3 py-2 font-mono">
                        {r.case_no || '—'}
                        {r.deduplicated && (
                          <Badge tone="cyan" className="ml-1.5">
                            幂等复用
                          </Badge>
                        )}
                      </td>
                      <td className="px-3 py-2">
                        {r.ok ? (
                          <span className="inline-flex items-center gap-1 text-emerald-700 font-medium">
                            <CheckCircle2 className="h-3.5 w-3.5" />
                            成功
                          </span>
                        ) : (
                          <span className="inline-flex items-center gap-1 text-rose-700">
                            <XCircle className="h-3.5 w-3.5 shrink-0" />
                            {r.error || '导入失败'}
                          </span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
}
