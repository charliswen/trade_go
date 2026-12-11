import type { ReactNode } from 'react';
import { Badge, Button, StatCard } from '@/components/ui';
import type { MerchantOverviewSummary } from '@/lib/api';
import { formatAmount } from './merchantOverviewView';

function StatFooter({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap items-center justify-between gap-apple-xxs text-apple-ink-muted-48">{children}</div>;
}

export function MerchantOverviewStats({
  summary,
  summaryReady,
  onFilterFrozen,
  onReviewKyb,
}: {
  summary?: MerchantOverviewSummary;
  summaryReady: boolean;
  onFilterFrozen: () => void;
  onReviewKyb: () => void;
}) {
  const counts = summaryReady ? summary : undefined;
  const pool = summary?.usd_pool_ready ? summary : undefined;

  return (
    <section aria-label="商户运营概览" className="grid grid-cols-1 gap-apple-sm sm:grid-cols-2 xl:grid-cols-4">
      <StatCard
        label="商户 / 代理总数"
        value={counts?.total_count ?? '—'}
        badge={<Badge tone="indigo">{counts?.merchant_count ?? '—'} 商户 · {counts?.agent_count ?? '—'} 代理</Badge>}
        footer={<StatFooter><span>正常活跃 {counts?.active_count ?? '—'} 户</span><span>多币种六池托管</span></StatFooter>}
      />
      <StatCard
        label="风控异常商户"
        value={<span className="text-amber-700">{counts?.risk_count ?? '—'}</span>}
        badge={<Badge tone="amber" dot>观察 / 冻结</Badge>}
        footer={(
          <StatFooter>
            <span>
              {counts?.observe_count ?? '—'} 户观察 · {counts?.frozen_count ?? '—'} 户冻结
              {counts && counts.throttle_count > 0 && ` · ${counts.throttle_count} 户限流`}
            </span>
            <Button type="button" size="sm" variant="ghost" className="px-apple-xs text-apple-primary" onClick={onFilterFrozen}>
              仅看冻结 →
            </Button>
          </StatFooter>
        )}
      />
      <StatCard
        label="KYB 合规待审"
        value={counts?.kyb_pending_count ?? '—'}
        badge={<Badge tone="indigo">Compliance</Badge>}
        footer={(
          <StatFooter>
            <span>{counts?.kyb_pending_count ?? '—'} 户审核中 · {counts?.kyb_rejected_count ?? '—'} 户已驳回</span>
            <Button type="button" size="sm" variant="ghost" className="px-apple-xs text-apple-primary" onClick={onReviewKyb}>
              去审核 →
            </Button>
          </StatFooter>
        )}
      />
      <StatCard
        label="商户资金池概览（USD 汇总）"
        value={(
          <span className="break-all text-apple-tagline">
            {pool ? `${formatAmount(pool.usd_available_total)} USD` : '账务待联机'}
          </span>
        )}
        badge={<Badge tone="green" dot>多币种实时</Badge>}
        footer={(
          <StatFooter>
            <span className="font-mono tabular-nums text-amber-700">预支 {formatAmount(pool?.usd_advance_total)}</span>
            <span className="font-mono tabular-nums text-indigo-700">保证金 {formatAmount(pool?.usd_reserve_total)}</span>
          </StatFooter>
        )}
      />
    </section>
  );
}
