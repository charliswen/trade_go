import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  Edit3,
  FileSpreadsheet,
  Lock,
  Plus,
  RefreshCw,
  Search,
  Trash2,
} from 'lucide-react';
import {
  adminApi,
  type CurrencyInfo,
  type MerchantConfigTemplateInfo,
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
  PaginationBar,
  Select,
  Textarea,
} from '@/components/ui';
import { BUSINESS_TYPE_PRESETS, COUNTRY_PRESETS, FALLBACK_CURRENCIES } from './constants';

interface TemplateStructuredFields {
  merchant_type: number;
  business_type: string;
  country_code: string;
  timezone: string;
  locale: string;
  currencies: string[];
  payin_enabled: boolean;
  payout_enabled: boolean;
  withdraw_enabled: boolean;
  remark: string;
}

const DEFAULT_STRUCTURED: TemplateStructuredFields = {
  merchant_type: 2,
  business_type: 'ECOM',
  country_code: 'BR',
  timezone: 'America/Sao_Paulo',
  locale: 'pt-BR',
  currencies: ['BRL', 'USD'],
  payin_enabled: true,
  payout_enabled: true,
  withdraw_enabled: true,
  remark: '',
};

function normalizeCurrencyCodes(raw: unknown): string[] {
  const list = Array.isArray(raw)
    ? raw.map((x) => String(x))
    : typeof raw === 'string'
      ? raw.split(',')
      : [];
  const seen = new Set<string>();
  for (const item of list) {
    const code = item.trim().toUpperCase();
    if (code) seen.add(code);
  }
  return Array.from(seen);
}

function buildPayloadJSON(s: TemplateStructuredFields): string {
  const currencies = normalizeCurrencyCodes(s.currencies);
  return JSON.stringify(
    {
      merchant_type: s.merchant_type,
      business_type: s.business_type,
      country_code: s.country_code.trim().toUpperCase(),
      timezone: s.timezone.trim(),
      locale: s.locale.trim(),
      currencies,
      payin_enabled: s.payin_enabled,
      payout_enabled: s.payout_enabled,
      withdraw_enabled: s.withdraw_enabled,
      remark: s.remark.trim(),
    },
    null,
    2,
  );
}

function parsePayloadToStructured(raw?: string): TemplateStructuredFields {
  if (!raw) return DEFAULT_STRUCTURED;
  try {
    const obj = JSON.parse(raw) as Record<string, unknown>;
    return {
      merchant_type: typeof obj.merchant_type === 'number' ? obj.merchant_type : 2,
      business_type: typeof obj.business_type === 'string' ? obj.business_type : 'ECOM',
      country_code: typeof obj.country_code === 'string' ? obj.country_code : 'BR',
      timezone: typeof obj.timezone === 'string' ? obj.timezone : 'America/Sao_Paulo',
      locale: typeof obj.locale === 'string' ? obj.locale : 'pt-BR',
      currencies:
        Array.isArray(obj.currencies) || typeof obj.currencies === 'string'
          ? normalizeCurrencyCodes(obj.currencies)
          : ['BRL', 'USD'],
      payin_enabled: typeof obj.payin_enabled === 'boolean' ? obj.payin_enabled : true,
      payout_enabled: typeof obj.payout_enabled === 'boolean' ? obj.payout_enabled : true,
      withdraw_enabled: typeof obj.withdraw_enabled === 'boolean' ? obj.withdraw_enabled : true,
      remark: typeof obj.remark === 'string' ? obj.remark : '',
    };
  } catch {
    return DEFAULT_STRUCTURED;
  }
}

