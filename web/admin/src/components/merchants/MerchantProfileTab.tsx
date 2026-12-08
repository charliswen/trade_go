import { useEffect, useState } from 'react';
import { Plus, Save } from 'lucide-react';
import {
  adminApi,
  type GetMerchantResp,
  type MerchantGroupInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  Input,
  Label,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  BUSINESS_TYPE_PRESETS,
  COUNTRY_PRESETS,
} from './constants';

export function MerchantProfileTab({
  detail,
  groups,
  currencies,
  onSaved,
}: {
  detail: GetMerchantResp;
  groups: MerchantGroupInfo[];
  currencies: string[];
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
              <Label>国家 / 地区 (ISO-2)</Label>
              <CountrySelect
                value={countryCode}
                emptyLabel="请选择国家 / 地区"
                onChange={handleSelectCountryPreset}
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
    </div>
  );
}
