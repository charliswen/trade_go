import { useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeft, CheckCircle2, KeyRound, Plus, Save, Trash2 } from 'lucide-react';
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

  // 分组 API 配置表单值与已保存敏感键集合
  const [configValues, setConfigValues] = useState<Record<string, string>>({});
  const [configuredSecrets, setConfiguredSecrets] = useState<Set<string>>(new Set());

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
    <form onSubmit={handleSave} className="space-y-6 pb-12">
      {/* 顶栏 */}
      <div className="flex items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <Button type="button" variant="ghost" size="sm" onClick={() => navigate('/channels')}>
            <ArrowLeft className="h-4 w-4" />
            返回
          </Button>
          <div>
            <h1 className="text-xl font-semibold text-slate-900">
              {paramAccountCode ? `编辑上游商户：${paramAccountCode}` : '一页式新建上游商户'}
            </h1>
            <p className="text-xs text-slate-500 mt-0.5">
              填一次商户 API 凭据 → 勾选开放的代收/代付方式 → 内联配置限额与默认成本，一键原子保存
            </p>
          </div>
        </div>
        <Button type="submit" disabled={saving || loading}>
          <Save className="h-4 w-4" />
          {saving ? '保存中...' : '保存全部配置'}
        </Button>
      </div>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && (
        <Alert tone="green">
          <span className="inline-flex items-center gap-1.5">
            <CheckCircle2 className="h-4 w-4" />
            {notice}
          </span>
        </Alert>
      )}

      {/* 第 1 步：商户基本信息与限额 */}
      <Card className="p-5 space-y-4">
        <div className="flex items-center justify-between border-b border-slate-100 pb-3">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">1. 商户基础信息与总限额</h2>
            <p className="text-xs text-slate-500 mt-0.5">对应你在上游（如 PayPlus）的单个商户账号 / MID</p>
          </div>
          {setup?.adapter && (
            <Badge tone="indigo">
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
            <Input placeholder="可选" value={mid} onChange={(e) => setMid(e.target.value)} />
          </div>
          <div>
            <Label>日累计限额（0 不限）</Label>
            <Input value={dailyLimit} onChange={(e) => setDailyLimit(e.target.value)} />
          </div>
          <div>
            <Label>月累计限额（0 不限）</Label>
            <Input value={monthlyLimit} onChange={(e) => setMonthlyLimit(e.target.value)} />
          </div>
          <div>
            <Label>限额统计币种</Label>
            <Input value={limitCurrency} onChange={(e) => setLimitCurrency(e.target.value.toUpperCase())} />
          </div>
          <div>
            <Label>默认路由权重</Label>
            <Input type="number" value={weight} onChange={(e) => setWeight(Number(e.target.value))} />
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
      <Card className="p-5 space-y-4">
        <div className="flex items-center justify-between border-b border-slate-100 pb-3">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">2. 选择开放的代收 / 代付方式（限额 & 成本）</h2>
            <p className="text-xs text-slate-500 mt-0.5">
              点击下方芯片即可添加开放方式，可为同一方式按不同币种/限额档位添加多行
            </p>
          </div>
          <label className="inline-flex items-center gap-2 text-xs text-slate-600 cursor-pointer">
            <input
              type="checkbox"
              checked={disableUnlisted}
              onChange={(e) => setDisableUnlisted(e.target.checked)}
              className="rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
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
                    className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-medium text-slate-700 hover:border-indigo-300 hover:bg-indigo-50 hover:text-indigo-700 transition-colors cursor-pointer"
                  >
                    <Plus className="h-3 w-3" />
                    {w.name}
                    <span className="text-[11px] text-slate-400">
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
          <div className="rounded-lg border border-dashed border-slate-200 py-8 text-center text-xs text-slate-400">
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
                  className="rounded-lg border border-slate-200 bg-slate-50/50 p-3.5 space-y-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <Badge tone={row.biz_type === 1 ? 'indigo' : 'green'}>
                        {row.biz_type === 1 ? '代收' : '代付'}
                      </Badge>
                      <span className="text-sm font-semibold text-slate-900">{row.method_code}</span>
                      {row.product_code && (
                        <span className="text-xs font-mono text-slate-400">{row.product_code}</span>
                      )}
                    </div>
                    <Button type="button" variant="ghost" size="sm" onClick={() => removeRow(row._uid)}>
                      <Trash2 className="h-3.5 w-3.5 text-rose-500" />
                    </Button>
                  </div>

                  <div className="grid grid-cols-2 md:grid-cols-6 gap-2.5">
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
                        />
                      )}
                    </div>
                    <div>
                      <Label>单笔最小金额</Label>
                      <Input
                        value={row.min_amount || ''}
                        placeholder="1.00"
                        onChange={(e) => updateRow(row._uid, { min_amount: e.target.value })}
                      />
                    </div>
                    <div>
                      <Label>单笔最大金额</Label>
                      <Input
                        value={row.max_amount || ''}
                        placeholder="0=不限"
                        onChange={(e) => updateRow(row._uid, { max_amount: e.target.value })}
                      />
                    </div>
                    <div>
                      <Label>费率（小数，如 0.028）</Label>
                      <Input
                        value={row.cost_rate || ''}
                        placeholder="0.028"
                        onChange={(e) => updateRow(row._uid, { cost_rate: e.target.value })}
                      />
                    </div>
                    <div>
                      <Label>单笔固定成本</Label>
                      <Input
                        value={row.cost_fixed_fee || ''}
                        placeholder="0.30"
                        onChange={(e) => updateRow(row._uid, { cost_fixed_fee: e.target.value })}
                      />
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>

      {/* 第 3 步：商户 API 凭据（按分组动态高亮必填） */}
      <Card className="p-5 space-y-5">
        <div className="border-b border-slate-100 pb-3">
          <h2 className="text-sm font-semibold text-slate-900 flex items-center gap-1.5">
            <KeyRound className="h-4 w-4 text-indigo-600" />
            3. 商户 API 凭据与密钥
          </h2>
          <p className="text-xs text-slate-500 mt-0.5">
            敏感字段提交后经后端 AES-256-GCM 加密存储，编辑态留空将自动保留历史密钥
          </p>
        </div>

        {groupedSchema.length === 0 ? (
          <div className="text-xs text-slate-400">当前适配器无需填写额外 API 密钥（如内置沙盒通道）</div>
        ) : (
          <div className="space-y-5">
            {groupedSchema.map(([groupKey, fields]) => {
              const info = GROUP_LABELS[groupKey] || { title: groupKey, hint: '' };
              const isActive =
                groupKey === 'common' ||
                (groupKey === 'payin' && activeBiz.payin) ||
                (groupKey === 'payout' && activeBiz.payout);

              return (
                <div
                  key={groupKey}
                  className={`rounded-xl border p-4 space-y-3 transition-colors ${
                    isActive ? 'border-indigo-200/80 bg-indigo-50/20' : 'border-slate-200 bg-slate-50/40 opacity-75'
                  }`}
                >
                  <div className="flex items-center justify-between">
                    <div>
                      <div className="text-sm font-medium text-slate-900">{info.title}</div>
                      <div className="text-xs text-slate-500">{info.hint}</div>
                    </div>
                    <Badge tone={isActive ? 'indigo' : 'slate'}>
                      {isActive ? '已激活（按规则校验必填）' : '未勾选此业务（可选）'}
                    </Badge>
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    {fields.map((f) => {
                      const saved = configuredSecrets.has(f.key);
                      const isReq = Boolean(f.required && isActive && !saved);
                      return (
                        <div key={f.key} className={f.field_type === 'textarea' ? 'md:col-span-2' : ''}>
                          <div className="flex items-center justify-between mb-1">
                            <Label required={isReq} className="mb-0">
                              {f.name} <span className="font-mono text-[11px] text-slate-400">({f.key})</span>
                            </Label>
                            {f.secret && saved && <Badge tone="green">已加密保存（留空不改）</Badge>}
                          </div>
                          {f.field_type === 'textarea' ? (
                            <Textarea
                              rows={3}
                              required={isReq}
                              placeholder={saved ? '已配置，留空保持不变；输入新值将覆盖' : f.description}
                              value={configValues[f.key] ?? ''}
                              onChange={(e) => setConfigValues({ ...configValues, [f.key]: e.target.value })}
                            />
                          ) : (
                            <Input
                              type={f.secret ? 'password' : 'text'}
                              required={isReq}
                              placeholder={saved ? '已配置，留空保持不变' : f.description}
                              value={configValues[f.key] ?? ''}
                              onChange={(e) => setConfigValues({ ...configValues, [f.key]: e.target.value })}
                            />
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
