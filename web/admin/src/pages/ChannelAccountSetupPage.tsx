import { useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeft, CheckCircle2, Eye, EyeOff, KeyRound, Pencil, Plus, Save, ShieldCheck, Trash2 } from 'lucide-react';
import { trimDecimal } from '@trade/shared';
import {
  adminApi,
  type AccountSetupProductItem,
  type AdapterMetadata,
  type ChannelAccountSetupResp,
  type ChannelInfo,
  type ConfigFieldSpec,
  type CurrencyInfo,
  type TradeWaySpec,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  CurrencyMultiSelect,
  type CurrencyOption,
  Input,
  Label,
  Modal,
  Select,
  Textarea,
} from '@/components/ui';
import { FALLBACK_CURRENCIES } from '@/components/merchants/constants';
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
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [setup, setSetup] = useState<ChannelAccountSetupResp | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 快速新建 / 编辑上游通道弹窗
  const [quickChannelOpen, setQuickChannelOpen] = useState(false);
  const [quickMode, setQuickMode] = useState<'create' | 'edit'>('create');
  const [quickSaving, setQuickSaving] = useState(false);
  const [quickError, setQuickError] = useState('');
  const [quickForm, setQuickForm] = useState({
    channel_code: '',
    channel_name: '',
    channel_type: 4,
    adapter_code: 'payplus',
    env: 1,
    api_base_url: 'https://pay-sandbox.payplus.net',
    supported_countries: [] as string[],
    supported_currencies: [] as string[],
    status: 1,
  });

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
    void Promise.allSettled([
      adminApi.listChannels({ page: 1, page_size: 100 }),
      adminApi.listAdapters(),
      adminApi.listCurrencies({ status: 1 }),
    ]).then(([channelsRes, adaptersRes, currenciesRes]) => {
      if (channelsRes.status === 'fulfilled') {
        const list = channelsRes.value.items ?? [];
        setChannels(list);
        if (!paramAccountCode && !paramChannelCode && list.length > 0) {
          setChannelCode(list[0].channel_code);
        }
      } else {
        setError(channelsRes.reason instanceof Error ? channelsRes.reason.message : '加载通道列表失败');
      }
      if (adaptersRes.status === 'fulfilled') {
        setAdapters(adaptersRes.value.items ?? []);
      }
      if (currenciesRes.status === 'fulfilled') {
        setCurrencies(currenciesRes.value.items ?? []);
      }
    });
  }, []);

  const currencyOptions = useMemo<CurrencyOption[]>(() => {
    if (currencies.length > 0) {
      return currencies
        .filter((c) => Boolean(c.code))
        .map((c) => ({ code: c.code, name: c.name, symbol: c.symbol }));
    }
    return FALLBACK_CURRENCIES.map((code) => ({ code }));
  }, [currencies]);

  const currencyNameByCode = useMemo(() => {
    const map = new Map<string, string>();
    for (const c of currencyOptions) {
      if (c.name) map.set(c.code, c.name);
    }
    return map;
  }, [currencyOptions]);

  const currentChannel = useMemo<ChannelInfo | null>(() => {
    const matched = channels.find((c) => c.channel_code === channelCode);
    if (matched) return matched;
    if (setup?.channel && setup.channel.channel_code === channelCode) {
      return setup.channel;
    }
    return null;
  }, [channels, setup?.channel, channelCode]);

  const channelSupportedCurrencies = useMemo<string[]>(() => {
    const setupCcys =
      setup?.channel?.channel_code === channelCode ? setup.channel.supported_currencies : undefined;
    const listCcys = channels.find((c) => c.channel_code === channelCode)?.supported_currencies;
    const raw = (setupCcys && setupCcys.length > 0 ? setupCcys : listCcys) ?? [];
    const seen = new Set<string>();
    for (const item of raw) {
      const code = item.trim().toUpperCase();
      if (code && code !== '*') seen.add(code);
    }
    return Array.from(seen);
  }, [setup?.channel, channels, channelCode]);

  const channelCurrencyOptions = useMemo<CurrencyOption[]>(() => {
    if (channelSupportedCurrencies.length > 0) {
      return channelSupportedCurrencies.map((code) => ({
        code,
        name: currencyNameByCode.get(code),
      }));
    }
    return currencyOptions;
  }, [channelSupportedCurrencies, currencyNameByCode, currencyOptions]);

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
      .catch((err) => setError(err instanceof Error ? err.message : '加载上游商户配置失败'))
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
    const wayCcys = (way.supported_currencies ?? [])
      .map((c) => c.trim().toUpperCase())
      .filter((c) => Boolean(c) && c !== '*');
    const defaultCcy =
      (channelSupportedCurrencies.length > 0
        ? (wayCcys.length > 0
            ? channelSupportedCurrencies.find((c) => wayCcys.includes(c))
            : undefined) ?? channelSupportedCurrencies[0]
        : wayCcys[0]) || 'USD';
    setRows((prev) => [
      ...prev,
      {
        _uid: makeUid(),
        biz_type: way.biz_type,
        method_code: way.method_code,
        product_name: way.display_name || way.name,
        country_code: '',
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

  const openQuickChannelModal = () => {
    setQuickMode('create');
    setQuickForm({
      channel_code: '',
      channel_name: '',
      channel_type: 4,
      adapter_code: adapters[0]?.code || 'payplus',
      env: 1,
      api_base_url: 'https://pay-sandbox.payplus.net',
      supported_countries: [],
      supported_currencies: [],
      status: 1,
    });
    setQuickError('');
    setQuickChannelOpen(true);
  };

  const openEditCurrentChannel = () => {
    if (!currentChannel) return;
    setQuickMode('edit');
    setQuickForm({
      channel_code: currentChannel.channel_code,
      channel_name: currentChannel.channel_name,
      channel_type: currentChannel.channel_type || 4,
      adapter_code: currentChannel.adapter_code || adapters[0]?.code || 'payplus',
      env: currentChannel.env || 1,
      api_base_url: currentChannel.api_base_url || '',
      supported_countries: [...(currentChannel.supported_countries ?? [])],
      supported_currencies: [...(currentChannel.supported_currencies ?? [])],
      status: currentChannel.status || 1,
    });
    setQuickError('');
    setQuickChannelOpen(true);
  };

  const handleQuickSaveChannel = async (e: React.FormEvent) => {
    e.preventDefault();
    const code = quickForm.channel_code.trim();
    const name = quickForm.channel_name.trim();
    if (!code || !name) {
      setQuickError('请填写通道编码与通道名称');
      return;
    }
    setQuickSaving(true);
    setQuickError('');
    try {
      await adminApi.upsertChannel({
        channel_code: code,
        channel_name: name,
        channel_type: quickForm.channel_type || 4,
        adapter_code: quickForm.adapter_code,
        env: Number(quickForm.env),
        api_base_url: quickForm.api_base_url.trim(),
        supported_countries: quickForm.supported_countries,
        supported_currencies: quickForm.supported_currencies,
        status: quickForm.status || 1,
      });
      const listRes = await adminApi.listChannels({ page: 1, page_size: 100 }).catch(() => null);
      if (listRes?.items) {
        setChannels(listRes.items);
      } else {
        const patched: ChannelInfo = {
          id: currentChannel?.id ?? 0,
          channel_code: code,
          channel_name: name,
          channel_type: quickForm.channel_type || 4,
          adapter_code: quickForm.adapter_code,
          env: Number(quickForm.env),
          api_base_url: quickForm.api_base_url.trim(),
          supported_countries: quickForm.supported_countries,
          supported_currencies: quickForm.supported_currencies,
          status: quickForm.status || 1,
        };
        setChannels((prev) =>
          prev.some((c) => c.channel_code === code)
            ? prev.map((c) => (c.channel_code === code ? { ...c, ...patched } : c))
            : [patched, ...prev],
        );
      }

      if (quickMode === 'edit') {
        setSetup((prev) =>
          prev?.channel && prev.channel.channel_code === code
            ? {
                ...prev,
                channel: {
                  ...prev.channel,
                  channel_name: name,
                  adapter_code: quickForm.adapter_code,
                  env: Number(quickForm.env),
                  api_base_url: quickForm.api_base_url.trim(),
                  supported_countries: quickForm.supported_countries,
                  supported_currencies: quickForm.supported_currencies,
                },
              }
            : prev,
        );
        setQuickChannelOpen(false);
        setNotice(`已更新上游通道「${name} (${code})」，下方通道产品币种下拉已同步。`);
      } else {
        setChannelCode(code);
        setQuickChannelOpen(false);
        setNotice(`已新建并选中上游通道「${name} (${code})」，可继续填写下方商户与开放方式。`);
      }
    } catch (err) {
      setQuickError(err instanceof Error ? err.message : '保存通道失败');
    } finally {
      setQuickSaving(false);
    }
  };

  return (
    <>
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
              {paramAccountCode ? `编辑上游商户：${paramAccountCode}` : '新建上游商户'}
            </h1>
            <p className="text-xs text-slate-500 truncate mt-0.5">
              填写上游商户信息 → 添加通道产品（限额与成本） → 配置 API 凭据，一键保存
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2.5 shrink-0">
          <div className="hidden xl:flex items-center gap-1.5 rounded-full border border-slate-200 bg-white px-3 py-1 text-xs text-slate-500">
            <a href="#setup-step-1" className="hover:text-slate-900 transition-colors">1. 基础信息</a>
            <span>·</span>
            <a href="#setup-step-2" className="hover:text-slate-900 transition-colors">2. 通道产品 ({rows.length})</a>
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
            <div className="flex items-center justify-between gap-2">
              <Label required>所属上游通道</Label>
              <div className="flex items-center gap-2.5 mb-1">
                {currentChannel && (
                  <button
                    type="button"
                    onClick={openEditCurrentChannel}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-slate-600 hover:text-slate-900 hover:underline cursor-pointer"
                  >
                    <Pencil className="h-3 w-3" />
                    编辑通道
                  </button>
                )}
                {!paramAccountCode && (
                  <button
                    type="button"
                    onClick={openQuickChannelModal}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-sky-700 hover:text-sky-800 hover:underline cursor-pointer"
                  >
                    <Plus className="h-3 w-3" />
                    快速新建通道
                  </button>
                )}
              </div>
            </div>
            <Select
              value={channelCode}
              disabled={!!paramAccountCode}
              onChange={(e) => setChannelCode(e.target.value)}
            >
              {channels.length === 0 && <option value="">暂无通道，请点击右上角快速新建</option>}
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
            <Select value={limitCurrency} onChange={(e) => setLimitCurrency(e.target.value)}>
              {limitCurrency && !currencyOptions.some((c) => c.code === limitCurrency) && (
                <option value={limitCurrency}>{limitCurrency}</option>
              )}
              {currencyOptions.map((c) => (
                <option key={c.code} value={c.code}>
                  {c.name ? `${c.code} - ${c.name}` : c.code}
                </option>
              ))}
            </Select>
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
            <h2 className="text-sm font-semibold text-slate-900">2. 通道产品配置（代收 / 代付限额与成本）</h2>
            <p className="text-xs text-slate-500 mt-0.5">
              点击下方按钮添加通道产品，同一支付方式可按不同国家、币种或限额档位添加多条
            </p>
          </div>
          <label className="inline-flex items-center gap-2 text-xs text-slate-600 cursor-pointer">
            <input
              type="checkbox"
              checked={disableUnlisted}
              onChange={(e) => setDisableUnlisted(e.target.checked)}
              className="rounded border-slate-300 bg-white accent-slate-900"
            />
            保存时自动停用未列出的历史通道产品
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
                  {biz === 1 ? '代收产品' : '代付产品'}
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
            尚未添加通道产品，请点击上方代收 / 代付按钮添加
          </div>
        ) : (
          <div className="space-y-3">
            {rows.map((row) => {
              const wayMeta = tradeWays.find(
                (w) => w.biz_type === row.biz_type && w.method_code === row.method_code,
              );
              const ccyOpts = (wayMeta?.supported_currencies ?? [])
                .map((c) => c.trim().toUpperCase())
                .filter((c) => Boolean(c) && c !== '*');
              const rowCurrencyOptions: CurrencyOption[] = (() => {
                if (channelSupportedCurrencies.length > 0) {
                  if (ccyOpts.length > 0) {
                    const intersected = channelSupportedCurrencies.filter((c) => ccyOpts.includes(c));
                    if (intersected.length > 0) {
                      return intersected.map((code) => ({ code, name: currencyNameByCode.get(code) }));
                    }
                  }
                  return channelCurrencyOptions;
                }
                if (ccyOpts.length > 0) {
                  return ccyOpts.map((code) => ({ code, name: currencyNameByCode.get(code) }));
                }
                return currencyOptions;
              })();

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
                      <Select
                        value={row.currency}
                        onChange={(e) => updateRow(row._uid, { currency: e.target.value })}
                      >
                        {row.currency && !rowCurrencyOptions.some((c) => c.code === row.currency) && (
                          <option value={row.currency}>{row.currency}</option>
                        )}
                        {rowCurrencyOptions.map((c) => (
                          <option key={c.code} value={c.code}>
                            {c.name ? `${c.code} - ${c.name}` : c.code}
                          </option>
                        ))}
                      </Select>
                    </div>
                    <div>
                      <Label>国家（空=不限）</Label>
                      <CountrySelect
                        value={row.country_code || ''}
                        emptyLabel="不限"
                        onChange={(v) => updateRow(row._uid, { country_code: v })}
                      />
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

    <Modal
      open={quickChannelOpen}
      onClose={() => !quickSaving && setQuickChannelOpen(false)}
      size="lg"
      title={quickMode === 'edit' ? `编辑上游通道：${quickForm.channel_code}` : '快速新建上游通道'}
      subtitle={
        quickMode === 'edit'
          ? '修改通道支持币种等配置后立即生效，不会清空当前正在填写的商户与产品'
          : '创建后将自动选中该通道并加载其适配器与可开放方式'
      }
      footer={
        <>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => setQuickChannelOpen(false)}
            disabled={quickSaving}
          >
            取消
          </Button>
          <Button
            type="submit"
            form="quick-create-channel-form"
            size="sm"
            disabled={quickSaving}
          >
            {quickSaving ? '保存中...' : quickMode === 'edit' ? '保存修改' : '保存并选中'}
          </Button>
        </>
      }
    >
      <form id="quick-create-channel-form" onSubmit={handleQuickSaveChannel} className="space-y-4">
        {quickError && <Alert tone="red">{quickError}</Alert>}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <Label required>通道编码</Label>
            <Input
              required
              disabled={quickMode === 'edit'}
              placeholder="如 PAYPLUS_SANDBOX"
              value={quickForm.channel_code}
              onChange={(e) => setQuickForm({ ...quickForm, channel_code: e.target.value })}
              className="font-mono"
            />
          </div>
          <div>
            <Label required>通道名称</Label>
            <Input
              required
              placeholder="如 PayPlus 沙盒环境"
              value={quickForm.channel_name}
              onChange={(e) => setQuickForm({ ...quickForm, channel_name: e.target.value })}
            />
          </div>
          <div>
            <Label required>绑定适配器</Label>
            <Select
              value={quickForm.adapter_code}
              onChange={(e) => setQuickForm({ ...quickForm, adapter_code: e.target.value })}
            >
              {adapters.map((a) => (
                <option key={a.code} value={a.code}>
                  {a.name} ({a.code})
                </option>
              ))}
              {adapters.length === 0 && <option value="payplus">payplus</option>}
            </Select>
          </div>
          <div>
            <Label>环境</Label>
            <Select
              value={quickForm.env}
              onChange={(e) => setQuickForm({ ...quickForm, env: Number(e.target.value) })}
            >
              <option value={1}>Sandbox（沙盒）</option>
              <option value={2}>Production（生产）</option>
            </Select>
          </div>
          <div className="sm:col-span-2">
            <Label>默认 API 网关地址</Label>
            <Input
              value={quickForm.api_base_url}
              onChange={(e) => setQuickForm({ ...quickForm, api_base_url: e.target.value })}
              placeholder="https://..."
            />
          </div>
          <div className="sm:col-span-2">
            <Label>支持币种</Label>
            <CurrencyMultiSelect
              value={quickForm.supported_currencies}
              options={currencyOptions}
              onChange={(next) => setQuickForm((prev) => ({ ...prev, supported_currencies: next }))}
              placeholder="请选择支持币种"
            />
          </div>
        </div>
      </form>
    </Modal>
  </>
  );
}
