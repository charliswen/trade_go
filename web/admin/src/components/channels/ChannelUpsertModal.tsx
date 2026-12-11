import { useEffect, useMemo, useState } from 'react';
import { Check, Copy, RefreshCw } from 'lucide-react';
import { adminApi, type AdapterMetadata, type ChannelInfo } from '@/lib/api';
import {
  Alert,
  Button,
  CountryMultiSelect,
  CurrencyMultiSelect,
  type CurrencyOption,
  Input,
  Label,
  Modal,
  Select,
} from '@/components/ui';

export interface ChannelUpsertModalProps {
  open: boolean;
  editingChannel: ChannelInfo | null;
  adapters: AdapterMetadata[];
  currencyOptions: CurrencyOption[];
  titleOverride?: string;
  subtitleOverride?: string;
  submitLabelOverride?: string;
  onClose: () => void;
  onSaved: (saved: ChannelInfo, mode: 'create' | 'edit') => void | Promise<void>;
}

interface ChannelFormState {
  channel_code: string;
  channel_name: string;
  channel_type: number;
  adapter_code: string;
  env: number;
  api_base_url: string;
  callback_domain: string;
  checkout_domain: string;
  timeout_ms: string;
  status: number;
  callback_token: string;
  webhook_ip_whitelist: string;
  supported_countries: string[];
  supported_currencies: string[];
}

function buildInitialState(
  editingChannel: ChannelInfo | null,
  adapters: AdapterMetadata[],
): ChannelFormState {
  if (editingChannel) {
    return {
      channel_code: editingChannel.channel_code,
      channel_name: editingChannel.channel_name,
      channel_type: editingChannel.channel_type || 4,
      adapter_code: editingChannel.adapter_code || adapters[0]?.code || 'payplus',
      env: editingChannel.env || 1,
      api_base_url: editingChannel.api_base_url || '',
      callback_domain: editingChannel.callback_domain || '',
      checkout_domain: editingChannel.checkout_domain || '',
      timeout_ms: String(
        editingChannel.timeout_ms && editingChannel.timeout_ms > 0
          ? editingChannel.timeout_ms
          : 8000,
      ),
      status: editingChannel.status || 1,
      callback_token: '',
      webhook_ip_whitelist: editingChannel.webhook_ip_whitelist || '',
      supported_countries: (editingChannel.supported_countries ?? [])
        .map((c) => c.trim().toUpperCase())
        .filter((c) => Boolean(c) && c !== '*'),
      supported_currencies: Array.from(
        new Set(
          (editingChannel.supported_currencies ?? [])
            .map((c) => c.trim().toUpperCase())
            .filter((c) => Boolean(c) && c !== '*'),
        ),
      ),
    };
  }
  return {
    channel_code: '',
    channel_name: '',
    channel_type: 4,
    adapter_code: adapters[0]?.code || 'payplus',
    env: 1,
    api_base_url: 'https://pay-sandbox.payplus.net',
    callback_domain: '',
    checkout_domain: '',
    timeout_ms: '8000',
    status: 1,
    callback_token: '',
    webhook_ip_whitelist: '',
    supported_countries: [],
    supported_currencies: [],
  };
}