export function MerchantTemplatesPanel({ refreshKey }: { refreshKey?: number }) {
  const [items, setItems] = useState<MerchantConfigTemplateInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [statusFilter, setStatusFilter] = useState('');
  const [keyword, setKeyword] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 编辑 / 新增模板弹窗
  const [modalOpen, setModalOpen] = useState(false);
  const [editingId, setEditingId] = useState<number>(0);
  const [templateName, setTemplateName] = useState('');
  const [description, setDescription] = useState('');
  const [templateStatus, setTemplateStatus] = useState<number>(1);
  const [structured, setStructured] = useState<TemplateStructuredFields>(DEFAULT_STRUCTURED);
  const [payloadText, setPayloadText] = useState(() => buildPayloadJSON(DEFAULT_STRUCTURED));
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState('');
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);

  useEffect(() => {
    adminApi
      .listCurrencies({ status: 1 })
      .then((res) => setCurrencies(res.items ?? []))
      .catch(() => setCurrencies([]));
  }, []);

  const currencyOptions = useMemo<CurrencyOption[]>(() => {
    if (currencies.length > 0) {
      return currencies
        .filter((c) => Boolean(c.code))
        .map((c) => ({ code: c.code, name: c.name, symbol: c.symbol }));
    }
    return FALLBACK_CURRENCIES.map((code) => ({ code }));
  }, [currencies]);

  const loadList = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listMerchantTemplates({
        page,
        page_size: pageSize,
        status: statusFilter ? Number(statusFilter) : undefined,
        keyword: keyword.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户配置模板列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, statusFilter, keyword]);

  useEffect(() => {
    void loadList();
  }, [loadList, refreshKey]);

  const openModal = (row?: MerchantConfigTemplateInfo) => {
    setSaveError('');
    if (row) {
      setEditingId(row.id);
      setTemplateName(row.template_name);
      setDescription(row.description || '');
      setTemplateStatus(row.status ?? 1);
      const parsed = parsePayloadToStructured(row.config_payload);
      setStructured(parsed);
      setPayloadText(row.config_payload || buildPayloadJSON(parsed));
    } else {
      setEditingId(0);
      setTemplateName('');
      setDescription('');
      setTemplateStatus(1);
      setStructured(DEFAULT_STRUCTURED);
      setPayloadText(buildPayloadJSON(DEFAULT_STRUCTURED));
    }
    setModalOpen(true);
  };

  const updateStructured = (patch: Partial<TemplateStructuredFields>) => {
    setStructured((prev) => {
      const next = { ...prev, ...patch };
      setPayloadText(buildPayloadJSON(next));
      return next;
    });
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaveError('');
    if (!templateName.trim()) {
      setSaveError('请填写模板名称');
      return;
    }
    try {
      const parsed = JSON.parse(payloadText);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        setSaveError('config_payload 必须是 JSON 对象');
        return;
      }
    } catch {
      setSaveError('config_payload JSON 格式不合法，请检查括号与引号');
      return;
    }

    setSaving(true);
    try {
      await adminApi.upsertMerchantTemplate({
        id: editingId || undefined,
        template_name: templateName.trim(),
        description: description.trim() || undefined,
        config_payload: payloadText,
        status: templateStatus,
      });
      setModalOpen(false);
      setNotice(editingId ? '模板已更新（版本号已自动递增）' : '新模板已创建');
      await loadList();
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : '保存商户配置模板失败');
    } finally {
      setSaving(false);
    }
  };

  const handleToggleStatus = async (row: MerchantConfigTemplateInfo) => {
    const nextStatus = (row.status ?? 1) === 1 ? 2 : 1;
    setError('');
    setNotice('');
    try {
      await adminApi.upsertMerchantTemplate({
        id: row.id,
        template_name: row.template_name,
        description: row.description,
        config_payload: row.config_payload || '{}',
        status: nextStatus,
      });
      setNotice(`模板 ${row.template_name} 已${nextStatus === 1 ? '启用' : '停用'}`);
      await loadList();
    } catch (err) {
      setError(err instanceof Error ? err.message : '更新模板状态失败');
    }
  };

  const handleDelete = async (row: MerchantConfigTemplateInfo) => {
    if ((row.used_count ?? 0) > 0) return;
    if (!window.confirm(`确认删除模板「${row.template_name}」？删除后不可恢复。`)) return;
    setError('');
    setNotice('');
    try {
      await adminApi.deleteMerchantTemplate(row.id);
      setNotice(`模板 ${row.template_name} 已删除`);
      await loadList();
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除模板失败');
    }
  };

  return (
    <div className="space-y-4">
      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <Card className="p-4">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-wrap items-end gap-2.5 flex-1 min-w-[240px]">
            <div className="w-60">
              <Label>模板检索</Label>
              <div className="relative">
                <Search className="h-3.5 w-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                <Input
                  value={keyword}
                  onChange={(e) => {
                    setKeyword(e.target.value);
                    setPage(1);
                  }}
                  placeholder="模板编号 / 名称 / 用途"
                  className="pl-8"
                />
              </div>
            </div>
            <div className="w-32">
              <Label>启用状态</Label>
              <Select
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">全部状态</option>
                <option value="1">启用</option>
                <option value="2">停用</option>
              </Select>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => void loadList()} disabled={loading}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={() => openModal()}>
              <Plus className="h-3.5 w-3.5" />
              新建配置模板
            </Button>
          </div>
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-slate-200 text-xs">
            <thead className="bg-slate-50 text-slate-600 font-medium">
              <tr>
                <th className="px-4 py-3 text-left">模板编号 / 名称</th>
                <th className="px-4 py-3 text-left">版本 / 引用保护</th>
                <th className="px-4 py-3 text-left">预设配置摘要</th>
                <th className="px-4 py-3 text-left">状态</th>
                <th className="px-4 py-3 text-left">更新时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 bg-white">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-slate-400">
                    {loading ? '正在加载配置模板...' : '暂无配置模板，点击右上角创建开户标准模板'}
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const usedCount = row.used_count ?? 0;
                  const active = (row.status ?? 1) === 1;
                  const parsed = parsePayloadToStructured(row.config_payload);
                  return (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5 font-medium text-slate-900">
                          <FileSpreadsheet className="h-3.5 w-3.5 text-sky-600" />
                          {row.template_name}
                        </div>
                        <div className="font-mono text-[11px] text-slate-400 mt-0.5">
                          {row.template_no}
                        </div>
                        {row.description && (
                          <div className="text-[11px] text-slate-500 mt-0.5 max-w-[260px] truncate">
                            {row.description}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <Badge tone="indigo">v{row.version ?? 1}</Badge>
                          <Badge tone={usedCount > 0 ? 'amber' : 'slate'}>
                            引用 {usedCount} 次
                          </Badge>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-slate-600">
                        <div className="font-mono text-[11px]">
                          {parsed.country_code} · {parsed.business_type} · {parsed.currencies.join(',') || '-'}
                        </div>
                        <div className="text-[11px] text-slate-400 mt-0.5">
                          代收:{parsed.payin_enabled ? '开' : '关'} / 代付:
                          {parsed.payout_enabled ? '开' : '关'} / 提现:
                          {parsed.withdraw_enabled ? '开' : '关'}
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <Badge tone={active ? 'green' : 'slate'} dot>
                          {active ? '启用' : '停用'}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 font-mono text-slate-500">
                        {formatDateTime(row.updated_at)}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <div className="inline-flex items-center gap-1">
                          <Button type="button" variant="ghost" size="sm" onClick={() => openModal(row)}>
                            <Edit3 className="h-3.5 w-3.5" />
                            编辑
                          </Button>
                          <Button type="button" variant="secondary" size="sm" onClick={() => void handleToggleStatus(row)}>
                            {active ? '停用' : '启用'}
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            disabled={usedCount > 0}
                            title={usedCount > 0 ? '已被引用不可删除，请改为停用' : '删除模板'}
                            onClick={() => void handleDelete(row)}
                          >
                            {usedCount > 0 ? (
                              <Lock className="h-3.5 w-3.5 text-amber-600" />
                            ) : (
                              <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                            )}
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        <PaginationBar
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="个模板"
          onPageChange={setPage}
          onPageSizeChange={(s) => {
            setPageSize(s);
            setPage(1);
          }}
        />
      </Card>

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        size="lg"
        title={editingId ? '编辑商户配置模板（保存后版本号 +1）' : '新建商户配置模板'}
        subtitle="新开户抽屉可直接一键导入该模板参数"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setModalOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="merchant-template-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : '保存模板'}
            </Button>
          </>
        }
      >
        <form id="merchant-template-form" onSubmit={handleSave} className="space-y-4">
          {saveError && <Alert tone="red">{saveError}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label required>模板名称</Label>
              <Input
                value={templateName}
                onChange={(e) => setTemplateName(e.target.value)}
                placeholder="如：巴西电商标准开户模板"
              />
            </div>
            <div>
              <Label>模板状态</Label>
              <Select
                value={templateStatus}
                onChange={(e) => setTemplateStatus(Number(e.target.value))}
              >
                <option value={1}>启用</option>
                <option value={2}>停用</option>
              </Select>
            </div>
          </div>

          <div>
            <Label>用途说明</Label>
            <Input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="说明适用国家、行业、费率与结算周期口径"
            />
          </div>

          <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 space-y-3">
            <div className="text-xs font-semibold text-slate-700">结构化开户预设（自动同步至 JSON）</div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <Label>国家预设</Label>
                <CountrySelect
                  value={structured.country_code}
                  onChange={(code) => {
                    const preset = COUNTRY_PRESETS.find((c) => c.code === code);
                    if (preset) {
                      updateStructured({
                        country_code: preset.code,
                        timezone: preset.timezone,
                        locale: preset.locale,
                        currencies: Array.from(new Set([preset.defaultCurrency, 'USD'].filter(Boolean))),
                      });
                    } else {
                      updateStructured({ country_code: code });
                    }
                  }}
                />
              </div>
              <div>
                <Label>行业类型</Label>
                <Select
                  value={structured.business_type}
                  onChange={(e) => updateStructured({ business_type: e.target.value })}
                >
                  {BUSINESS_TYPE_PRESETS.map((bt) => (
                    <option key={bt} value={bt}>
                      {bt}
                    </option>
                  ))}
                </Select>
              </div>
              <div className="sm:col-span-2">
                <Label>开通币种</Label>
                <CurrencyMultiSelect
                  value={structured.currencies}
                  options={currencyOptions}
                  onChange={(next) => updateStructured({ currencies: next })}
                  placeholder="请选择开通币种"
                />
              </div>
            </div>

            <div className="flex flex-wrap gap-4 text-xs text-slate-700">
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={structured.payin_enabled}
                  onChange={(e) => updateStructured({ payin_enabled: e.target.checked })}
                />
                开通代收 (PayIn)
              </label>
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={structured.payout_enabled}
                  onChange={(e) => updateStructured({ payout_enabled: e.target.checked })}
                />
                开通代付 (PayOut)
              </label>
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={structured.withdraw_enabled}
                  onChange={(e) => updateStructured({ withdraw_enabled: e.target.checked })}
                />
                开通账户提现
              </label>
            </div>
          </div>

          <div>
            <Label required>模板 JSON 配置体 (config_payload)</Label>
            <Textarea
              rows={7}
              value={payloadText}
              onChange={(e) => setPayloadText(e.target.value)}
              className="font-mono text-xs"
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
