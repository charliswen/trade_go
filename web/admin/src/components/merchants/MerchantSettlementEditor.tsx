import { Copy } from 'lucide-react';
import { Alert, Badge, Button, Card, Input, PercentInput, Select } from '@/components/ui';
import { cn } from '@/lib/cn';
import { percentInputToDecimal } from '@/lib/percent';
import { markElementFormDirty } from '@/lib/unsavedGuard';
import { MerchantDetailField, MerchantDetailSectionHeading } from './MerchantDetailFields';
import {
  copyCurrencyConfig, describePermissions, PERMISSION_FIELDS, SETTLEMENT_OPTIONS, settlementPreview,
  type CurrencyConfig, type CurrencyConfigs, type SettlementDraft,
} from './merchantDetailView';
import { formatAmount, isZeroAmount } from './merchantOverviewView';

const cell = 'px-apple-sm py-apple-xs whitespace-nowrap';

export function MerchantSettlementEditor({ configs, currency, unknownCurrencies, onSelect, onChange }: {
  configs: CurrencyConfigs;
  currency?: string;
  unknownCurrencies: string[];
  onSelect: (currency: string) => void;
  onChange: (configs: CurrencyConfigs) => void;
}) {
  const current = currency ? configs[currency] : undefined;
  const currencyRows = Object.values(configs);
  const code = current?.permission.currency ?? '';
  const unknown = unknownCurrencies.includes(code);

  function update(config: CurrencyConfig) {
    onChange({ ...configs, [config.permission.currency]: config });
  }

  function updateSettlement(key: keyof SettlementDraft, value: string) {
    if (current) update({ ...current, settlement: { ...current.settlement, [key]: value } });
  }

  return (
    <Card className="space-y-apple-md p-apple-md">
      <MerchantDetailSectionHeading
        title="分币种业务权限与结算保证金"
        description="按币种独立配置代收、代付、提现权限以及结算与保证金策略。"
        actions={<Button type="button" variant="secondary" disabled={!current || currencyRows.length < 2 || unknownCurrencies.length > 0} onClick={(event) => {
          markElementFormDirty(event.currentTarget);
          onChange(copyCurrencyConfig(configs, code));
        }}><Copy aria-hidden="true" className="size-apple-sm" />复制当前币种配置至全部币种</Button>}
      />
      {current ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-apple-xs rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-apple-sm">
            <div role="group" aria-label="切换配置币种" className="flex flex-wrap items-center gap-apple-xs">
              <span className="text-apple-caption-strong">切换配置币种</span>
              {currencyRows.map(({ permission, settlement }) => (
                <Button key={permission.currency} type="button" size="sm" variant={permission.currency === code ? 'primary' : 'secondary'}
                  aria-pressed={permission.currency === code} onClick={() => onSelect(permission.currency)}>
                  <span className="font-mono">{permission.currency}</span>
                  <Badge>{unknownCurrencies.includes(permission.currency) ? '未读取' : settlement.cycle || '未配'}</Badge>
                </Button>
              ))}
            </div>
            <p className="text-apple-fine-print leading-normal text-apple-ink-muted-80">当前正在编辑 <strong className="font-mono">{code}</strong> 的业务权限、结算周期与保证金</p>
          </div>
          <div className="grid grid-cols-1 gap-apple-sm md:grid-cols-3">
            {PERMISSION_FIELDS.map(({ key, label, help }) => (
              <label key={key} className="flex cursor-pointer items-center justify-between gap-apple-xs rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-apple-sm">
                <span className="space-y-apple-xxs">
                  <span className="block text-apple-caption-strong">{code} {label}</span>
                  <span className="block text-apple-fine-print leading-normal text-apple-ink-muted-80">{help}</span>
                </span>
                <span className="relative shrink-0">
                  <input type="checkbox" role="switch" aria-label={`${code} ${label}`} checked={current.permission[key]}
                    className="peer sr-only" onChange={(event) => update({ ...current, permission: { ...current.permission, [key]: event.target.checked } })} />
                  <span aria-hidden="true" className="flex h-apple-lg w-apple-xxl items-center rounded-apple-pill bg-apple-ink-muted-48 px-apple-xxs transition-colors peer-checked:justify-end peer-checked:bg-apple-primary peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-apple-primary-focus">
                    <span className="size-apple-md rounded-apple-pill bg-apple-canvas" />
                  </span>
                </span>
              </label>
            ))}
          </div>
          {unknown ? <Alert tone="amber">尚未读取 {code} 的账务策略。可以保存业务权限，刷新取得现有策略后再编辑结算与保证金。</Alert> : (
            <>
              <div className="grid grid-cols-1 gap-apple-sm md:grid-cols-2 xl:grid-cols-4">
                <MerchantDetailField id="merchant-settle-cycle" label={`${code} 结算周期`}>
                  <Select id="merchant-settle-cycle" className="font-mono" value={current.settlement.cycle} onChange={(event) => updateSettlement('cycle', event.target.value)}>
                    {!SETTLEMENT_OPTIONS.some(([value]) => value === current.settlement.cycle) &&
                      <option value={current.settlement.cycle}>{current.settlement.cycle || '请选择结算周期'}</option>}
                    {SETTLEMENT_OPTIONS.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                  </Select>
                </MerchantDetailField>
                <MerchantDetailField id="merchant-rolling-percent" label="循环保证金比例（填 10 即 10%）">
                  <PercentInput id="merchant-rolling-percent" inputMode="decimal" value={current.settlement.rollingPercent} onChange={(event) => updateSettlement('rollingPercent', event.target.value)} />
                  <p className="mt-apple-xxs text-apple-fine-print leading-normal text-apple-ink-muted-80">系统换算系数：{percentInputToDecimal(current.settlement.rollingPercent, '0')}</p>
                </MerchantDetailField>
                <MerchantDetailField id="merchant-rolling-days" label="循环保证金留存天数">
                  <div className="relative">
                    <Input id="merchant-rolling-days" inputMode="numeric" className="pr-apple-xl font-mono" value={current.settlement.rollingDays} onChange={(event) => updateSettlement('rollingDays', event.target.value)} />
                    <span aria-hidden="true" className="pointer-events-none absolute inset-y-0 right-apple-sm flex items-center text-apple-fine-print text-apple-ink-muted-80">天</span>
                  </div>
                  <div className="mt-apple-xxs flex flex-wrap gap-apple-xxs">
                    {[30, 90, 180].map((days) => (
                      <Button type="button" size="sm" variant="secondary" key={days} onClick={(event) => {
                        markElementFormDirty(event.currentTarget);
                        updateSettlement('rollingDays', String(days));
                      }}>{days} 天</Button>
                    ))}
                  </div>
                  <p className="mt-apple-xxs text-apple-fine-print leading-normal text-apple-ink-muted-80">填 0 时按账务默认的 90 天保存。</p>
                </MerchantDetailField>
                <MerchantDetailField id="merchant-rolling-cap" label={`循环保证金收取上限（${code}）`}>
                  <Input id="merchant-rolling-cap" inputMode="decimal" className="font-mono" value={current.settlement.rollingCap} onChange={(event) => updateSettlement('rollingCap', event.target.value)} />
                  <p className="mt-apple-xxs text-apple-fine-print leading-normal text-apple-ink-muted-80">达到上限后停止计提。填 0 表示不封顶。</p>
                </MerchantDetailField>
              </div>
              <div className="grid grid-cols-1 gap-apple-sm md:grid-cols-2 xl:grid-cols-4">
                <MerchantDetailField id="merchant-fixed-reserve" label={`固定保证金金额（${code}）`}>
                  <Input id="merchant-fixed-reserve" inputMode="decimal" className="font-mono" value={current.settlement.fixedTarget} onChange={(event) => updateSettlement('fixedTarget', event.target.value)} />
                </MerchantDetailField>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-apple-sm text-apple-caption text-apple-ink">
                {settlementPreview(current)}
              </div>
            </>
          )}
          <div className="overflow-x-auto rounded-apple-md border border-apple-divider-soft">
            <table className="w-full text-left text-apple-fine-print leading-normal">
              <caption className="sr-only">全币种业务权限与结算保证金汇总</caption>
              <thead className="bg-apple-surface-pearl text-apple-ink-muted-80">
                <tr>
                  {['币种', '业务权限', '结算周期', '循环保证金比例', '留存天数', '循环收取上限', '固定保证金'].map((label) => (
                    <th scope="col" key={label} className={cell}>{label}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {currencyRows.map(({ permission, settlement }) => {
                  const rowCode = permission.currency;
                  const unavailable = unknownCurrencies.includes(rowCode);
                  const money = (value: string) => formatAmount(value.trim() || '0');
                  return (
                    <tr key={rowCode} onClick={() => onSelect(rowCode)} className={cn(
                      'cursor-pointer border-t border-apple-divider-soft hover:bg-apple-primary/6',
                      rowCode === code && 'bg-apple-primary/8',
                    )}>
                      <th scope="row" className={cell}>
                        <Button size="sm" variant="ghost" type="button" className="font-mono" aria-pressed={rowCode === code}
                          onClick={(event) => { event.stopPropagation(); onSelect(rowCode); }}>{rowCode}</Button>
                      </th>
                      <td className={cell}>{describePermissions(permission)}</td>
                      <td className={cell}>{unavailable ? '未读取' : settlement.cycle || '—'}</td>
                      <td className={cell}>{unavailable ? '—' : `${settlement.rollingPercent || '0'}%`}</td>
                      <td className={cell}>{unavailable ? '—' : settlement.rollingDays || '—'}</td>
                      <td className={cell}>{unavailable ? '—' : isZeroAmount(settlement.rollingCap || '0') ? '不封顶' : money(settlement.rollingCap)}</td>
                      <td className={cell}>{unavailable ? '—' : money(settlement.fixedTarget)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      ) : <p className="text-apple-caption text-apple-ink-muted-80">请先选择要开通的币种。</p>}
    </Card>
  );
}
