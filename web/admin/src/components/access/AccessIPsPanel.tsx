import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Network, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react';
import {
  adminApi,
  type AccessMerchantIPInfo,
  type AccessScope,
  type MerchantAppInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, Modal, PaginationBar, Select, useClientPagination } from '@/components/ui';
import { formatAppScopeLabel, RULE_STATUS_META } from './constants';

export function AccessIPsPanel({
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
  const [items, setItems] = useState<AccessMerchantIPInfo[]>([]);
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
  const [ipAddr, setIpAddr] = useState('');
  const [status, setStatus] = useState<number>(1);
  const [remark, setRemark] = useState('');
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  // 删除确认弹窗
  const [deletingItem, setDeletingItem] = useState<AccessMerchantIPInfo | null>(null);
  const [busyId, setBusyId] = useState<number | null>(null);

  const loadIPs = useCallback(async () => {
    if (!merchantId) return;
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listAccessIPs(scope, {
        merchant_id: merchantId,
        status: statusFilter || undefined,
      });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载 API IP 白名单失败');
    } finally {
      setLoading(false);
    }
  }, [scope, merchantId, statusFilter]);

  useEffect(() => {
    resetPage();
  }, [scope, merchantId, statusFilter, resetPage]);

  useEffect(() => {
    void loadIPs();
  }, [loadIPs]);

  const openModal = (item?: AccessMerchantIPInfo) => {
    setEditingId(item?.id);
    setAppId(item?.app_id ?? 0);
    setIpAddr(item?.ip_addr ?? '');
    setStatus(item?.status ?? 1);
    setRemark(item?.remark ?? '');
    setFormError('');
    setEditOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!ipAddr.trim()) {
      setFormError('请输入单条 IPv4/IPv6 地址或 CIDR 网段');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      await adminApi.upsertAccessIP(scope, {
        id: editingId,
        merchant_id: merchantId,
        app_id: appId,
        ip_addr: ipAddr.trim(),
        status,
        remark: remark.trim(),
      });
      setEditOpen(false);
      await loadIPs();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存 IP 白名单失败');
    } finally {
      setSaving(false);
    }
  };

  const handleToggleStatus = async (item: AccessMerchantIPInfo) => {
    const nextStatus = (item.status ?? 1) === 1 ? 2 : 1;
    setBusyId(item.id);
    setError('');
    try {
      await adminApi.upsertAccessIP(scope, {
        id: item.id,
        merchant_id: merchantId,
        app_id: item.app_id ?? 0,
        ip_addr: item.ip_addr,
        status: nextStatus,
        remark: item.remark ?? '',
      });
      await loadIPs();
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换 IP 状态失败');
    } finally {
      setBusyId(null);
    }
  };

  const handleDelete = async () => {
    if (!deletingItem) return;
    setBusyId(deletingItem.id);
    setError('');
    try {
      await adminApi.deleteAccessIP(scope, deletingItem.id);
      setDeletingItem(null);
      await loadIPs();
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除 IP 白名单失败');
    } finally {
      setBusyId(null);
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
            <option value={2}>停用</option>
          </Select>
          <Button type="button" variant="secondary" size="sm" onClick={() => void loadIPs()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
          <span className="text-xs text-slate-500">
            未配置启用记录时不限制来源 IP；若同时存在应用级与全局级规则，优先匹配应用级。
          </span>
        </div>

        <Button type="button" size="sm" onClick={() => openModal()}>
          <Plus className="h-3.5 w-3.5" />
          新增白名单 IP
        </Button>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">IP / CIDR 网段</th>
                <th className="px-4 py-3">生效应用维度</th>
                <th className="px-4 py-3">状态</th>
                <th className="px-4 py-3">备注</th>
                <th className="px-4 py-3">更新时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-slate-500">
                    加载白名单中...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-slate-500">
                    <div className="flex flex-col items-center gap-2">
                      <Network className="h-6 w-6 text-slate-300" />
                      <span>暂无{scope === 'payin' ? '代收' : '代付'} API IP 白名单规则</span>
                    </div>
                  </td>
                </tr>
              ) : (
                pagedItems.map((item) => {
                  const st = item.status ?? 1;
                  const meta = RULE_STATUS_META[st] ?? { label: `状态 ${st}`, tone: 'slate' as const };
                  return (
                    <tr key={item.id} className="hover:bg-slate-50/80 transition-colors">
                      <td className="px-4 py-3 font-mono text-xs font-semibold text-slate-900">
                        {item.ip_addr}
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-700">
                        {formatAppScopeLabel(item.app_id, apps)}
                      </td>
                      <td className="px-4 py-3">
                        <Badge tone={meta.tone} dot>
                          {meta.label}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-600">{item.remark || '-'}</td>
                      <td className="px-4 py-3 text-xs font-mono text-slate-500">
                        {formatDateTime(item.updated_at)}
                      </td>
                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1.5">
                          <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            disabled={busyId === item.id}
                            onClick={() => void handleToggleStatus(item)}
                          >
                            {st === 1 ? '停用' : '启用'}
                          </Button>
                          <Button type="button" variant="ghost" size="sm" onClick={() => openModal(item)}>
                            <Pencil className="h-3.5 w-3.5" />
                            编辑
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => setDeletingItem(item)}
                            className="text-rose-600 hover:text-rose-700 hover:bg-rose-50"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                            删除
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
          unit="条白名单"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      <Modal
        open={editOpen}
        onClose={() => !saving && setEditOpen(false)}
        size="md"
        title={editingId ? '编辑白名单 IP' : '新增白名单 IP'}
        subtitle={`${merchantLabel} · ${scope === 'payin' ? '代收 PayIn' : '代付 PayOut'} 专属`}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setEditOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="upsert-access-ip-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : '保存规则'}
            </Button>
          </>
        }
      >
        <form id="upsert-access-ip-form" onSubmit={handleSave} className="space-y-3.5">
          {formError && <Alert tone="red">{formError}</Alert>}
          <div>
            <Label required>IPv4 / IPv6 或 CIDR 网段（单条）</Label>
            <Input
              value={ipAddr}
              onChange={(e) => setIpAddr(e.target.value)}
              placeholder="例如：203.0.113.10 或 10.20.0.0/16"
              className="font-mono"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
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
              <Label>状态</Label>
              <Select value={status} onChange={(e) => setStatus(Number(e.target.value))}>
                <option value={1}>启用</option>
                <option value={2}>停用</option>
              </Select>
            </div>
          </div>
          <div>
            <Label>备注</Label>
            <Input value={remark} onChange={(e) => setRemark(e.target.value)} placeholder="如：AWS 新加坡出口机房" />
          </div>
        </form>
      </Modal>

      <Modal
        open={deletingItem !== null}
        onClose={() => !busyId && setDeletingItem(null)}
        size="md"
        title="确认删除白名单 IP？"
        subtitle={deletingItem?.ip_addr}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setDeletingItem(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant="danger"
              size="sm"
              disabled={!deletingItem || busyId === deletingItem.id}
              onClick={() => void handleDelete()}
            >
              {busyId === deletingItem?.id ? '删除中...' : '确认删除'}
            </Button>
          </>
        }
      >
        <p className="text-sm text-slate-600">
          删除后网关将不再放行 <span className="font-mono font-semibold text-slate-900">{deletingItem?.ip_addr}</span> 对当前{scope === 'payin' ? '代收' : '代付'}域的 API 调用（若仍存在其他启用白名单）。
        </p>
      </Modal>
    </div>
  );
}
