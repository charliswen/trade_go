import { useEffect, useId, useState } from 'react';
import { Check, Copy, ShieldCheck } from 'lucide-react';
import { Badge, Button } from '@/components/ui';
import { cn } from '@/lib/cn';
import type { MerchantBalanceItem, MerchantInfo, MerchantOverviewItem } from '@/lib/api';
import { copyToClipboard, KYB_STATUS_META, MERCHANT_STATUS_META, MERCHANT_TYPE_META } from './constants';
import { describeCurrencyCapability, formatAmount, isZeroAmount, prioritizeCurrency, reserveTooltip } from './merchantOverviewView';

const BALANCE_COLUMNS = [
  { key: 'available', label: '可用', color: 'text-apple-ink font-semibold' },
  { key: 'advance', label: '预支', color: 'text-amber-700' },
  { key: 'reserve_total', label: '保证金', color: 'text-indigo-700 underline decoration-dashed underline-offset-2' },
  { key: 'pending', label: '在途', color: 'text-apple-ink-muted-80' },
  { key: 'frozen', label: '冻结', color: 'text-rose-700' },
] as const;

const PERMISSION_COLORS = {
  payin: 'bg-indigo-50 text-indigo-700',
  payout: 'bg-emerald-50 text-emerald-700',
  withdraw: 'bg-sky-50 text-sky-700',
};

const TABLE_COLUMNS = [
  '商户号 / 主体信息',
  '代理 / 分组',
  '多币种账户资金（可用 / 预支 / 保证金 / 在途 / 冻结）',
  '业务能力 / 结算',
  '状态 / KYB',
  '操作',
];

