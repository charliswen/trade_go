import { useEffect, useState } from 'react';
import { Clock, RefreshCw } from 'lucide-react';
import { tradeApi, type PayinCaseTimelineInfo } from '@/lib/tradeApi';
import { formatUtcTime } from '@/components/trades/tradeMeta';
import { Alert, Badge, Button, Drawer } from '@/components/ui';

interface CaseTimelineDrawerProps {
  open: boolean;
  onClose: () => void;
  caseType: 1 | 2 | 3;
  caseNo: string;
  orderNo?: string;
}

const TRIGGER_LABELS: Record<number, string> = {
  1: '系统自动',
  2: '运营人工',
  3: '上游通知',
  4: '商户发起',
};

export function CaseTimelineDrawer({
  open,
  onClose,
  caseType,
  caseNo,
  orderNo,
}: CaseTimelineDrawerProps) {
  const [items, setItems] = useState<PayinCaseTimelineInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const load = async () => {
    if (!caseNo) return;
    setLoading(true);
    setError('');
    try {
      const res = await tradeApi.listPayinCaseTimelines({
        case_type: caseType,
        case_no: caseNo,
        page: 1,
        page_size: 100,
      });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载时间轴失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (open && caseNo) {
      void load();
    }
  }, [open, caseNo, caseType]);

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={`案件操作时间轴 · ${caseNo}`}
      subtitle={orderNo ? `关联原单：${orderNo}` : '全链路状态变更与扣款留痕'}
      size="md"
    >
      <div className="space-y-4">
        <div className="flex justify-end">
          <Button type="button" size="sm" variant="secondary" onClick={() => void load()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
        </div>

        {error && <Alert tone="red">{error}</Alert>}

        {!loading && items.length === 0 ? (
          <div className="rounded-apple-md border border-dashed border-apple-hairline p-8 text-center text-xs text-apple-ink-muted-48">
            暂无操作轨迹记录
          </div>
        ) : (
          <ol className="space-y-3">
            {items.map((ev) => (
              <li
                key={ev.id}
                className="rounded-apple-md border border-apple-hairline bg-apple-canvas p-3.5 space-y-1.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <Badge tone="indigo">{ev.action || 'EVENT'}</Badge>
                    {(ev.before_status || ev.after_status) && (
                      <span className="font-mono text-xs text-apple-ink-muted-80">
                        {ev.before_status || '—'} → {ev.after_status || '—'}
                      </span>
                    )}
                  </div>
                  <span className="inline-flex items-center gap-1 text-xs text-apple-ink-muted-48 font-mono">
                    <Clock className="h-3 w-3" />
                    {formatUtcTime(ev.created_at)}
                  </span>
                </div>
                <div className="flex flex-wrap items-center gap-2 text-xs text-apple-ink-muted-48">
                  <span>来源：{TRIGGER_LABELS[ev.trigger_source ?? 1] ?? '系统'}</span>
                  {ev.operator_id ? <span>· 操作人 ID：{ev.operator_id}</span> : null}
                </div>
                {ev.detail && (
                  <p className="text-xs text-apple-ink-muted-80 break-all bg-apple-surface-pearl rounded-apple-sm px-2.5 py-1.5">
                    {ev.detail}
                  </p>
                )}
              </li>
            ))}
          </ol>
        )}
      </div>
    </Drawer>
  );
}
