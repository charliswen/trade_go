import { useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Link2, Plus, Save, UserCheck } from 'lucide-react';
import {
  adminApi,
  type GetMerchantResp,
  type MerchantGroupInfo,
  type MerchantInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Label,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  BUSINESS_TYPE_PRESETS,
  COOP_MODE_META,
  COUNTRY_PRESETS,
} from './constants';

export function MerchantProfileTab({
  detail,
  groups,
  currencies,
  referrers,
  onSaved,
}: {
  detail: GetMerchantResp;
  groups: MerchantGroupInfo[];
  currencies: string[];
  referrers: MerchantInfo[];
  onSaved: () => Promise<void> | void;
}) {
  const merchant = detail.merchant;

  // 基础资料与能力状态
  const [merchantName, setMerchantName] = useState('');
  const [businessType, setBusinessType] = useState('');
  const [countryCode, setCountryCode] = useState('');
  const [timezone, setTimezone] = useState('');
  const [locale, setLocale] = useState('');
  const [email, setEmail] = useState('');
  const [phoneCode, setPhoneCode] = useState('');
  const [phone, setPhone] = useState('');
  const [riskLevel, setRiskLevel] = useState<number>(0);
  const [remark, setRemark] = useState('');
  const [payinEnabled, setPayinEnabled] = useState(false);
  const [payoutEnabled, setPayoutEnabled] = useState(false);
  const [withdrawEnabled, setWithdrawEnabled] = useState(false);
  const [selectedCurrencies, setSelectedCurrencies] = useState<string[]>([]);
  const [customCurrency, setCustomCurrency] = useState('');
  const [selectedGroupIds, setSelectedGroupIds] = useState<number[]>([]);

  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 介绍人绑定状态
  const [referrerId, setReferrerId] = useState('');
  const [manualReferrerId, setManualReferrerId] = useState('');
  const [coopMode, setCoopMode] = useState<number>(1);
  const [refRemark, setRefRemark] = useState('');
  const [bindingRef, setBindingRef] = useState(false);
  const [refError, setRefError] = useState('');
  const [refNotice, setRefNotice] = useState('');

  useEffect(() => {
    if (!merchant) return;
    setMerchantName(merchant.merchant_name || '');
    setBusinessType(merchant.business_type || '');
    setCountryCode(merchant.country_code || '');
    setTimezone(merchant.timezone || '');
    setLocale(merchant.locale || '');
    setEmail(merchant.email || '');
    setPhoneCode(merchant.phone_code || '');
    setPhone(merchant.phone || '');
    setRiskLevel(merchant.risk_level ?? 0);
    setRemark(merchant.remark || '');
    setPayinEnabled(Boolean(merchant.payin_enabled));
    setPayoutEnabled(Boolean(merchant.payout_enabled));
    setWithdrawEnabled(Boolean(merchant.withdraw_enabled));
    setSelectedCurrencies(detail.currencies ?? merchant.currencies ?? []);
    setSelectedGroupIds(
      detail.group_ids ?? (detail.groups ?? merchant.groups ?? []).map((g) => g.id),
    );
    setError('');
    setNotice('');
  }, [detail, merchant]);

  if (!merchant) return null;

  const allCurrencyChoices = Array.from(new Set([...currencies, ...selectedCurrencies]));

  // 合并可用启用分组与当前已绑定分组，避免禁用历史组不可见
  const mergedGroupsMap = new Map<number, { id: number; code: string; name: string; disabled?: boolean }>();
  for (const g of groups) {
    if ((g.status ?? 1) === 1 || selectedGroupIds.includes(g.id)) {
      mergedGroupsMap.set(g.id, {
        id: g.id,
        code: g.group_code,
        name: g.group_name,
        disabled: (g.status ?? 1) !== 1,
      });
    }
  }
  for (const bg of detail.groups ?? []) {
    if (!mergedGroupsMap.has(bg.id)) {
      mergedGroupsMap.set(bg.id, {
        id: bg.id,
        code: bg.group_code,
        name: bg.group_name,
      });
    }
  }
  const availableGroups = Array.from(mergedGroupsMap.values());

  const handleSelectCountryPreset = (code: string) => {
    setCountryCode(code);
    const preset = COUNTRY_PRESETS.find((p) => p.code === code);
    if (!preset) return;
    setTimezone(preset.timezone);
    setLocale(preset.locale);
    setPhoneCode(preset.phoneCode);
  };

  const toggleCurrency = (code: string) => {
    setSelectedCurrencies((prev) =>
      prev.includes(code) ? prev.filter((c) => c !== code) : [...prev, code],
    );
  };

  const handleAddCustomCurrency = () => {
    const c = customCurrency.trim().toUpperCase();
    if (!/^[A-Z0-9]{2,8}$/.test(c)) return;
    if (!selectedCurrencies.includes(c)) {
      setSelectedCurrencies((prev) => [...prev, c]);
    }
    setCustomCurrency('');
  };

  const toggleGroup = (id: number) => {
    setSelectedGroupIds((prev) =>
      prev.includes(id) ? prev.filter((g) => g !== id) : [...prev, id],
    );
  };

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    if (!merchantName.trim()) {
      setError('商户名称不能为空');
      return;
    }
    const clampedRisk = Math.max(0, Math.min(99, Number.isFinite(riskLevel) ? riskLevel : 0));

    setSaving(true);
    try {
      await adminApi.updateMerchant(merchant.id, {
        merchant_name: merchantName.trim(),
        business_type: businessType.trim(),
        country_code: countryCode.trim().toUpperCase(),
        timezone: timezone.trim(),
        locale: locale.trim(),
        email: email.trim(),
        phone_code: phoneCode.trim(),
        phone: phone.trim(),
        payin_enabled: payinEnabled,
        payout_enabled: payoutEnabled,
        withdraw_enabled: withdrawEnabled,
        risk_level: clampedRisk,
        remark: remark.trim(),
        update_currencies: true,
        currencies: selectedCurrencies,
        update_groups: true,
        group_ids: selectedGroupIds,
      });
      setNotice('商户档案、业务开关与币种分组已保存');
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存商户档案失败');
    } finally {
      setSaving(false);
    }
  };

  const availableReferrers = referrers.filter((r) => r.id !== merchant.id);
  const referrerLookup = new Map(referrers.map((r) => [r.id, r]));
  const boundReferrers = detail.referrers ?? [];

  const handleBindReferrer = async (e: React.FormEvent) => {
    e.preventDefault();
    setRefError('');
    setRefNotice('');
    const targetId = Number(referrerId || manualReferrerId);
    if (!targetId || targetId <= 0 || targetId === merchant.id) {
      setRefError('请选择有效的介绍人主体（不可绑定自己）');
      return;
    }

    setBindingRef(true);
    try {
      await adminApi.bindReferrer(merchant.id, {
        referrer_id: targetId,
        coop_mode: coopMode,
        remark: refRemark.trim(),
      });
      setReferrerId('');
      setManualReferrerId('');
      setRefRemark('');
      setRefNotice('介绍人绑定成功');
      await onSaved();
    } catch (err) {
      setRefError(err instanceof Error ? err.message : '绑定介绍人失败');
    } finally {
      setBindingRef(false);
    }
  };

  return (
    <div className="space-y-6">
      <form onSubmit={handleSaveProfile} className="space-y-5">
        {error && <Alert tone="red">{error}</Alert>}
        {notice && <Alert tone="green">{notice}</Alert>}

        <Card className="p-4 space-y-4">
          <div className="flex items-center justify-between border-b border-slate-100 pb-2.5">
            <h4 className="text-xs font-semibold uppercase tracking-wider text-slate-500">
              基础资料与地区配置
            </h4>
            <span className="text-[11px] font-mono text-slate-400">
              创建 IP：{merchant.create_ip || '-'}
            </span>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3.5">
            <div>
              <Label required>商户 / 主体名称</Label>
              <Input
                required
                value={merchantName}
                onChange={(e) => setMerchantName(e.target.value)}
              />
            </div>

            <div>
              <Label>行业 / 业务类型</Label>
              <Input
                value={businessType}
                onChange={(e) => setBusinessType(e.target.value.toUpperCase())}
                placeholder="如 ECOM"
                className="font-mono"
              />
              <div className="flex flex-wrap gap-1 mt-1">
                {BUSINESS_TYPE_PRESETS.map((bt) => (
                  <button
                    key={bt}
                    type="button"
                    onClick={() => setBusinessType(bt)}
                    className={cn(
                      'px-1.5 py-0.5 rounded text-[10px] font-mono border cursor-pointer transition-colors',
                      businessType === bt
                        ? 'bg-slate-900 text-white border-slate-900'
                        : 'bg-slate-50 text-slate-600 border-slate-200 hover:bg-slate-100',
                    )}
                  >
                    {bt}
                  </button>
                ))}
              </div>
            </div>

            <div>
              <Label>风控等级 (0–99)</Label>
              <Input
                type="number"
                min={0}
                max={99}
                value={riskLevel}
                onChange={(e) => setRiskLevel(Number(e.target.value))}
                className="font-mono"
              />
            </div>

            <div>
              <Label>国家快捷模板</Label>
              <Select
                value={COUNTRY_PRESETS.some((p) => p.code === countryCode) ? countryCode : ''}
                onChange={(e) => handleSelectCountryPreset(e.target.value)}
              >
                <option value="">自定义</option>
                {COUNTRY_PRESETS.map((p) => (
                  <option key={p.code} value={p.code}>
                    {p.name}
                  </option>
                ))}
              </Select>
            </div>

            <div>
              <Label>国家代码 (ISO-2)</Label>
              <Input
                value={countryCode}
                onChange={(e) => setCountryCode(e.target.value.toUpperCase())}
                className="font-mono uppercase"
              />
            </div>

            <div>
              <Label>时区 (IANA)</Label>
              <Input
                value={timezone}
                onChange={(e) => setTimezone(e.target.value)}
                className="font-mono"
              />
            </div>

            <div>
              <Label>默认语言</Label>
              <Input
                value={locale}
                onChange={(e) => setLocale(e.target.value)}
                className="font-mono"
              />
            </div>

            <div>
              <Label>联系邮箱</Label>
              <Input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </div>

            <div>
              <Label>联系电话</Label>
              <div className="flex gap-2">
                <Input
                  value={phoneCode}
                  onChange={(e) => setPhoneCode(e.target.value)}
                  placeholder="+55"
                  className="w-20 font-mono shrink-0"
                />
                <Input
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  className="font-mono"
                />
              </div>
            </div>

            <div className="sm:col-span-3">
              <Label>运营备注</Label>
              <Textarea
                rows={2}
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                placeholder="备注说明"
              />
            </div>
          </div>
        </Card>

        <Card className="p-4 space-y-4">
          <h4 className="text-xs font-semibold uppercase tracking-wider text-slate-500">
            业务开关、币种与所属分组
          </h4>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
            {[
              {
                key: 'payin',
                label: '代收业务 (PayIn)',
                value: payinEnabled,
                toggle: () => setPayinEnabled((v) => !v),
              },
              {
                key: 'payout',
                label: '代付业务 (PayOut)',
                value: payoutEnabled,
                toggle: () => setPayoutEnabled((v) => !v),
              },
              {
                key: 'withdraw',
                label: '门户提现 (Withdraw)',
                value: withdrawEnabled,
                toggle: () => setWithdrawEnabled((v) => !v),
              },
            ].map((sw) => (
              <button
                key={sw.key}
                type="button"
                onClick={sw.toggle}
                className={cn(
                  'rounded-xl border px-3.5 py-2.5 flex items-center justify-between gap-2 transition-colors cursor-pointer',
                  sw.value
                    ? 'border-emerald-300 bg-emerald-50/70'
                    : 'border-slate-200 bg-slate-50/60',
                )}
              >
                <span className="text-xs font-semibold text-slate-900">{sw.label}</span>
                <Badge tone={sw.value ? 'green' : 'slate'} dot>
                  {sw.value ? '开启' : '关闭'}
                </Badge>
              </button>
            ))}
          </div>

          <div>
            <div className="flex items-center justify-between mb-1.5">
              <Label className="mb-0">开通币种（已选 {selectedCurrencies.length} 项）</Label>
              <div className="flex items-center gap-1.5">
                <Input
                  placeholder="补充如 ARS"
                  value={customCurrency}
                  onChange={(e) => setCustomCurrency(e.target.value.toUpperCase())}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      handleAddCustomCurrency();
                    }
                  }}
                  className="h-7 w-24 text-xs font-mono uppercase"
                />
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={handleAddCustomCurrency}
                  className="h-7 px-2 text-xs"
                >
                  <Plus className="h-3 w-3" />
                  添加
                </Button>
              </div>
            </div>
            <div className="flex flex-wrap gap-1.5 rounded-xl border border-slate-200 bg-slate-50/70 p-2.5">
              {allCurrencyChoices.map((code) => {
                const active = selectedCurrencies.includes(code);
                return (
                  <button
                    key={code}
                    type="button"
                    onClick={() => toggleCurrency(code)}
                    className={cn(
                      'px-2.5 py-1 rounded-lg text-xs font-mono font-medium border transition-colors cursor-pointer',
                      active
                        ? 'bg-sky-600 text-white border-sky-600'
                        : 'bg-white text-slate-700 border-slate-200 hover:border-slate-300',
                    )}
                  >
                    {code}
                  </button>
                );
              })}
            </div>
          </div>

          <div>
            <Label>所属商户组（已选 {selectedGroupIds.length} 项）</Label>
            {availableGroups.length === 0 ? (
              <div className="text-xs text-slate-400">暂无可用商户分组</div>
            ) : (
              <div className="flex flex-wrap gap-1.5 rounded-xl border border-slate-200 bg-slate-50/70 p-2.5">
                {availableGroups.map((g) => {
                  const active = selectedGroupIds.includes(g.id);
                  return (
                    <button
                      key={g.id}
                      type="button"
                      onClick={() => toggleGroup(g.id)}
                      className={cn(
                        'inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-xs border transition-colors cursor-pointer',
                        active
                          ? 'bg-indigo-600 text-white border-indigo-600'
                          : 'bg-white text-slate-700 border-slate-200 hover:border-slate-300',
                      )}
                    >
                      <span className="font-mono opacity-80">{g.code}</span>
                      <span>{g.name}</span>
                      {g.disabled && <span className="text-[10px] opacity-75">(停用)</span>}
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          <div className="flex justify-end pt-1">
            <Button type="submit" size="sm" disabled={saving}>
              <Save className="h-3.5 w-3.5" />
              {saving ? '保存中...' : '保存档案与分组'}
            </Button>
          </div>
        </Card>
      </form>

      {/* 介绍人绑定关系 */}
      <Card className="p-4 space-y-4">
        <div className="flex items-center justify-between border-b border-slate-100 pb-2.5">
          <div className="flex items-center gap-2">
            <UserCheck className="h-4 w-4 text-amber-600" />
            <h4 className="text-xs font-semibold uppercase tracking-wider text-slate-500">
              介绍人返佣绑定 ({boundReferrers.length})
            </h4>
          </div>
        </div>

        {refError && <Alert tone="red">{refError}</Alert>}
        {refNotice && <Alert tone="green">{refNotice}</Alert>}

        {boundReferrers.length === 0 ? (
          <div className="rounded-lg border border-dashed border-slate-200 px-3 py-3 text-xs text-slate-400">
            暂未绑定生效中的介绍人
          </div>
        ) : (
          <div className="space-y-2">
            {boundReferrers.map((rb) => {
              const info = referrerLookup.get(rb.referrer_id);
              const modeLabel = COOP_MODE_META[rb.coop_mode ?? 2] ?? `模式 ${rb.coop_mode ?? 2}`;
              return (
                <div
                  key={rb.id}
                  className="rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone="amber">#{rb.referrer_id}</Badge>
                    <span className="font-medium text-slate-900">
                      {info ? `${info.merchant_no} · ${info.merchant_name}` : `介绍人 ID #${rb.referrer_id}`}
                    </span>
                    <Badge tone="indigo">{modeLabel}</Badge>
                  </div>
                  <div className="flex items-center gap-2 text-[11px] font-mono text-slate-500">
                    {rb.effective_at && <span>生效：{formatDateTime(rb.effective_at)}</span>}
                    <Badge tone={(rb.status ?? 1) === 1 ? 'green' : 'slate'} dot>
                      {(rb.status ?? 1) === 1 ? '生效中' : `状态 ${rb.status}`}
                    </Badge>
                  </div>
                </div>
              );
            })}
          </div>
        )}

        <form onSubmit={handleBindReferrer} className="grid grid-cols-1 sm:grid-cols-4 gap-2.5 pt-1 items-end">
          <div className="sm:col-span-2">
            <Label>新增绑定介绍人</Label>
            {availableReferrers.length > 0 ? (
              <Select value={referrerId} onChange={(e) => setReferrerId(e.target.value)} className="h-8 text-xs">
                <option value="">选择介绍人主体...</option>
                {availableReferrers.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.merchant_no} · {r.merchant_name}
                  </option>
                ))}
              </Select>
            ) : (
              <Input
                type="number"
                min={1}
                placeholder="输入介绍人商户 ID"
                value={manualReferrerId}
                onChange={(e) => setManualReferrerId(e.target.value)}
                className="h-8 text-xs font-mono"
              />
            )}
          </div>
          <div>
            <Label>返佣合作模式</Label>
            <Select
              value={coopMode}
              onChange={(e) => setCoopMode(Number(e.target.value))}
              className="h-8 text-xs"
            >
              <option value={1}>底价差价</option>
              <option value={2}>交易额抽佣</option>
            </Select>
          </div>
          <div>
            <Button type="submit" variant="secondary" size="sm" disabled={bindingRef} className="w-full">
              <Link2 className="h-3.5 w-3.5" />
              {bindingRef ? '绑定中...' : '绑定介绍人'}
            </Button>
          </div>
          <div className="sm:col-span-4">
            <Input
              placeholder="绑定备注（可选）"
              value={refRemark}
              onChange={(e) => setRefRemark(e.target.value)}
              className="h-8 text-xs"
            />
          </div>
        </form>
      </Card>
    </div>
  );
}
