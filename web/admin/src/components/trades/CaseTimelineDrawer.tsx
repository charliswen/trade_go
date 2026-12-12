import { useEffect, useState } from 'react';
import { Clock, RefreshCw } from 'lucide-react';
import { tradeApi, type PayinCaseTimelineInfo } from '@/lib/tradeApi';
import { formatUtcTime } from '@/components/trades/tradeMeta';
import { Alert, Badge, Button, Drawer, type BadgeTone } from '@/components/ui';

export interface TimelineEntry {
  id: string | number;
  title: string;
  badgeText?: string;
  badgeTone?: BadgeTone;
  transition?: string;
  time?: string;
  meta?: string;
  detail?: string;
}

/** 原型同款竖向轨道时间轴（左竖线 + 圆点标记，供订单抽屉、拒付抗辩抽屉及独立时间轴抽屉复用） */
export function VerticalTimeline({
  entries,
  emptyText = '暂无状态轨迹记录',
}: {
  entries: TimelineEntry[];
  emptyText?: string;
}) {
  if (entries.length === 0) {
    return (
      <div className="rounded-apple-md border border-dashed border-apple-hairline bg-apple-surface-pearl px-4 py-6 text-center text-xs text-apple-ink-muted-48">
        {emptyText}
      </div>
    );
  }

  return (
    <ol className="relative ml-2 border-l-2 border-apple-hairline pl-4 space-y-3">
      {entries.map((entry, idx) => (
        <li key={entry.id ?? idx} className="relative">
          <span
            aria-hidden="true"
            className="absolute -left-5.5 top-1.5 h-2.5 w-2.5 rounded-apple-full bg-apple-primary ring-4 ring-apple-canvas"
          />
          <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-3.5 py-2.5 space-y-1">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-1.5">
                {entry.badgeText ? (
                  <Badge tone={entry.badgeTone ?? 'indigo'}>{entry.badgeText}</Badge>
                ) : null}
                <span className="text-xs font-semibold text-apple-ink">{entry.title}</span>
                {entry.transition ? (
                  <span className="font-mono text-xs text-apple-ink-muted-80">{entry.transition}</span>
                ) : null}
              </div>
              {entry.time ? (
                <span className="inline-flex items-center gap-1 text-xs font-mono text-apple-ink-muted-48">
                  <Clock className="h-3 w-3" />
                  {entry.time}
                </span>
              ) : null}
            </div>
            {entry.meta ? <div className="text-xs text-apple-ink-muted-48">{entry.meta}</div> : null}
            {entry.detail ? (
              <p className="text-xs text-apple-ink-muted-80 leading-relaxed break-all">{entry.detail}</p>
            ) : null}
          </div>
        </li>
      ))}
    </ol>
  );
}

interface CaseTimelineDrawerProps {
  open: boolean;
  onClose: () => void;
  caseType: 1 | 2 | 3;
  caseNo: string;
  orderNo?: string;
}

export const TIMELINE_TRIGGER_LABELS: Record<number, string> = {
  1: '系统自动',
  2: '运营人工',
  3: '上游通知',
  4: '商户发起',
};

export function mapCaseTimelinesToEntries(items: PayinCaseTimelineInfo[]): TimelineEntry[] {
  return items.map((ev, idx) => ({
    id: ev.id ?? idx,
    title: ev.action || 'EVENT',
    badgeText: TIMELINE_TRIGGER_LABELS[ev.trigger_source ?? 1] ?? '系统',
    badgeTone: ev.trigger_source === 2 ? 'amber' : ev.trigger_source === 3 ? 'cyan' : 'indigo',
    transition:
      ev.before_status || ev.after_status
        ? `${ev.before_status || '—'} → ${ev.after_status || '—'}`
        : undefined,
    time: formatUtcTime(ev.created_at),
    meta: ev.operator_id ? `操作人 ID：${ev.operator_id}` : undefined,
    detail: ev.detail || undefined,
  }));
}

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
      footer={
        <>
          <Button type="button" size="sm" variant="secondary" onClick={() => void load()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新轨迹
          </Button>
          <Button type="button" size="sm" variant="secondary" onClick={onClose}>
            关闭
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && <Alert tone="red">{error}</Alert>}
        {loading ? (
          <div className="py-10 text-center text-xs text-apple-ink-muted-48">正在加载时间轴轨迹…</div>
        ) : (
          <VerticalTimeline entries={mapCaseTimelinesToEntries(items)} emptyText="暂无操作轨迹记录" />
        )}
      </div>
    </Drawer>
  );
}
