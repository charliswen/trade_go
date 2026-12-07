import { useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeft, CheckCircle2, Eye, EyeOff, KeyRound, Plus, Save, ShieldCheck, Trash2 } from 'lucide-react';
import { trimDecimal } from '@trade/shared';
import {
  adminApi,
  type AccountSetupProductItem,
  type ChannelAccountSetupResp,
  type ChannelInfo,
  type ConfigFieldSpec,
  type TradeWaySpec,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, Select, Textarea } from '@/components/ui';
import { cn } from '@/lib/cn';

interface EditableProductRow extends AccountSetupProductItem {
  _uid: string;
}

const GROUP_LABELS: Record<string, { title: string; hint: string }> = {
  common: { title: '通用 API 配置', hint: '适用于当前上游商户的全部业务' },
  payin: { title: '代收 API 配置（Payin）', hint: '仅当下方勾选了至少一项代收方式时强制必填' },
  payout: { title: '代付 API 配置（Payout）', hint: '仅当下方勾选了至少一项代付方式时强制必填' },
};

function makeUid() {
  return `${Date.now()}_${Math.random().toString(36).slice(2, 7)}`;
}

export function ChannelAccountSetupPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const navigate = useNavigate();

  const paramAccountCode = searchParams.get('account_code') || '';
  const paramChannelCode = searchParams.get('channel_code') || '';

  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [setup, setSetup] = useState<ChannelAccountSetupResp | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 商户账户基础表单
  const [accountCode, setAccountCode] = useState('');
  const [channelCode, setChannelCode] = useState(paramChannelCode);
  const [accountName, setAccountName] = useState('');
  const [mid, setMid] = useState('');
  const [dailyLimit, setDailyLimit] = useState('0');
  const [monthlyLimit, setMonthlyLimit] = useState('0');
  const [limitCurrency, setLimitCurrency] = useState('USD');
  const [weight, setWeight] = useState(100);
  const [status, setStatus] = useState(1);
  const [remark, setRemark] = useState('');
  const [disableUnlisted, setDisableUnlisted] = useState(true);

  // 分组 API 配置表单值、已保存敏感键集合与明文预览开关
  const [configValues, setConfigValues] = useState<Record<string, string>>({});
  const [configuredSecrets, setConfiguredSecrets] = useState<Set<string>>(new Set());
  const [revealedSecrets, setRevealedSecrets] = useState<Set<string>>(new Set());

  // 已勾选开放的代收/代付方式列表
  const [rows, setRows] = useState<EditableProductRow[]>([]);

  useEffect(() => {
    adminApi
      .listChannels({ page: 1, page_size: 100 })
      .then((res) => {
        const list = res.items ?? [];
        setChannels(list);
        if (!paramAccountCode && !paramChannelCode && list.length > 0) {
          setChannelCode(list[0].channel_code);
        }
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载通道列表失败'));
  }, []);

  useEffect(() => {
    if (!paramAccountCode && !channelCode) return;
    setLoading(true);
    setError('');
    setNotice('');

    adminApi
      .getChannelAccountSetup(paramAccountCode ? { account_code: paramAccountCode } : { channel_code: channelCode })
      .then((res) => {
        setSetup(res);
        setConfiguredSecrets(new Set(res.configured_secret_keys ?? []));
        if (res.channel?.channel_code) {
          setChannelCode(res.channel.channel_code);
        }

        if (res.account) {
          setAccountCode(res.account.account_code);
          setAccountName(res.account.account_name);
          setMid(res.account.mid || '');
          setDailyLimit(trimDecimal(res.account.daily_limit) || '0');
          setMonthlyLimit(trimDecimal(res.account.monthly_limit) || '0');
          setLimitCurrency(res.account.limit_currency || 'USD');
          setWeight(res.account.weight || 100);
          setStatus(res.account.status || 1);
          setRemark(res.account.remark || '');

          const nextCfg: Record<string, string> = {};
          if (res.account.extra_config_json) {
            try {
              const parsed = JSON.parse(res.account.extra_config_json) as Record<string, unknown>;
              for (const [k, v] of Object.entries(parsed)) {
                if (v !== null && v !== undefined) nextCfg[k] = String(v);
              }
            } catch {
              // ignore invalid extra json
            }
          }
          setConfigValues(nextCfg);
        } else {
          setAccountCode('');
          setAccountName('');
          setMid('');
          setDailyLimit('0');
          setMonthlyLimit('0');
          setLimitCurrency('USD');
          setWeight(100);
          setStatus(1);
          setRemark('');
          setConfigValues({});
        }

        setRows(
          (res.products ?? []).map((p) => ({
            ...p,
            min_amount: trimDecimal(p.min_amount),
            max_amount: trimDecimal(p.max_amount),
            cost_rate: trimDecimal(p.cost_rate),
            cost_fixed_fee: trimDecimal(p.cost_fixed_fee),
            _uid: makeUid(),
          })),
        );
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载一页配置失败'))
      .finally(() => setLoading(false));
  }, [paramAccountCode, channelCode]);

  const activeBiz = useMemo(() => {
    let payin = false;
    let payout = false;
    for (const r of rows) {
      if ((r.status ?? 1) === 3) continue;
      if (r.biz_type === 1) payin = true;
      if (r.biz_type === 2) payout = true;
    }
    return { payin, payout };
  }, [rows]);

  const groupedSchema = useMemo(() => {
    const groups: Record<string, ConfigFieldSpec[]> = { common: [], payin: [], payout: [] };
    for (const field of setup?.adapter?.config_schema ?? []) {
      const g = field.group || 'common';
      if (!groups[g]) groups[g] = [];
      groups[g].push(field);
    }
    return Object.entries(groups).filter(([, list]) => list.length > 0);
  }, [setup]);

  const tradeWays = setup?.adapter?.trade_ways ?? [];

  const addTradeWayRow = (way: TradeWaySpec) => {
    const defaultCcy = (way.supported_currencies ?? []).find((c) => c !== '*') || 'USD';
    const defaultCountry = (way.supported_countries ?? []).find((c) => c !== '*') || '';
    setRows((prev) => [
      ...prev,
      {
        _uid: makeUid(),
        biz_type: way.biz_type,
        method_code: way.method_code,
        product_name: way.display_name || way.name,
        country_code: defaultCountry,
        currency: defaultCcy,
        min_amount: '1',
        max_amount: '5000',
        settle_days: way.biz_type === 1 ? 1 : 0,
        priority: 100,
        status: 1,
        support_refund: way.biz_type === 1 && !!setup?.adapter?.capabilities?.supports_refund,
        cost_calc_mode: 3,
        cost_rate: '',
        cost_fixed_fee: '',
      },
    ]);
  };

  const updateRow = (uid: string, patch: Partial<EditableProductRow>) => {
    setRows((prev) => prev.map((r) => (r._uid === uid ? { ...r, ...patch } : r)));
  };

  const removeRow = (uid: string) => {
    setRows((prev) => prev.filter((r) => r._uid !== uid));
  };

  const toggleReveal = (key: string) => {
    setRevealedSecrets((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError('');
    setNotice('');
    try {
      const cleanConfig: Record<string, string> = {};
      for (const [k, v] of Object.entries(configValues)) {
        if (v.trim() !== '') cleanConfig[k] = v.trim();
      }
      const res = await adminApi.saveChannelAccountSetup({
        account_code: accountCode.trim(),
        channel_code: channelCode.trim(),
        account_name: accountName.trim(),
        mid: mid.trim(),
        config: cleanConfig,
        daily_limit: dailyLimit.trim() || '0',
        monthly_limit: monthlyLimit.trim() || '0',
        limit_currency: limitCurrency.trim() || 'USD',
        weight: Number(weight) || 100,
        status: Number(status) || 1,
        remark: remark.trim(),
        disable_unlisted_products: disableUnlisted,
        products: rows.map(({ _uid: _, ...rest }) => rest),
      });

      setConfiguredSecrets(new Set(res.configured_secret_keys ?? []));
      setNotice(
        `保存成功：已同步 ${res.products?.length ?? 0} 个开放方式` +
          (res.disabled_product_count ? `，已软停用 ${res.disabled_product_count} 个取消勾选方式` : '') +
          '，全集群缓存已热更新。',
      );
      if (!paramAccountCode && res.account?.account_code) {
        setSearchParams({ account_code: res.account.account_code });
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={handleSave} className="space-y-6 pt-2 pb-12">
      {/* 吸顶浅色顶栏 */}
      <div className="sticky top-14 z-10 -mx-5 sm:-mx-8 lg:-mx-10 px-5 sm:px-8 lg:px-10 py-3.5 border-b border-slate-200 bg-[#F7F9FC]/95 backdrop-blur-md flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3 min-w-0">
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels')}>
            <ArrowLeft className="h-3.5 w-3.5" />
            返回
          </Button>
          <div className="min-w-0">
            <h1 className="text-base sm:text-lg font-semibold text-slate-900 truncate">
              {paramAccountCode ? `编辑上游商户：${paramAccountCode}` : '一页式新建上游商户'}
            </h1>
            <p className="text-xs text-slate-500 truncate mt-0.5">
              填一次商户 API 凭据 → 勾选开放的代收/代付方式 → 内联配置限额与默认成本，一键原子保存
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2.5 shrink-0">
          <div className="hidden xl:flex items-center gap-1.5 rounded-full border border-slate-200 bg-white px-3 py-1 text-xs text-slate-500">
            <a href="#setup-step-1" className="hover:text-slate-900 transition-colors">1. 基础信息</a>
            <span>·</span>
            <a href="#setup-step-2" className="hover:text-slate-900 transition-colors">2. 开放方式 ({rows.length})</a>
            <span>·</span>
            <a href="#setup-step-3" className="hover:text-slate-900 transition-colors">3. 加密密钥舱</a>
          </div>
          <Button type="submit" disabled={saving || loading}>
            <Save className="h-4 w-4" />
            {saving ? '保存中...' : '保存全部配置'}
          </Button>
        </div>
      </div>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && (
        <Alert tone="green">
          <span className="inline-flex items-center gap-1.5">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            {notice}
          </span>
        </Alert>
      )}

      {/* 第 1 步：商户基本信息与限额 */}
      <Card id="setup-step-1" className="p-5 sm:p-6 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-3.5">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">1. 商户基础信息与总限额</h2>
            <p className="text-xs text-slate-500 mt-0.5">对应你在上游（如 PayPlus）的单个商户账号 / MID</p>
          </div>
          {setup?.adapter && (
            <Badge tone="cyan" dot>
              适配器: {setup.adapter.name} ({setup.adapter.code})
            </Badge>
          )}
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <Label required>所属上游通道</Label>
            <Select
              value={channelCode}
              disabled={!!paramAccountCode}
              onChange={(e) => setChannelCode(e.target.value)}
            >
              {channels.map((c) => (
                <option key={c.channel_code} value={c.channel_code}>
                  {c.channel_name} ({c.channel_code})
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label required>商户账号编码（account_code）</Label>
            <Input
              required
              disabled={!!paramAccountCode}
              placeholder="如 PAYPLUS_US_MID01"
              value={accountCode}
              onChange={(e) => setAccountCode(e.target.value)}
              className="font-mono"
            />
          </div>
          <div>
            <Label required>商户展示名称</Label>
            <Input
              required
              placeholder="如 PayPlus 美区主力户"
              value={accountName}
              onChange={(e) => setAccountName(e.target.value)}
            />
          </div>
          <div>
            <Label>上游 MID / 商户号</Label>
            <Input placeholder="可选" value={mid} onChange={(e) => setMid(e.target.value)} className="font-mono" />
          </div>
          <div>
            <Label>日累计限额（0 不限）</Label>
            <Input value={dailyLimit} onChange={(e) => setDailyLimit(e.target.value)} className="font-mono tabular-nums" />
          </div>
          <div>
            <Label>月累计限额（0 不限）</Label>
            <Input value={monthlyLimit} onChange={(e) => setMonthlyLimit(e.target.value)} className="font-mono tabular-nums" />
          </div>
          <div>
            <Label>限额统计币种</Label>
            <Input
              value={limitCurrency}
              onChange={(e) => setLimitCurrency(e.target.value.toUpperCase())}
              className="font-mono"
            />
          </div>
          <div>
            <Label>默认路由权重</Label>
            <Input
              type="number"
              value={weight}
              onChange={(e) => setWeight(Number(e.target.value))}
              className="font-mono tabular-nums"
            />
          </div>
          <div>
            <Label>状态</Label>
            <Select value={status} onChange={(e) => setStatus(Number(e.target.value))}>
              <option value={1}>启用</option>
              <option value={2}>熔断降级</option>
              <option value={3}>禁用</option>
            </Select>
          </div>
        </div>
      </Card>

      {/* 第 2 步：选择开放的代收 / 代付方式 + 单笔限额与默认成本 */}
      <Card id="setup-step-2" className="p-5 sm:p-6 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-3.5">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">2. 选择开放的代收 / 代付方式（限额 &amp; 成本）</h2>
            <p className="text-xs text-slate-500 mt-0.5">
              点击下方芯片即可添加开放方式，可为同一方式按不同币种/限额档位添加多行
            </p>
          </div>
          <label className="inline-flex items-center gap-2 text-xs text-slate-600 cursor-pointer">
            <input
              type="checkbox"
              checked={disableUnlisted}
              onChange={(e) => setDisableUnlisted(e.target.checked)}
              className="rounded border-slate-300 bg-white accent-slate-900"
            />
            保存时自动停用未列出的历史方式
          </label>
        </div>

        {/* 快速勾选添加芯片 */}
        <div className="space-y-2.5">
          {[1, 2].map((biz) => {
            const list = tradeWays.filter((w) => w.biz_type === biz);
            if (list.length === 0) return null;
            return (
              <div key={biz} className="flex flex-wrap items-center gap-2">
                <span className="text-xs font-medium text-slate-500 w-16 shrink-0">
                  {biz === 1 ? '代收方式' : '代付方式'}
                </span>
                {list.map((w) => (
                  <button
                    key={`${w.biz_type}_${w.method_code}`}
                    type="button"
                    onClick={() => addTradeWayRow(w)}
                    className={cn(
                      'inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer',
                      biz === 1
                        ? 'border-sky-200 bg-sky-50 text-sky-800 hover:bg-sky-100 hover:border-sky-300'
                        : 'border-emerald-200 bg-emerald-50 text-emerald-800 hover:bg-emerald-100 hover:border-emerald-300',
                    )}
                  >
                    <Plus className="h-3 w-3" />
                    <span>{w.name}</span>
                    <span className="text-[11px] opacity-75 font-mono">
                      ({(w.supported_currencies ?? []).join('/')})
                    </span>
                  </button>
                ))}
              </div>
            );
          })}
        </div>

        {/* 已添加方式明细表 */}
        {rows.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-300 bg-slate-50 py-8 text-center text-xs text-slate-500">
            尚未选择开放任何代收/代付方式，请点击上方芯片添加
          </div>
        ) : (
          <div className="space-y-3">
            {rows.map((row) => {
              const wayMeta = tradeWays.find(
                (w) => w.biz_type === row.biz_type && w.method_code === row.method_code,
              );
              const ccyOpts = wayMeta?.supported_currencies?.filter((c) => c !== '*') ?? [];
              const countryOpts = wayMeta?.supported_countries?.filter((c) => c !== '*') ?? [];

              return (
                <div
                  key={row._uid}
                  className="rounded-xl border border-slate-200 bg-slate-50/70 p-4 space-y-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={row.biz_type === 1 ? 'cyan' : 'green'} dot>
                        {row.biz_type === 1 ? '代收 PayIn' : '代付 PayOut'}
                      </Badge>
                      <span className="text-sm font-semibold font-mono text-slate-900">{row.method_code}</span>
                      {row.product_code && (
                        <span className="text-xs font-mono text-slate-500">{row.product_code}</span>
                      )}
                    </div>
                    <Button type="button" variant="ghost" size="sm" onClick={() => removeRow(row._uid)}>
                      <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                    </Button>
                  </div>

                  <div className="grid grid-cols-2 md:grid-cols-6 gap-3">
                    <div>
                      <Label required>币种</Label>
                      {ccyOpts.length > 0 ? (
                        <Select
                          value={row.currency}
                          onChange={(e) => updateRow(row._uid, { currency: e.target.value })}
                        >
                          {ccyOpts.map((c) => (
                            <option key={c} value={c}>
                              {c}
                            </option>
                          ))}
                        </Select>
                      ) : (
                        <Input
                          value={row.currency}
                          onChange={(e) => updateRow(row._uid, { currency: e.target.value.toUpperCase() })}
                          className="font-mono"
                        />
                      )}
                    </div>
                    <div>
                      <Label>国家（空=不限）</Label>
                      {countryOpts.length > 0 ? (
                        <Select
                          value={row.country_code || ''}
                          onChange={(e) => updateRow(row._uid, { country_code: e.target.value })}
                        >
                          <option value="">不限</option>
                          {countryOpts.map((c) => (
                            <option key={c} value={c}>
                              {c}
                            </option>
                          ))}
                        </Select>
                      ) : (
                        <Input
                          placeholder="如 US"
                          value={row.country_code || ''}
                          onChange={(e) => updateRow(row._uid, { country_code: e.target.value.toUpperCase() })}
                          className="font-mono"
                        />
                      )}
                    </div>
                    <div>
                      <Label>单笔最小金额</Label>
                      <Input
                        value={row.min_amount || ''}
                        placeholder="1.00"
                        onChange={(e) => updateRow(row._uid, { min_amount: e.target.value })}
                        className="font-mono tabular-nums"
                      />
                    </div>
                    <div>
                      <Label>单笔最大金额</Label>
                      <Input
                        value={row.max_amount || ''}
                        placeholder="0=不限"
                        onChange={(e) => updateRow(row._uid, { max_amount: e.target.value })}
                        className="font-mono tabular-nums"
                      />
                    </div>
                    <div>
                      <Label>费率（小数，如 0.028）</Label>
                      <Input
                        value={row.cost_rate || ''}
                        placeholder="0.028"
                        onChange={(e) => updateRow(row._uid, { cost_rate: e.target.value })}
                        className="font-mono tabular-nums"
                      />
                    </div>
                    <div>
                      <Label>单笔固定成本</Label>
                      <Input
                        value={row.cost_fixed_fee || ''}
                        placeholder="0.30"
                        onChange={(e) => updateRow(row._uid, { cost_fixed_fee: e.target.value })}
                        className="font-mono tabular-nums"
                      />
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>

      {/* 第 3 步：商户加密 API 密钥舱（按分组动态高亮必填） */}
      <Card id="setup-step-3" className="p-5 sm:p-6 space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-3.5">
          <div>
            <h2 className="text-sm font-semibold text-slate-900 flex items-center gap-2">
              <KeyRound className="h-4 w-4 text-sky-600" />
              3. 商户加密 API 密钥舱
            </h2>
            <p className="text-xs text-slate-500 mt-0.5">
              敏感字段提交后经后端 AES-256-GCM 加密存储，编辑态留空将自动保留历史密钥
            </p>
          </div>
          <Badge tone="green" dot>
            <ShieldCheck className="h-3 w-3" />
            AES-256-GCM Vault
          </Badge>
        </div>

        {groupedSchema.length === 0 ? (
          <div className="text-xs text-slate-500">当前适配器无需填写额外 API 密钥（如内置沙盒通道）</div>
        ) : (
          <div className="space-y-4">
            {groupedSchema.map(([groupKey, fields]) => {
              const info = GROUP_LABELS[groupKey] || { title: groupKey, hint: '' };
              const isActive =
                groupKey === 'common' ||
                (groupKey === 'payin' && activeBiz.payin) ||
                (groupKey === 'payout' && activeBiz.payout);

              return (
                <div
                  key={groupKey}
                  className={cn(
                    'rounded-xl border p-4 sm:p-5 space-y-4 transition-colors',
                    isActive
                      ? 'border-sky-200 bg-sky-50/40'
                      : 'border-slate-200 bg-slate-50/60 opacity-75',
                  )}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <div className="text-sm font-semibold text-slate-900">{info.title}</div>
                      <div className="text-xs text-slate-500 mt-0.5">{info.hint}</div>
                    </div>
                    <Badge tone={isActive ? 'cyan' : 'slate'} dot>
                      {isActive ? '已激活（按规则校验必填）' : '未勾选此业务（可选）'}
                    </Badge>
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    {fields.map((f) => {
                      const saved = configuredSecrets.has(f.key);
                      const isReq = Boolean(f.required && isActive && !saved);
                      const revealed = revealedSecrets.has(f.key);

                      return (
                        <div key={f.key} className={f.field_type === 'textarea' ? 'md:col-span-2' : ''}>
                          <div className="flex flex-wrap items-center justify-between gap-2 mb-1.5">
                            <Label required={isReq} className="mb-0">
                              {f.name}{' '}
                              <span className="font-mono text-[11px] text-slate-500">({f.key})</span>
                            </Label>
                            {f.secret && saved && (
                              <Badge tone="green" dot>
                                已加密保存（留空不改）
                              </Badge>
                            )}
                          </div>
                          {f.field_type === 'textarea' ? (
                            <Textarea
                              rows={3}
                              required={isReq}
                              placeholder={saved ? '已配置，留空保持不变；输入新值将覆盖' : f.description}
                              value={configValues[f.key] ?? ''}
                              onChange={(e) => setConfigValues({ ...configValues, [f.key]: e.target.value })}
                              className="font-mono text-xs"
                            />
                          ) : (
                            <div className="relative">
                              <Input
                                type={f.secret && !revealed ? 'password' : 'text'}
                                required={isReq}
                                placeholder={saved ? '已配置，留空保持不变' : f.description}
                                value={configValues[f.key] ?? ''}
                                onChange={(e) => setConfigValues({ ...configValues, [f.key]: e.target.value })}
                                className={cn('font-mono', f.secret && 'pr-9')}
                              />
                              {f.secret && (
                                <button
                                  type="button"
                                  onClick={() => toggleReveal(f.key)}
                                  aria-label={revealed ? '隐藏密钥' : '显示密钥'}
                                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-700 cursor-pointer"
                                >
                                  {revealed ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                                </button>
                              )}
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>
    </form>
  );
}
