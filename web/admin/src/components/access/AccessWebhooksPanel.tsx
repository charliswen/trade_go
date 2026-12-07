import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Pencil, Plus, RefreshCw, Webhook } from 'lucide-react';
import {
  adminApi,
  type AccessMerchantWebhookInfo,
  type AccessScope,
  type MerchantAppInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, Modal, PaginationBar, Select, useClientPagination } from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  formatAppScopeLabel,
  getWebhookEventOptions,
  RULE_STATUS_META,
  WEBHOOK_VERIFY_META,
} from './constants';

export function AccessWebhooksPanel({
  scope,
  merchantId,
  merchantLabel,
  apps,
}: {
  scope: AccessScope;
  merchantId: number;
  merchantLabel: string;
  apps: MerchantAppInfo[];
}) {
  const [items, setItems] = useState<AccessMerchantWebhookInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const {
    page,
    pageSize,
    total,
    pageItems: pagedItems,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(items, 20);

  // 编辑 / 新增弹窗
  const [editOpen, setEditOpen] = useState(false);
  const [appId, setAppId] = useState<number>(0);
  const [notifyUrl, setNotifyUrl] = useState('');
  const [returnUrl, setReturnUrl] = useState('');
  const [selectedEvents, setSelectedEvents] = useState<string[]>([]);
  const [status, setStatus] = useState<number>(1);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const eventOptions = getWebhookEventOptions(scope);

  const loadWebhooks = useCallback(async () => {
    if (!merchantId) return;
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listAccessWebhooks(scope, { merchant_id: merchantId });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载 Webhook 配置失败');
    } finally {
      setLoading(false);
    }
  }, [scope, merchantId]);

  useEffect(() => {
    resetPage();
  }, [scope, merchantId, resetPage]);

  useEffect(() => {
    void loadWebhooks();
  }, [loadWebhooks]);

  const openModal = (item?: AccessMerchantWebhookInfo) => {
    const defaultEvents = eventOptions.map((ev) => ev.code);
    const parsed = item?.subscribe_events
      ? item.subscribe_events
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean)
      : defaultEvents;
    setAppId(item?.app_id ?? 0);
    setNotifyUrl(item?.notify_url ?? '');
    setReturnUrl(item?.return_url ?? '');
    setSelectedEvents(parsed);
    setStatus(item?.status ?? 1);
    setFormError('');
    setEditOpen(true);
  };

  const toggleEvent = (code: string) => {
    setSelectedEvents((prev) =>
      prev.includes(code) ? prev.filter((x) => x !== code) : [...prev, code],
    );
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (status === 1 && !notifyUrl.trim()) {
      setFormError('启用状态必须填写回调 URL (notify_url)');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      await adminApi.upsertAccessWebhook(scope, {
        merchant_id: merchantId,
        app_id: appId,
        notify_url: notifyUrl.trim(),
        return_url: scope === 'payin' ? returnUrl.trim() : undefined,
        subscribe_events: selectedEvents.join(','),
        status,
      });
      setEditOpen(false);
      await loadWebhooks();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存 Webhook 配置失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-4">
      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5 text-xs text-slate-600">
          <Button type="button" variant="secondary" size="sm" onClick={() => void loadWebhooks()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
          <span>
            按 <span className="font-mono">(merchant_id, app_id)</span> 唯一生效；修改回调地址后将自动重置验通状态。
          </span>
        </div>

        <Button type="button" size="sm" onClick={() => openModal()}>
          <Plus className="h-3.5 w-3.5" />
          配置回调地址
        </Button>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">应用维度</th>
                <th className="px-4 py-3">异步回调地址 (notify_url)</th>
                {scope === 'payin' && <th className="px-4 py-3">同步跳转地址 (return_url)</th>}
                <th className="px-4 py-3">订阅事件</th>
                <th className="px-4 py-3">状态 / 验通</th>
                <th className="px-4 py-3">更新时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={scope === 'payin' ? 7 : 6} className="px-4 py-10 text-center text-slate-500">
                    加载 Webhook 配置...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={scope === 'payin' ? 7 : 6} className="px-4 py-12 text-center text-slate-500">
                    <div className="flex flex-col items-center gap-2">
                      <Webhook className="h-6 w-6 text-slate-300" />
                      <span>暂无{scope === 'payin' ? '代收' : '代付'} Webhook 回调配置</span>
                    </div>
                  </td>
                </tr>
              ) : (
                pagedItems.map((item) => {
                  const stMeta = RULE_STATUS_META[item.status ?? 1] ?? {
                    label: `状态 ${item.status}`,
                    tone: 'slate' as const,
                  };
                  const verifyMeta = WEBHOOK_VERIFY_META[item.verify_status ?? 0] ?? {
                    label: '未测试',
                    tone: 'slate' as const,
                  };
                  const evs = (item.subscribe_events ?? '')
                    .split(',')
                    .map((s) => s.trim())
                    .filter(Boolean);

                  return (
                    <tr key={item.id} className="hover:bg-slate-50/80 transition-colors">
                      <td className="px-4 py-3 text-xs text-slate-700 whitespace-nowrap">
                        {formatAppScopeLabel(item.app_id, apps)}
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-900 break-all max-w-xs">
                        {item.notify_url || '-'}
                      </td>
                      {scope === 'payin' && (
                        <td className="px-4 py-3 font-mono text-xs text-slate-600 break-all max-w-xs">
                          {item.return_url || '-'}
                        </td>
                      )}
                      <td className="px-4 py-3">
                        <div className="flex flex-wrap gap-1">
                          {evs.map((ev) => (
                            <Badge key={ev} tone="slate" className="text-[11px]">
                              {ev}
                            </Badge>
                          ))}
                        </div>
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        <div className="flex items-center gap-1.5">
                          <Badge tone={stMeta.tone} dot>
                            {stMeta.label}
                          </Badge>
                          <Badge tone={verifyMeta.tone}>{verifyMeta.label}</Badge>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-xs font-mono text-slate-500 whitespace-nowrap">
                        {formatDateTime(item.updated_at)}
                      </td>
                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        <Button type="button" variant="secondary" size="sm" onClick={() => openModal(item)}>
                          <Pencil className="h-3.5 w-3.5" />
                          编辑
                        </Button>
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
          unit="条回调配置"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      <Modal
        open={editOpen}
        onClose={() => !saving && setEditOpen(false)}
        size="lg"
        title={`配置${scope === 'payin' ? '代收 (PayIn)' : '代付 (PayOut)'} Webhook`}
        subtitle={merchantLabel}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setEditOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="upsert-access-webhook-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : '保存 Webhook'}
            </Button>
          </>
        }
      >
        <form id="upsert-access-webhook-form" onSubmit={handleSave} className="space-y-4">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div>
              <Label>生效应用维度</Label>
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
              <Label>启停状态</Label>
              <Select value={status} onChange={(e) => setStatus(Number(e.target.value))}>
                <option value={1}>启用（正常投递通知）</option>
                <option value={2}>停用（暂停新建回调任务）</option>
              </Select>
            </div>
          </div>

          <div>
            <Label required={status === 1}>异步回调通知地址 (notify_url，生产环境须 HTTPS)</Label>
            <Input
              value={notifyUrl}
              onChange={(e) => setNotifyUrl(e.target.value)}
              placeholder="https://merchant.example.com/webhooks/trade"
              className="font-mono"
            />
          </div>

          {scope === 'payin' && (
            <div>
              <Label>默认同步跳转地址 (return_url，可选兜底)</Label>
              <Input
                value={returnUrl}
                onChange={(e) => setReturnUrl(e.target.value)}
                placeholder="https://merchant.example.com/checkout/result"
                className="font-mono"
              />
            </div>
          )}

          <div>
            <Label>订阅通知事件</Label>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {eventOptions.map((ev) => {
                const checked = selectedEvents.includes(ev.code);
                return (
                  <label
                    key={ev.code}
                    className={cn(
                      'flex items-center gap-2 rounded-lg border px-3 py-2 text-xs cursor-pointer transition-colors',
                      checked
                        ? 'border-slate-900 bg-slate-50 text-slate-900 font-medium'
                        : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50',
                    )}
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => toggleEvent(ev.code)}
                      className="h-3.5 w-3.5 accent-slate-900"
                    />
                    <span>{ev.label}</span>
                  </label>
                );
              })}
            </div>
          </div>
        </form>
      </Modal>
    </div>
  );
}