function BalanceMatrix({ balances, currency }: { balances: MerchantBalanceItem[]; currency: string }) {
  const [expanded, setExpanded] = useState(false);
  const tableId = useId();
  if (balances.length === 0) return <span className="text-apple-ink-muted-48">暂无资金账户</span>;

  const ordered = prioritizeCurrency(balances, currency);
  const visible = expanded ? ordered : ordered.slice(0, 2);

  return (
    <div className="overflow-hidden rounded-apple-sm border border-apple-divider-soft bg-apple-surface-pearl">
      <table id={tableId} className="w-full whitespace-nowrap" aria-label="多币种账户余额">
        <thead className="bg-apple-canvas-parchment text-apple-ink-muted-80">
          <tr>
            <th scope="col" className="px-apple-xs py-apple-xs font-semibold">币种</th>
            {BALANCE_COLUMNS.map(({ key, label }) => (
              <th scope="col" key={key} className="px-apple-xs py-apple-xs text-right font-semibold">{label}</th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-apple-divider-soft">
          {visible.map((balance) => (
            <tr key={balance.currency} className={cn(balance.currency === currency && 'bg-apple-primary/8')}>
              <th scope="row" className="px-apple-xs py-apple-xs font-mono font-semibold text-apple-ink">
                {balance.currency}
              </th>
              {BALANCE_COLUMNS.map(({ key, color }) => (
                <td key={key} className="px-apple-xs py-apple-xs text-right font-mono tabular-nums">
                  <span
                    className={cn(isZeroAmount(balance[key]) ? 'text-apple-ink-muted-48' : color)}
                    title={key === 'reserve_total' ? reserveTooltip(balance) : undefined}
                  >
                    {formatAmount(balance[key])}
                  </span>
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {ordered.length > 2 && (
        <div className="border-t border-apple-divider-soft p-apple-xxs">
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="text-apple-fine-print text-apple-primary"
            aria-expanded={expanded}
            aria-controls={tableId}
            onClick={(event) => {
              event.stopPropagation();
              setExpanded((current) => !current);
            }}
          >
            {expanded ? '收起币种明细' : `展开全部 ${ordered.length} 个币种 (+${ordered.length - 2})`}
          </Button>
        </div>
      )}
    </div>
  );
}

function CurrencyCapabilities({ item, currency }: { item: MerchantOverviewItem; currency: string }) {
  return (
    <div className="space-y-apple-xxs">
      {item.currency_capabilities.map((capability) => {
        const { permissions, cycle, tooltip } = describeCurrencyCapability(capability);
        const matches = capability.currency === currency;
        return (
          <div
            key={capability.currency}
            title={tooltip}
            className={cn(
              'flex items-center gap-apple-xxs rounded-apple-sm border px-apple-xs py-apple-xxs whitespace-nowrap',
              matches ? 'border-apple-primary/25 bg-apple-primary/8' : 'border-apple-divider-soft bg-apple-surface-pearl',
            )}
          >
            <span className="font-mono font-semibold">{capability.currency}</span>
            {permissions.map(({ key, label, enabled }) => (
              <span
                key={key}
                className={cn(
                  'rounded-apple-xs px-apple-xxs py-apple-xxs',
                  enabled ? PERMISSION_COLORS[key] : 'text-apple-ink-muted-48 line-through',
                )}
              >
                {label}<span className="sr-only">{enabled ? '已启用' : '未启用'}</span>
              </span>
            ))}
            <span className="ml-auto pl-apple-xxs font-mono font-semibold text-apple-ink-muted-80">{cycle}</span>
          </div>
        );
      })}
      <div className="text-apple-ink-muted-48">
        代收 <strong className="font-mono text-indigo-700">{item.payin_product_count}</strong>
        {' · 代付 '}<strong className="font-mono text-emerald-700">{item.payout_product_count}</strong>
        {item.exclusive_channel_count > 0 && <>{' · 专属 '}<strong className="font-mono text-indigo-700">{item.exclusive_channel_count}</strong></>}
      </div>
    </div>
  );
}

function MerchantNumber({ merchantNo }: { merchantNo: string }) {
  const [feedback, setFeedback] = useState<{ copied: boolean }>();
  useEffect(() => {
    if (!feedback) return;
    const timer = window.setTimeout(() => setFeedback(undefined), 1500);
    return () => window.clearTimeout(timer);
  }, [feedback]);

  const label = feedback?.copied ? '已复制商户号' : feedback ? '复制失败，点击重试' : '复制商户号';
  return (
    <>
      <span className="font-mono font-semibold text-apple-primary">{merchantNo}</span>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="px-apple-xxs"
        title={label}
        aria-label={label}
        onClick={async (event) => {
          event.stopPropagation();
          setFeedback({ copied: await copyToClipboard(merchantNo) });
        }}
      >
        {feedback?.copied ? (
          <Check className="size-apple-sm text-emerald-700" aria-hidden="true" />
        ) : (
          <Copy className={cn('size-apple-sm', feedback && 'text-rose-700')} aria-hidden="true" />
        )}
      </Button>
      <span className="sr-only" role="status">{feedback && label}</span>
    </>
  );
}

export function MerchantOverviewTable({
  items,
  loading,
  currency,
  error,
  onOpen,
  onConfigureAccess,
  onChangeStatus,
}: {
  items: MerchantOverviewItem[];
  loading: boolean;
  currency: string;
  error: boolean;
  onOpen: (merchantId: number) => void;
  onConfigureAccess: (merchantId: number) => void;
  onChangeStatus: (merchant: MerchantInfo) => void;
}) {
  return (
    <div className="overflow-x-auto" tabIndex={0} role="region" aria-label="商户档案列表">
      <table className="w-full text-left text-apple-fine-print text-apple-ink" aria-busy={loading}>
        <thead className="border-b border-apple-divider-soft bg-apple-canvas-parchment/70 text-apple-ink-muted-80">
          <tr>
            {TABLE_COLUMNS.map((label, index) => (
              <th scope="col" key={label} className={cn('px-apple-sm py-apple-sm font-semibold', index === 5 && 'text-right')}>
                {label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-apple-divider-soft">
          {loading || items.length === 0 ? (
            <tr>
              <td colSpan={TABLE_COLUMNS.length} className="px-apple-md py-apple-xxl text-center text-apple-caption text-apple-ink-muted-48">
                {loading ? '加载商户数据中…' : error ? '商户列表暂不可用，请刷新重试' : '暂无符合条件的商户数据'}
              </td>
            </tr>
          ) : items.map((item) => {
            const { merchant } = item;
            const type = MERCHANT_TYPE_META[merchant.merchant_type ?? 2] ?? { label: '主体', tone: 'slate' as const };
            const status = MERCHANT_STATUS_META[merchant.status ?? 1] ?? { label: '未知状态', tone: 'slate' as const };
            const kyb = KYB_STATUS_META[merchant.kyb_status ?? 0] ?? { label: '未知', tone: 'slate' as const };
            const groups = merchant.groups ?? [];
            return (
              <tr
                key={merchant.id}
                onClick={() => onOpen(merchant.id)}
                className="cursor-pointer transition-colors hover:bg-apple-surface-pearl"
              >
                <td className="px-apple-sm py-apple-sm align-top">
                  <div className="flex flex-wrap items-center gap-x-apple-xxs">
                    <MerchantNumber merchantNo={merchant.merchant_no} />
                    <Badge tone={type.tone}>{type.label}</Badge>
                    <Badge tone="slate" className="font-mono">{merchant.country_code || '—'}</Badge>
                  </div>
                  <div className="mt-apple-xxs max-w-3xs truncate text-apple-caption-strong font-semibold" title={merchant.merchant_name}>
                    {merchant.merchant_name}
                  </div>
                  <div className="mt-apple-xxs max-w-3xs truncate text-apple-ink-muted-48" title={merchant.email}>
                    {merchant.email || '—'}
                  </div>
                </td>
                <td className="space-y-apple-xs px-apple-sm py-apple-sm align-top">
                  {merchant.agent_no ? (
                    <div className="text-apple-ink-muted-80">
                      <strong className="font-mono">{merchant.agent_no}</strong>
                      {merchant.agent_name && ` · ${merchant.agent_name}`}
                    </div>
                  ) : <div className="text-apple-ink-muted-48">直属平台</div>}
                  <div className="flex flex-wrap gap-apple-xxs">
                    {groups.length ? groups.map((group) => (
                      <Badge key={group.id} tone="indigo">{group.group_name}</Badge>
                    )) : <span className="text-apple-ink-muted-48">未分组</span>}
                  </div>
                </td>
                <td className="px-apple-sm py-apple-sm align-top">
                  <BalanceMatrix balances={item.balances} currency={currency} />
                </td>
                <td className="px-apple-sm py-apple-sm align-top">
                  <CurrencyCapabilities item={item} currency={currency} />
                </td>
                <td className="px-apple-sm py-apple-sm align-top">
                  <div className="flex flex-col items-start gap-apple-xs">
                    <div className="flex items-center gap-apple-xxs">
                      <Badge tone={status.tone} dot>{status.label}</Badge>
                      {merchant.enable_ip_whitelist && (
                        <span title="已启用 IP 白名单" role="img" aria-label="已启用 IP 白名单">
                          <ShieldCheck className="size-apple-sm text-apple-ink-muted-48" aria-hidden="true" />
                        </span>
                      )}
                    </div>
                    <Badge tone={kyb.tone}>KYB {kyb.label}</Badge>
                  </div>
                </td>
                <td className="px-apple-sm py-apple-sm align-top">
                  <div className="flex flex-wrap justify-end gap-apple-xxs" onClick={(event) => event.stopPropagation()}>
                    <Button type="button" size="sm" variant="secondary" onClick={() => onOpen(merchant.id)}>基础配置</Button>
                    <Button type="button" size="sm" variant="secondary" onClick={() => onConfigureAccess(merchant.id)}>收付配置</Button>
                    <Button type="button" size="sm" variant="ghost" onClick={() => onChangeStatus(merchant)}>状态</Button>
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
