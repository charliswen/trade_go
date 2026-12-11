import { useMemo, useRef, useState } from 'react';
import { CheckCircle2, Download, FileSpreadsheet, Upload, XCircle } from 'lucide-react';
import type { BatchImportResp } from '@/lib/tradeApi';
import { downloadTextFile, parseCsvRows } from '@/components/trades/tradeMeta';
import { Alert, Badge, Button, Label, Modal, Textarea } from '@/components/ui';

interface BatchImportModalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle: string;
  templateFilename: string;
  templateCsv: string;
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
  onSubmitRows,
  onImported,
}: BatchImportModalProps) {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [csvText, setCsvText] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [report, setReport] = useState<BatchImportResp | null>(null);

  const parsedRows = useMemo(() => parseCsvRows(csvText), [csvText]);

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
            {submitting ? '导入处理中…' : `开始导入（${parsedRows.length} 条）`}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-4 py-3">
          <div className="flex items-center gap-2 text-xs text-apple-ink-muted-80">
            <FileSpreadsheet className="h-4 w-4 text-apple-primary shrink-0" />
            <span>支持上传 UTF-8 CSV 文件或直接从 Excel 复制粘贴（单批最多 500 行，逐行幂等执行）。</span>
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => downloadTextFile(templateFilename, templateCsv)}
            >
              <Download className="h-3.5 w-3.5" />
              下载模板
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => fileRef.current?.click()}
            >
              <Upload className="h-3.5 w-3.5" />
              选择 CSV 文件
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
          <div className="flex items-center justify-between mb-1.5">
            <Label htmlFor="batch-csv-input">CSV 数据内容（首行为字段表头）</Label>
            <button
              type="button"
              className="text-xs font-medium text-apple-primary hover:underline cursor-pointer"
              onClick={() => {
                setCsvText(templateCsv);
                setReport(null);
                setError('');
              }}
            >
              填入示例模板
            </button>
          </div>
          <Textarea
            id="batch-csv-input"
            rows={7}
            className="font-mono text-xs"
            placeholder={templateCsv}
            value={csvText}
            onChange={(e) => {
              setCsvText(e.target.value);
              setReport(null);
            }}
          />
          <p className="mt-1 text-xs text-apple-ink-muted-48">
            已识别有效数据行：<strong className="text-apple-ink">{parsedRows.length}</strong> 条
          </p>
        </div>

        {error && <Alert tone="red">{error}</Alert>}

        {report && (
          <div className="space-y-3 rounded-apple-md border border-apple-hairline bg-apple-canvas p-4">
            <div className="flex flex-wrap items-center gap-2 text-xs">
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