function generateHexToken(byteLen = 16): string {
  const bytes = new Uint8Array(byteLen);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

export function ChannelUpsertModal({
  open,
  editingChannel,
  adapters,
  currencyOptions,
  titleOverride,
  subtitleOverride,
  submitLabelOverride,
  onClose,
  onSaved,
}: ChannelUpsertModalProps) {
  const isEdit = Boolean(editingChannel);
  const [form, setForm] = useState<ChannelFormState>(() =>
    buildInitialState(editingChannel, adapters),
  );
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);

  const selectedAdapter = useMemo(
    () => adapters.find((a) => a.code === form.adapter_code),
    [adapters, form.adapter_code],
  );

  const adapterCountryCodes = useMemo(() => {
    const raw = (selectedAdapter?.supported_countries ?? [])
      .map((c) => c.trim().toUpperCase())
      .filter(Boolean);
    if (raw.length === 0 || raw.includes('*')) return undefined;
    return Array.from(new Set(raw));
  }, [selectedAdapter]);

  const adapterCurrencyCodes = useMemo(() => {
    const raw = (selectedAdapter?.supported_currencies ?? [])
      .map((c) => c.trim().toUpperCase())
      .filter(Boolean);
    if (raw.length === 0 || raw.includes('*')) return undefined;
    return Array.from(new Set(raw));
  }, [selectedAdapter]);

  const scopedCurrencyOptions = useMemo<CurrencyOption[]>(() => {
    if (!adapterCurrencyCodes) return currencyOptions;
    const optionMap = new Map<string, CurrencyOption>();
    for (const opt of currencyOptions) {
      const code = opt.code.trim().toUpperCase();
      if (code && !optionMap.has(code)) {
        optionMap.set(code, { ...opt, code });
      }
    }
    return adapterCurrencyCodes.map((code) => optionMap.get(code) ?? { code });
  }, [adapterCurrencyCodes, currencyOptions]);

  const handleAdapterChange = (nextCode: string) => {
    const nextAdapter = adapters.find((a) => a.code === nextCode);
    const rawCountries = (nextAdapter?.supported_countries ?? [])
      .map((c) => c.trim().toUpperCase())
      .filter(Boolean);
    const countryLimited = rawCountries.length > 0 && !rawCountries.includes('*');
    const countrySet = new Set(rawCountries);

    const rawCurrencies = (nextAdapter?.supported_currencies ?? [])
      .map((c) => c.trim().toUpperCase())
      .filter(Boolean);
    const currencyLimited = rawCurrencies.length > 0 && !rawCurrencies.includes('*');
    const currencySet = new Set(rawCurrencies);

    setForm((prev) => ({
      ...prev,
      adapter_code: nextCode,
      supported_countries: countryLimited
        ? prev.supported_countries.filter((c) => countrySet.has(c.trim().toUpperCase()))
        : prev.supported_countries,
      supported_currencies: currencyLimited
        ? prev.supported_currencies.filter((c) => currencySet.has(c.trim().toUpperCase()))
        : prev.supported_currencies,
    }));
  };

  useEffect(() => {
    if (!open) return;
    setForm(buildInitialState(editingChannel, adapters));
    setError('');
    setCopied(false);
  }, [open, editingChannel, adapters]);

  const callbackBase = (form.callback_domain.trim() || 'https://cb.tradego.io').replace(
    /\/+$/,
    '',
  );
  const callbackPreviewUrl = `${callbackBase}/webhook/${form.callback_token.trim() || '{token}'}`;

  const handleGenerateToken = () => {
    setForm((prev) => ({ ...prev, callback_token: generateHexToken(16) }));
    setCopied(false);
  };

  const handleCopyUrl = async () => {
    try {
      await navigator.clipboard.writeText(callbackPreviewUrl);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      setError('复制回调 URL 失败，请手动复制');
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const code = form.channel_code.trim();
    const name = form.channel_name.trim();
    if (!code || !name) {
      setError('请填写通道编码与通道名称');
      return;
    }

    const parsedTimeout = Number(form.timeout_ms);
    const timeoutMs =
      Number.isFinite(parsedTimeout) && parsedTimeout > 0 ? Math.round(parsedTimeout) : 8000;
    const nextCountries =
      form.supported_countries.length > 0 ? form.supported_countries : ['*'];
    const nextStatus = Number(form.status) || 1;

    setSaving(true);
    setError('');
    try {
      const payload: Record<string, unknown> = {
        channel_code: code,
        channel_name: name,
        channel_type: form.channel_type || 4,
        adapter_code: form.adapter_code,
        env: Number(form.env) || 1,
        api_base_url: form.api_base_url.trim(),
        callback_domain: form.callback_domain.trim(),
        checkout_domain: form.checkout_domain.trim(),
        timeout_ms: timeoutMs,
        status: nextStatus,
        webhook_ip_whitelist: form.webhook_ip_whitelist.trim(),
        supported_countries: nextCountries,
        supported_currencies: form.supported_currencies,
      };
      if (form.callback_token.trim()) {
        payload.callback_token = form.callback_token.trim();
      }

      const res = await adminApi.upsertChannel(payload);
      const fallbackChannel: ChannelInfo = {
        id: editingChannel?.id ?? 0,
        channel_code: code,
        channel_name: name,
        channel_type: form.channel_type || 4,
        adapter_code: form.adapter_code,
        env: Number(form.env) || 1,
        api_base_url: form.api_base_url.trim(),
        callback_domain: form.callback_domain.trim(),
        checkout_domain: form.checkout_domain.trim(),
        webhook_ip_whitelist: form.webhook_ip_whitelist.trim(),
        timeout_ms: timeoutMs,
        supported_countries: nextCountries,
        supported_currencies: form.supported_currencies,
        status: nextStatus,
      };
      await onSaved(res?.channel ?? fallbackChannel, isEdit ? 'edit' : 'create');
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存通道失败');
    } finally {
      setSaving(false);
    }
  };

  const title =
    titleOverride ?? (isEdit ? `编辑上游通道：${editingChannel?.channel_code}` : '新建上游通道');
  const subtitle =
    subtitleOverride ??
    (isEdit
      ? '修改通道名称、网关地址、域名、超时或支持币种，保存后立即生效'
      : '全平台只需建一次；绑定适配器、网关域名及支持币种后即可配置商户 MID');
  const submitLabel = submitLabelOverride ?? (isEdit ? '保存修改' : '保存通道');

  return (
    <Modal
      open={open}
      onClose={() => !saving && onClose()}
      size="xl"
      title={title}
      subtitle={subtitle}
      footer={
        <>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={onClose}
            disabled={saving}
          >
            取消
          </Button>
          <Button type="submit" form="channel-upsert-shared-form" size="sm" disabled={saving}>
            {saving ? '保存中...' : submitLabel}
          </Button>
        </>
      }
    >
      <form id="channel-upsert-shared-form" onSubmit={handleSubmit} className="space-y-4">
        {error && <Alert tone="red">{error}</Alert>}

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <Label required>通道编码 (channel_code)</Label>
            <Input
              required
              disabled={isEdit}
              placeholder="如 PAYPLUS_SANDBOX"
              value={form.channel_code}
              onChange={(e) => setForm((prev) => ({ ...prev, channel_code: e.target.value }))}
              className="font-mono"
            />
          </div>
          <div>
            <Label required>通道名称</Label>
            <Input
              required
              placeholder="如 PayPlus 沙盒环境"
              value={form.channel_name}
              onChange={(e) => setForm((prev) => ({ ...prev, channel_name: e.target.value }))}
            />
          </div>
          <div>
            <Label required>绑定适配器</Label>
            <Select
              value={form.adapter_code}
              onChange={(e) => handleAdapterChange(e.target.value)}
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
            <Label>运行环境</Label>
            <Select
              value={form.env}
              onChange={(e) => setForm((prev) => ({ ...prev, env: Number(e.target.value) }))}
            >
              <option value={1}>Sandbox（沙盒）</option>
              <option value={2}>Production（生产）</option>
            </Select>
          </div>
          <div>
            <Label>API 网关基础地址</Label>
            <Input
              value={form.api_base_url}
              onChange={(e) => setForm((prev) => ({ ...prev, api_base_url: e.target.value }))}
              placeholder="https://..."
              className="font-mono"
            />
          </div>
          <div>
            <Label>上游超时 (ms) / 状态</Label>
            <div className="grid grid-cols-2 gap-2">
              <Input
                type="number"
                min={1000}
                placeholder="8000"
                value={form.timeout_ms}
                onChange={(e) => setForm((prev) => ({ ...prev, timeout_ms: e.target.value }))}
                className="font-mono tabular-nums"
              />
              <Select
                value={form.status}
                onChange={(e) => setForm((prev) => ({ ...prev, status: Number(e.target.value) }))}
              >
                <option value={1}>启用</option>
                <option value={2}>维护中</option>
                <option value={3}>禁用</option>
              </Select>
            </div>
          </div>
          <div>
            <Label>异步回调域名 (callback_domain)</Label>
            <Input
              value={form.callback_domain}
              onChange={(e) => setForm((prev) => ({ ...prev, callback_domain: e.target.value }))}
              placeholder="https://cb.tradego.io"
              className="font-mono"
            />
          </div>
          <div>
            <Label>收银台域名 (checkout_domain)</Label>
            <Input
              value={form.checkout_domain}
              onChange={(e) => setForm((prev) => ({ ...prev, checkout_domain: e.target.value }))}
              placeholder="https://pay.tradego.io"
              className="font-mono"
            />
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <div className="flex flex-wrap items-center justify-between gap-2 mb-1.5">
              <Label className="mb-0">回调 Token (callback_token)</Label>
              <span className="text-[11px] text-slate-400">
                {isEdit ? '选填 · 留空保持原 Token 不变' : '选填 · 留空保存时系统自动生成'}
              </span>
            </div>
            <div className="flex items-center gap-2">
              <Input
                value={form.callback_token}
                onChange={(e) => setForm((prev) => ({ ...prev, callback_token: e.target.value }))}
                placeholder={isEdit ? '留空保持原 Token；输入新值将覆盖' : '可手动输入；留空由系统自动生成'}
                className="font-mono flex-1"
              />
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={handleGenerateToken}
                title="自动生成新 Token"
                aria-label="自动生成新 Token"
                className="px-2.5 shrink-0"
              >
                <RefreshCw className="h-3.5 w-3.5" />
              </Button>
            </div>
            <div className="mt-1.5 flex items-center gap-1.5 text-[11px] font-mono text-slate-500">
              <span className="shrink-0">回调地址预览:</span>
              <button
                type="button"
                onClick={() => void handleCopyUrl()}
                title="点击复制回调地址"
                className="inline-flex items-center gap-1 text-left text-slate-600 hover:text-sky-700 hover:underline break-all cursor-pointer transition-colors"
              >
                <span>{callbackPreviewUrl}</span>
                {copied ? (
                  <span className="inline-flex items-center gap-0.5 text-emerald-600 shrink-0 no-underline">
                    <Check className="h-3 w-3" />
                    已复制
                  </span>
                ) : (
                  <Copy className="h-3 w-3 shrink-0 opacity-60" />
                )}
              </button>
            </div>
          </div>
          <div>
            <Label>Webhook IP 白名单（逗号分隔，生产环境建议配置）</Label>
            <Input
              value={form.webhook_ip_whitelist}
              onChange={(e) =>
                setForm((prev) => ({ ...prev, webhook_ip_whitelist: e.target.value }))
              }
              placeholder="例如 54.232.118.42, 18.229.61.109"
              className="font-mono"
            />
          </div>
        </div>

        <div className="space-y-4">
          <div>
            <div className="flex flex-wrap items-center justify-between gap-2 mb-1.5">
              <Label className="mb-0">支持国家（留空默认不限制）</Label>
              <span className="text-[11px] text-slate-400">
                {adapterCountryCodes
                  ? `已按适配器限制（${adapterCountryCodes.join(' / ')}）`
                  : '当前适配器支持全球国家'}
              </span>
            </div>
            <CountryMultiSelect
              value={form.supported_countries}
              allowedCodes={adapterCountryCodes}
              onChange={(next) => setForm((prev) => ({ ...prev, supported_countries: next }))}
              placeholder="默认不限制（全球）"
            />
          </div>
          <div>
            <div className="flex flex-wrap items-center justify-between gap-2 mb-1.5">
              <Label className="mb-0">支持币种</Label>
              <span className="text-[11px] text-slate-400">
                {adapterCurrencyCodes
                  ? `已按适配器限制（${adapterCurrencyCodes.join(' / ')}）`
                  : '当前适配器支持全币种'}
              </span>
            </div>
            <CurrencyMultiSelect
              value={form.supported_currencies}
              options={scopedCurrencyOptions}
              onChange={(next) => setForm((prev) => ({ ...prev, supported_currencies: next }))}
              placeholder="请选择支持币种"
            />
          </div>
        </div>
      </form>
    </Modal>
  );
}
