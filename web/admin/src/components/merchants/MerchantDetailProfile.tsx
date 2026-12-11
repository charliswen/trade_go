import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Save } from 'lucide-react';
import {
  Alert, Badge, Button, Card, CountrySelect, CurrencyMultiSelect, Input, Label, Select, Textarea, type CurrencyOption,
} from '@/components/ui';
import { adminApi, type GetMerchantResp, type MerchantGroupInfo, type MerchantInfo } from '@/lib/api';
import { cn } from '@/lib/cn';
import { markElementFormDirty } from '@/lib/unsavedGuard';
import { BUSINESS_TYPE_PRESETS, COUNTRY_PRESETS, GROUP_STATUS_META, MERCHANT_STATUS_META } from './constants';
import { detailCurrencies, errorMessage, saveMerchantPolicies, unknownSettlementCurrencies, type MerchantFunds } from './merchantDetailData';
import { MerchantDetailField, MerchantDetailSectionHeading } from "./MerchantDetailFields";
import { MerchantSettlementEditor } from './MerchantSettlementEditor';
import { sameSettlement, settlementFromPolicy, syncCurrencyConfigs, validateSettlement } from './merchantDetailView';
import { MERCHANT_STATUS_ORDER } from './MerchantStatusModal';

const COUNTRY_TIMEZONES: Readonly<Record<string, string>> = {
  AR: 'America/Argentina/Buenos_Aires', EC: 'America/Guayaquil', UY: 'America/Montevideo',
  PY: 'America/Asuncion', BO: 'America/La_Paz', CR: 'America/Costa_Rica', PA: 'America/Panama',
  DO: 'America/Santo_Domingo', CA: 'America/Toronto', FR: 'Europe/Paris', ES: 'Europe/Madrid',
  IT: 'Europe/Rome', NL: 'Europe/Amsterdam', PT: 'Europe/Lisbon', BE: 'Europe/Brussels',
  CH: 'Europe/Zurich', AT: 'Europe/Vienna', SE: 'Europe/Stockholm', NO: 'Europe/Oslo',
  DK: 'Europe/Copenhagen', FI: 'Europe/Helsinki', PL: 'Europe/Warsaw', CZ: 'Europe/Prague',
  IE: 'Europe/Dublin', GR: 'Europe/Athens', RO: 'Europe/Bucharest', TR: 'Europe/Istanbul',
  CN: 'Asia/Shanghai', TW: 'Asia/Taipei', KR: 'Asia/Seoul', PK: 'Asia/Karachi', BD: 'Asia/Dhaka',
  AU: 'Australia/Sydney', NZ: 'Pacific/Auckland', SA: 'Asia/Riyadh', EG: 'Africa/Cairo',
  KE: 'Africa/Nairobi', GH: 'Africa/Accra',
};

