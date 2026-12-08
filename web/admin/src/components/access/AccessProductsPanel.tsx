import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Layers, Pencil, Plus, RefreshCw } from 'lucide-react';
import {
  adminApi,
  type AccessMerchantProductInfo,
  type AccessScope,
  type MerchantAppInfo,
  type PaymentMethodInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, Modal, PaginationBar, Select, useClientPagination } from '@/components/ui';
import { formatAppScopeLabel, RULE_STATUS_META } from './constants';

export function AccessProductsPanel({
  scope,
  merchantId,
  merchantLabel,
  apps,
  currencies,
  paymentMethods,
}: {
  scope: AccessScope;
  merchantId: number;
  merchantLabel: string;
  apps: MerchantAppInfo[];
  currencies: string[];
  paymentMethods: PaymentMethodInfo[];
}) {
  const [items, setItems] = useState<AccessMerchantProductInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [statusFilter, setStatusFilter] = useState<number>(0);

  const {
    page,
    pageSize,
    total,
    pageItems: pagedItems,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(items, 20);

  // 新增 / 编辑弹窗
  const [editOpen, setEditOpen] = useState(false);
  const [editingId, setEditingId] = useState<number | undefined>(undefined);
  const [appId, setAppId] = useState<number>(0);
  const [methodCode, setMethodCode] = useState('');
  const [customMethodMode, setCustomMethodMode] = useState(false);
  const [countryCode, setCountryCode] = useState('');
  const [currency, setCurrency] = useState('USD');
  const [minAmount, setMinAmount] = useState('0');
  const [maxAmount, setMaxAmount] = useState('0');
  const [dailyLimit, setDailyLimit] = useState('0');
  const [payInfoEnabled, setPayInfoEnabled] = useState(false);
  const [apiVersion, setApiVersion] = useState('');
  const [status, setStatus] = useState<number>(1);
  const [remark, setRemark] = useState('');
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [togglingId, setTogglingId] = useState<number | null>(null);

  const scopedMethods = useMemo(
    () =>
      paymentMethods.filter((m) =>
        scope === 'payin' ? Boolean(m.support_payin ?? true) : Boolean(m.support_payout ?? true),
      ),
    [paymentMethods, scope],
  );

  const loadProducts = useCallback(async () => {
    if (!merchantId) return;
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listAccessProducts(scope, {
        merchant_id: merchantId,
        status: statusFilter || undefined,
      });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户产品限额失败');
    } finally {
      setLoading(false);
    }
  }, [scope, merchantId, statusFilter]);

  useEffect(() => {
    resetPage();
  }, [scope, merchantId, statusFilter, resetPage]);

  useEffect(() => {
    void loadProducts();
  }, [loadProducts]);

  const openModal = (item?: AccessMerchantProductInfo) => {
    const initialMethod = item?.method_code ?? scopedMethods[0]?.method_code ?? '';
    const inDict = scopedMethods.some((m) => m.method_code === initialMethod);
    setEditingId(item?.id);
    setAppId(item?.app_id ?? 0);
    setMethodCode(initialMethod);
    setCustomMethodMode(Boolean(initialMethod && !inDict) || scopedMethods.length === 0);
    setCountryCode(item?.country_code ?? '');
    setCurrency(item?.currency || currencies[0] || 'USD');
    setMinAmount(item?.min_amount ?? '0');
    setMaxAmount(item?.max_amount ?? '0');
    setDailyLimit(item?.daily_limit ?? '0');
    setPayInfoEnabled(Boolean(item?.pay_info_enabled));
    setApiVersion(item?.api_version ?? '');
    setStatus(item?.status ?? 1);
    setRemark(item?.remark ?? '');
    setFormError('');
    setEditOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!methodCode.trim() || !currency.trim()) {
      setFormError('支付方式编码与交易币种不能为空');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      await adminApi.upsertAccessProduct(scope, {
        id: editingId,
        merchant_id: merchantId,
        app_id: appId,
        method_code: methodCode.trim().toUpperCase(),
        country_code: countryCode.trim().toUpperCase(),
        currency: currency.trim().toUpperCase(),
        min_amount: minAmount.trim() || '0',
        max_amount: maxAmount.trim() || '0',
        daily_limit: dailyLimit.trim() || '0',
        pay_info_enabled: scope === 'payin' ? payInfoEnabled : undefined,
        api_version: scope === 'payin' ? apiVersion.trim() : undefined,
        status,
        remark: remark.trim(),
      });
      setEditOpen(false);
      await loadProducts();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存商户产品失败');
    } finally {
      setSaving(false);
    }
  };

  const handleToggleStatus = async (item: AccessMerchantProductInfo) => {
    const nextStatus = (item.status ?? 1) === 1 ? 2 : 1;
    setTogglingId(item.id);
    setError('');
    try {
      await adminApi.upsertAccessProduct(scope, {
        id: item.id,
        merchant_id: merchantId,
        app_id: item.app_id ?? 0,
        method_code: item.method_code,
        country_code: item.country_code ?? '',
        currency: item.currency,
        min_amount: item.min_amount ?? '0',
        max_amount: item.max_amount ?? '0',
        daily_limit: item.daily_limit ?? '0',
        pay_info_enabled: scope === 'payin' ? Boolean(item.pay_info_enabled) : undefined,
        api_version: scope === 'payin' ? item.api_version ?? '' : undefined,
        status: nextStatus,
        remark: item.remark ?? '',
      });
      await loadProducts();
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换产品状态失败');
    } finally {
      setTogglingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <Select
            value={statusFilter}
            onChange={(e) => setStatusFilter(Number(e.target.value))}
            className="h-8 w-36 text-xs"
          >
            <option value={0}>全部状态</option>
            <option value={1}>启用</option>
            <option value={2}>禁用</option>
          </Select>
          <Button type="button" variant="secondary" size="sm" onClick={() => void loadProducts()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
          <span className="text-xs text-slate-500">
            0 表示不限制上限；单笔最大额与日交易上限共同约束商户交易入口。
          </span>
        </div>

        <Button type="button" size="sm" onClick={() => openModal()}>
          <Plus className="h-3.5 w-3.5" />
          开通{scope === 'payin' ? '代收' : '代付'}产品
        </Button>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">支付方式 / 国家 / 币种</th>
                <th className="px-4 py-3">应用维度</th>
                <th className="px-4 py-3">单笔限额 (Min ~ Max)</th>
                <th className="px-4 py-3">日交易上限</th>
                {scope === 'payin' && <th className="px-4 py-3">高级能力</th>}
                <th className="px-4 py-3">状态</th>
                <th className="px-4 py-3">更新时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={scope === 'payin' ? 8 : 7} className="px-4 py-10 text-center text-slate-500">
                    加载商户产品配置...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={scope === 'payin' ? 8 : 7} className="px-4 py-12 text-center text-slate-500">
                    <div className="flex flex-col items-center gap-2">
                      <Layers className="h-6 w-6 text-slate-300" />
                      <span>尚未为该商户开通{scope === 'payin' ? '代收' : '代付'}交易产品</span>
                    </div>
                  </td>
                </tr>
              ) : (
                pagedItems.map((item) => {
                  const st = item.status ?? 1;
                  const meta = RULE_STATUS_META[st] ?? { label: `状态 ${st}`, tone: 'slate' as const };
                  const maxStr = Number(item.max_amount || 0) > 0 ? item.max_amount : '不限';
                  const dailyStr = Number(item.daily_limit || 0) > 0 ? item.daily_limit : '不限';

                  return (
                    <tr key={item.id} className="hover:bg-slate-50/80 transition-colors">
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <Badge tone="indigo" className="font-mono">
                            {item.method_code}
                          </Badge>
                          <Badge tone="cyan" className="font-mono">
                            {item.currency}
                          </Badge>
                          <span className="text-xs text-slate-500">
                            {item.country_code ? item.country_code : '全球不限'}
                          </span>
                        </div>
                        {item.remark && <div className="text-xs text-slate-400 mt-1">{item.remark}</div>}
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-700">
                        {formatAppScopeLabel(item.app_id, apps)}
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-800">
                        {item.min_amount || '0'} ~ {maxStr}
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-800">{dailyStr}</td>
                      {scope === 'payin' && (
                        <td className="px-4 py-3 text-xs">
                          <div className="flex flex-wrap items-center gap-1">
                            {Boolean(item.pay_info_enabled) && <Badge tone="amber">返回脱敏卡号</Badge>}
                            {item.api_version && <Badge tone="slate">{item.api_version}</Badge>}
                            {!item.pay_info_enabled && !item.api_version && (
                              <span className="text-slate-400">默认标准</span>
                            )}
                          </div>
                        </td>
                      )}
                      <td className="px-4 py-3">
                        <Badge tone={meta.tone} dot>
                          {meta.label}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 text-xs font-mono text-slate-500">
                        {formatDateTime(item.updated_at)}
                      </td>
                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1.5">
                          <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            disabled={togglingId === item.id}
                            onClick={() => void handleToggleStatus(item)}
                          >
                            {st === 1 ? '禁用' : '启用'}
                          </Button>
                          <Button type="button" variant="ghost" size="sm" onClick={() => openModal(item)}>
                            <Pencil className="h-3.5 w-3.5" />
                            编辑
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
          unit="项产品配置"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      <Modal
        open={editOpen}
        onClose={() => !saving && setEditOpen(false)}
        size="lg"
        title={editingId ? `编辑${scope === 'payin' ? '代收' : '代付'}产品与限额` : `开通${scope === 'payin' ? '代收' : '代付'}产品`}
        subtitle={merchantLabel}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setEditOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="upsert-access-product-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : '保存产品配置'}
            </Button>
          </>
        }
      >
        <form id="upsert-access-product-form" onSubmit={handleSave} className="space-y-4">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div>
              <div className="flex items-center justify-between">
                <Label required>支付方式码</Label>
                {scopedMethods.length > 0 && (
                  <button
                    type="button"
                    onClick={() => setCustomMethodMode((v) => !v)}
                    className="text-[11px] text-sky-700 hover:underline mb-1 cursor-pointer"
                  >
                    {customMethodMode ? '从字典选择' : '手动输入编码'}
                  </button>
                )}
              </div>
              {customMethodMode ? (
                <Input
                  value={methodCode}
                  onChange={(e) => setMethodCode(e.target.value.toUpperCase())}
                  placeholder="例如：PIX / GCASH / CARD / BANK_TRANSFER"
                  className="font-mono uppercase"
                />
              ) : (
                <Select value={methodCode} onChange={(e) => setMethodCode(e.target.value)}>
                  {scopedMethods.map((m) => (
                    <option key={m.method_code} value={m.method_code}>
                      {m.method_code} · {m.name || m.category || ''}
                    </option>
                  ))}
                </Select>
              )}
            </div>

            <div>
              <Label required>交易币种</Label>
              <Select value={currency} onChange={(e) => setCurrency(e.target.value)}>
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>

            <div>
              <Label>适用国家码（留空表示全球不限）</Label>
              <Input
                value={countryCode}
                onChange={(e) => setCountryCode(e.target.value.toUpperCase())}
                placeholder="例如：BR / PH / US"
                maxLength={2}
                className="font-mono uppercase"
              />
            </div>

            <div>
              <Label>应用维度</Label>
              <Select value={appId} onChange={(e) => setAppId(Number(e.target.value))}>
                <option value={0}>商户全局默认 (app_id=0)</option>
                {apps.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.app_name} ({a.app_no})
                  </option>
                ))}
              </Select>
            </div>

            <div>
              <Label>单笔最小金额</Label>
              <Input
                value={minAmount}
                onChange={(e) => setMinAmount(e.target.value)}
                placeholder="0"
                className="font-mono"
              />
            </div>

            <div>
              <Label>单笔最大金额（0 不限）</Label>
              <Input
                value={maxAmount}
                onChange={(e) => setMaxAmount(e.target.value)}
                placeholder="0"
                className="font-mono"
              />
            </div>

            <div>
              <Label>日交易上限（0 不限）</Label>
              <Input
                value={dailyLimit}
                onChange={(e) => setDailyLimit(e.target.value)}
                placeholder="0"
                className="font-mono"
              />
            </div>

            <div>
              <Label>启停状态</Label>
              <Select value={status} onChange={(e) => setStatus(Number(e.target.value))}>
                <option value={1}>启用</option>
                <option value={2}>禁用</option>
              </Select>
            </div>

            {scope === 'payin' && (
              <>
                <div>
                  <Label>网关协议版本（可选）</Label>
                  <Input
                    value={apiVersion}
                    onChange={(e) => setApiVersion(e.target.value)}
                    placeholder="留空默认标准版"
                    className="font-mono"
                  />
                </div>
                <div className="flex items-end pb-1.5">
                  <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={payInfoEnabled}
                      onChange={(e) => setPayInfoEnabled(e.target.checked)}
                      className="h-4 w-4 accent-slate-900"
                    />
                    允许向商户返回脱敏付款人账号 / 卡信息
                  </label>
                </div>
              </>
            )}
          </div>

          <div>
            <Label>备注</Label>
            <Input value={remark} onChange={(e) => setRemark(e.target.value)} placeholder="配置说明或风控原因" />
          </div>
        </form>
      </Modal>
    </div>
  );
}