export function MerchantDetailProfile({ merchant, detail, groups, currencyOptions, funds, busy, onBusy, onStatus, onSaved }: {
  merchant: MerchantInfo;
  detail: GetMerchantResp;
  groups: MerchantGroupInfo[];
  currencyOptions: CurrencyOption[];
  funds: MerchantFunds;
  busy: boolean;
  onBusy: (saving: boolean) => void;
  onStatus: (status: number) => void;
  onSaved: (problems: string[]) => Promise<void>;
}) {
  const [profile, setProfile] = useState(() => ({
    merchant_name: merchant.merchant_name,
    email: merchant.email ?? '',
    country_code: merchant.country_code ?? '',
    business_type: merchant.business_type ?? '',
    timezone: merchant.timezone ?? '',
    locale: merchant.locale ?? '',
    phone_code: merchant.phone_code ?? '',
    phone: merchant.phone ?? '',
    risk_level: String(merchant.risk_level ?? 0),
    remark: merchant.remark ?? '',
  }));
  const [targetStatus, setTargetStatus] = useState(merchant.status ?? 1);
  const [reason, setReason] = useState('');
  const [groupIds, setGroupIds] = useState(detail.group_ids ?? (detail.groups ?? merchant.groups ?? []).map((group) => group.id));
  const permissions = detail.currency_permissions ?? merchant.currency_permissions ?? [];
  const fallback = {
    payin_enabled: Boolean(merchant.payin_enabled),
    payout_enabled: Boolean(merchant.payout_enabled),
    withdraw_enabled: Boolean(merchant.withdraw_enabled),
  };
  const [configs, setConfigs] = useState(() => syncCurrencyConfigs(detailCurrencies(detail), {}, permissions, fallback, funds.policies));
  const previousFunds = useRef(funds);
  const editedSettlements = useRef(new Set<string>());
  const [activeCurrency, setActiveCurrency] = useState('');
  const [error, setError] = useState('');
  const currencies = Object.keys(configs);
  const unknownCurrencies = unknownSettlementCurrencies(funds, currencies);
  const currentCurrency = currencies.includes(activeCurrency) ? activeCurrency : currencies[0];
  const statusChanged = targetStatus !== (merchant.status ?? 1);
  const groupOptions = [...new Map([
    ...(detail.groups ?? merchant.groups ?? []).map((group): [number, MerchantGroupInfo] => [group.id, group]),
    ...groups.map((group): [number, MerchantGroupInfo] => [group.id, group]),
  ]).values()];

  useEffect(() => {
    if (previousFunds.current === funds) return;
    previousFunds.current = funds;
    setConfigs((drafts) => {
      const unread = unknownSettlementCurrencies(funds, Object.keys(drafts));
      return Object.fromEntries(Object.entries(drafts).map(([code, config]) => [
        code,
        !unread.includes(code) && !editedSettlements.current.has(code)
          ? { ...config, settlement: settlementFromPolicy(funds.policies[code]) }
          : config,
      ]));
    });
  }, [funds]);

  function changeConfigs(next: typeof configs) {
    for (const [code, config] of Object.entries(next)) {
      if (configs[code] && !sameSettlement(config.settlement, configs[code].settlement)) {
        if (sameSettlement(config.settlement, settlementFromPolicy(funds.policies[code]))) editedSettlements.current.delete(code);
        else editedSettlements.current.add(code);
      }
    }
    setConfigs(next);
  }

  function changeProfile(key: keyof typeof profile, value: string) {
    setProfile((prev) => ({ ...prev, [key]: value }));
  }

  function changeCountry(code: string) {
    const preset = COUNTRY_PRESETS.find((option) => option.code === code);
    setProfile((prev) => ({
      ...prev,
      country_code: code,
      timezone: preset?.timezone ?? COUNTRY_TIMEZONES[code] ?? prev.timezone,
      ...(preset && { locale: preset.locale, phone_code: preset.phoneCode }),
    }));
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const form = event.currentTarget;
    const fail = (message: string) => {
      setError(message);
      markElementFormDirty(form);
    };
    setError('');
    if (!profile.merchant_name.trim()) return fail('请填写商户名称');
    if (!currencies.length) return fail('请至少开通一个币种');
    if (statusChanged && !reason.trim()) return fail('请填写状态变更原因');
    const risk = Number(profile.risk_level);
    if (!/^\d+$/.test(profile.risk_level) || risk > 99) return fail('风控等级须为 0–99 的整数');
    for (const currency of currencies) {
      if (unknownCurrencies.includes(currency) && !editedSettlements.current.has(currency)) continue;
      const problem = validateSettlement(configs[currency].settlement);
      if (problem) {
        setActiveCurrency(currency);
        return fail(`${currency}：${problem}`);
      }
    }

    onBusy(true);
    try {
      try {
        await adminApi.updateMerchant(merchant.id, {
          ...profile,
          merchant_name: profile.merchant_name.trim(),
          risk_level: risk,
          update_currencies: true,
          currencies,
          currency_permissions: currencies.map((currency) => configs[currency].permission),
          update_groups: true,
          group_ids: groupIds,
        });
      } catch (err) {
        return fail(errorMessage(err, '保存商户档案失败'));
      }

      const problems: string[] = [];
      if (statusChanged) {
        try {
          const result = await adminApi.updateMerchantStatus(merchant.id, { target_status: targetStatus, reason: reason.trim() });
          onStatus(result.after_status ?? targetStatus);
          setReason('');
        } catch (err) {
          problems.push(`运行状态未更新：${errorMessage(err, '状态变更失败')}`);
        }
      }

      const policyResult = await saveMerchantPolicies(merchant, configs, editedSettlements.current);
      editedSettlements.current = new Set(policyResult.failed.filter((code) => editedSettlements.current.has(code)));
      problems.push(...policyResult.problems);
      if (problems.length) markElementFormDirty(form);
      await onSaved(problems);
    } finally {
      onBusy(false);
    }
  }

  const textField = (key: keyof typeof profile, label: string, options?: { required?: boolean; type?: string; placeholder?: string }) => (
    <MerchantDetailField id={key} label={label} required={options?.required}>
      <Input id={key} value={profile[key]} onChange={(event) => changeProfile(key, event.target.value)} {...options} />
    </MerchantDetailField>
  );

  return (
    <form onSubmit={(event) => void save(event)} className="space-y-apple-md">
      {error && <Alert>{error}</Alert>}
      <fieldset disabled={busy} className="min-w-0 space-y-apple-md">
        <Card className="space-y-apple-md p-apple-md">
          <MerchantDetailSectionHeading
            title="主体基础档案与分组"
            description="维护商户基本信息、上级代理归属、开通币种及所属分组。"
            actions={<Button type="submit" disabled={busy}><Save aria-hidden="true" className="size-apple-sm" />{busy ? '正在保存…' : '保存基础档案与结算'}</Button>}
          />
          <div className="grid grid-cols-1 gap-apple-sm md:grid-cols-2 xl:grid-cols-3">
            {textField('merchant_name', '商户名称', { required: true })}
            {textField('email', '联系邮箱', { type: 'email' })}
            <MerchantDetailField label="国家 / 地区与行业">
              <div className="grid grid-cols-2 gap-apple-xs">
                <Label htmlFor="country_code" className="sr-only">国家 / 地区</Label>
                <CountrySelect id="country_code" value={profile.country_code} onChange={changeCountry} emptyLabel="请选择国家 / 地区" />
                <Label htmlFor="business_type" className="sr-only">行业</Label>
                <Input id="business_type" list="merchant-business-types" value={profile.business_type} onChange={(event) => changeProfile('business_type', event.target.value)} placeholder="选择或填写行业" />
                <datalist id="merchant-business-types">{BUSINESS_TYPE_PRESETS.map((type) => <option key={type} value={type} />)}</datalist>
              </div>
            </MerchantDetailField>
            <MerchantDetailField label="上级代理" id="merchant-agent">
              <Input id="merchant-agent" readOnly value={merchant.agent_no ? `${merchant.agent_no} · ${merchant.agent_name || '-'}` : '直属平台'} />
            </MerchantDetailField>
            <MerchantDetailField label="开通币种（下拉多选）">
              <CurrencyMultiSelect
                label="开通币种"
                value={currencies}
                options={currencyOptions}
                disabled={busy}
                minSelected={1}
                onChange={(next) => {
                  for (const code of editedSettlements.current) if (!next.includes(code)) editedSettlements.current.delete(code);
                  setConfigs((prev) => syncCurrencyConfigs(next, prev, permissions, fallback, funds.policies));
                }}
              />
            </MerchantDetailField>
            <MerchantDetailField id="merchant-status" label="商户运行状态">
              <Select id="merchant-status" value={targetStatus} onChange={(event) => setTargetStatus(Number(event.target.value))}>
                {!MERCHANT_STATUS_META[targetStatus] && <option value={targetStatus}>状态 {targetStatus}</option>}
                {MERCHANT_STATUS_ORDER.map((status) => <option key={status} value={status}>{MERCHANT_STATUS_META[status].label}</option>)}
              </Select>
            </MerchantDetailField>
          </div>
          <div className={cn('grid transition-[grid-template-rows] motion-reduce:transition-none', statusChanged ? 'grid-rows-[1fr]' : 'grid-rows-[0fr]')}>
            <div className="min-h-0 overflow-hidden">
              <div hidden={!statusChanged} className="p-apple-xxs">
                <MerchantDetailField id="merchant-status-reason" label="状态变更原因（审计必填）" required={statusChanged}>
                  <Textarea id="merchant-status-reason" rows={2} required={statusChanged} value={reason} onChange={(event) => setReason(event.target.value)} />
                </MerchantDetailField>
              </div>
            </div>
          </div>
          <div className="grid grid-cols-1 gap-apple-sm border-t border-apple-divider-soft pt-apple-sm md:grid-cols-2 xl:grid-cols-3">
            {textField('timezone', '时区', { placeholder: '如 Asia/Singapore' })}
            {textField('locale', '默认语言', { placeholder: '如 zh-CN' })}
            <MerchantDetailField label="联系电话">
              <div className="grid grid-cols-[1fr_3fr] gap-apple-xs">
                <Label htmlFor="merchant-phone-code" className="sr-only">联系电话区号</Label>
                <Input id="merchant-phone-code" type="tel" value={profile.phone_code} placeholder="区号" onChange={(event) => changeProfile('phone_code', event.target.value)} />
                <Label htmlFor="merchant-phone" className="sr-only">联系电话号码</Label>
                <Input id="merchant-phone" type="tel" value={profile.phone} placeholder="号码" onChange={(event) => changeProfile('phone', event.target.value)} />
              </div>
            </MerchantDetailField>
            <MerchantDetailField id="merchant-risk" label="风控等级（0–99）">
              <Input id="merchant-risk" type="number" min={0} max={99} required value={profile.risk_level} onChange={(event) => changeProfile('risk_level', event.target.value)} />
            </MerchantDetailField>
            <div className="md:col-span-2">
              <MerchantDetailField id="merchant-remark" label="运营备注">
                <Textarea id="merchant-remark" rows={2} value={profile.remark} onChange={(event) => changeProfile('remark', event.target.value)} />
              </MerchantDetailField>
            </div>
          </div>
          <div className="space-y-apple-xs border-t border-apple-divider-soft pt-apple-md">
            <div className="flex flex-wrap items-center justify-between gap-apple-xs">
              <div className="space-y-apple-xxs">
                <h3 className="text-apple-caption-strong">绑定商户组（支持多选）</h3>
                <p className="text-apple-fine-print leading-normal text-apple-ink-muted-80">一个商户可同时归属多个商户组，保存后将同步至商户列表与收付配置页。</p>
              </div>
              <Badge tone="indigo">已绑定 {groupIds.length} 个商户组</Badge>
            </div>
            {groupOptions.length ? (
              <div className="grid grid-cols-1 gap-apple-xs sm:grid-cols-2 lg:grid-cols-3">
                {groupOptions.map((group) => {
                  const checked = groupIds.includes(group.id);
                  const status = GROUP_STATUS_META[group.status ?? 1];
                  return (
                    <label key={group.id} className={cn(
                      'flex min-w-0 cursor-pointer items-start gap-apple-xs rounded-apple-md border p-apple-sm transition-colors',
                      checked ? 'border-apple-primary bg-apple-primary/6' : 'border-apple-divider-soft bg-apple-surface-pearl hover:border-apple-primary-focus',
                    )}>
                      <input type="checkbox" checked={checked} disabled={!checked && group.status === 2}
                        className="size-apple-md shrink-0 accent-apple-primary"
                        onChange={() => setGroupIds((prev) => checked ? prev.filter((id) => id !== group.id) : [...prev, group.id])} />
                      <span className="min-w-0 space-y-apple-xxs">
                        <span className="flex flex-wrap items-center gap-apple-xxs">
                          <span className="break-all text-apple-caption-strong">{group.group_name}</span>
                          <Badge className="font-mono">{group.group_code}</Badge>
                          {status && <Badge tone={status.tone}>{status.label}</Badge>}
                        </span>
                        {group.remark && <span className="block break-words text-apple-fine-print leading-normal text-apple-ink-muted-80">{group.remark}</span>}
                      </span>
                    </label>
                  );
                })}
              </div>
            ) : <p className="text-apple-fine-print text-apple-ink-muted-80">暂无可显示的商户组。</p>}
          </div>
        </Card>
        <MerchantSettlementEditor configs={configs} currency={currentCurrency} unknownCurrencies={unknownCurrencies} onSelect={setActiveCurrency} onChange={changeConfigs} />
      </fieldset>
    </form>
  );
}
