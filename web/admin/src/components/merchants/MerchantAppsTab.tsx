import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { AppWindow, Check, Copy, Edit3, Globe, KeyRound, Plus } from 'lucide-react';
import { AccessKeysPanel } from '@/components/access/AccessKeysPanel';
import { adminApi, type AccessScope, type MerchantAppInfo, type MerchantInfo } from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Label,
  PaginationBar,
  Select,
  Textarea,
  useClientPagination,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { APP_STATUS_META, APP_TYPE_META, copyToClipboard } from './constants';
import type { CredentialDisplayItem } from './CredentialModal';

export function MerchantAppsTab({
  merchant,
  initialApps,
  onChanged,
  onShowCredential,
}: {
  merchant: MerchantInfo;
  initialApps: MerchantAppInfo[];
  onChanged: () => Promise<void> | void;
  onShowCredential?: (payload: { title: string; subtitle?: string; items: CredentialDisplayItem[] }) => void;
}) {
  const [apps, setApps] = useState<MerchantAppInfo[]>(initialApps);
  const [keyScope, setKeyScope] = useState<AccessScope>();
  const [statusFilter, setStatusFilter] = useState<number>(0);
  const {
    page,
    pageSize,
    total,
    pageItems: pagedApps,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(apps, 10);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [copiedAppNo, setCopiedAppNo] = useState('');

  // 新增 / 编辑表单
  const [formOpen, setFormOpen] = useState(false);
  const [editingApp, setEditingApp] = useState<MerchantAppInfo | null>(null);
  const [appNo, setAppNo] = useState('');
  const [appName, setAppName] = useState('');
  const [appType, setAppType] = useState<number>(1);
  const [domain, setDomain] = useState('');
  const [mcc, setMcc] = useState('');
  const [billingDescriptor, setBillingDescriptor] = useState('');
  const [status, setStatus] = useState<number>(1);
  const [remark, setRemark] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (statusFilter === 0) setApps(initialApps);
  }, [initialApps, statusFilter]);

  const loadApps = useCallback(
    async (targetStatus: number) => {
      setLoading(true);
      setError('');
      try {
        const res = await adminApi.listMerchantApps(merchant.id, {
          status: targetStatus || undefined,
        });
        setApps(res.items ?? []);
      } catch (err) {
        setError(err instanceof Error ? err.message : '加载商户应用列表失败');
      } finally {
        setLoading(false);
      }
    },
    [merchant.id],
  );

  const handleFilterChange = (next: number) => {
    setStatusFilter(next);
    resetPage();
    void loadApps(next);
  };

  const openCreate = () => {
    setEditingApp(null);
    setAppNo('');
    setAppName('');
    setAppType(1);
    setDomain('');
    setMcc('');
    setBillingDescriptor('');
    setStatus(1);
    setRemark('');
    setFormOpen(true);
    setError('');
    setNotice('');
  };

  const openEdit = (app: MerchantAppInfo) => {
    setEditingApp(app);
    setAppNo(app.app_no);
    setAppName(app.app_name);
    setAppType(app.app_type ?? 1);
    setDomain(app.domain || '');
    setMcc(app.mcc || '');
    setBillingDescriptor(app.billing_descriptor || '');
    setStatus(app.status ?? 1);
    setRemark(app.remark || '');
    setFormOpen(true);
    setError('');
    setNotice('');
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');

    if (!appName.trim()) {
      setError('请填写应用 / 站点名称');
      return;
    }
    const cleanMCC = mcc.trim();
    if (cleanMCC && !/^\d{4}$/.test(cleanMCC)) {
      setError('MCC 必须为 4 位纯数字（如 5999）');
      return;
    }

    setSaving(true);
    try {
      await adminApi.upsertMerchantApp(merchant.id, {
        id: editingApp?.id ?? 0,
        app_no: editingApp ? editingApp.app_no : appNo.trim() ? appNo.trim().toUpperCase() : undefined,
        app_name: appName.trim(),
        app_type: appType,
        domain: domain.trim(),
        mcc: cleanMCC,
        billing_descriptor: billingDescriptor.trim(),
        status,
        remark: remark.trim(),
      });
      setFormOpen(false);
      setEditingApp(null);
      setNotice(editingApp ? '应用配置已更新' : '新应用 / 站点已创建');
      await loadApps(statusFilter);
      await onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存商户应用失败');
    } finally {
      setSaving(false);
    }
  };

  const handleCopyAppNo = async (no: string) => {
    const ok = await copyToClipboard(no);
    if (ok) {
      setCopiedAppNo(no);
      window.setTimeout(() => {
        setCopiedAppNo((prev) => (prev === no ? '' : prev));
      }, 1500);
    }
  };

  return (
    <div className="space-y-apple-md">
      <div className="flex flex-wrap items-center justify-between gap-apple-xs">
        <div className="inline-flex rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-apple-xxs">
          {[
            { value: 0, label: '全部应用' },
            { value: 1, label: '正常' },
            { value: 3, label: '审核中' },
            { value: 2, label: '禁用' },
          ].map((opt) => (
            <button
              key={opt.value}
              type="button"
              onClick={() => handleFilterChange(opt.value)}
              className={cn(
                'px-apple-xs py-apple-xxs rounded-apple-sm text-apple-fine-print font-semibold transition-colors cursor-pointer',
                statusFilter === opt.value
                  ? 'bg-apple-canvas text-apple-ink'
                  : 'text-apple-ink-muted-80 hover:text-apple-ink',
              )}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <Button size="sm" onClick={openCreate}>
          <Plus className="h-apple-sm w-apple-sm" />
          新增应用 / 站点
        </Button>
      </div>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      {formOpen && (
        <Card className="p-apple-md border-apple-hairline bg-apple-surface-pearl">
          <div className="flex items-center justify-between border-b border-apple-divider-soft pb-apple-xs mb-apple-sm">
            <span className="text-apple-fine-print font-semibold text-apple-ink">
              {editingApp ? `编辑应用 · ${editingApp.app_no}` : '新增商户应用 / 独立站'}
            </span>
            <Badge tone={editingApp ? 'amber' : 'cyan'}>
              {editingApp ? 'app_no 不可修改' : 'app_no 留空自动生成'}
            </Badge>
          </div>
          <form onSubmit={handleSubmit} className="grid grid-cols-1 sm:grid-cols-3 gap-apple-sm">
            <div>
              <Label>应用编号 (app_no)</Label>
              <Input
                disabled={Boolean(editingApp)}
                placeholder="留空自动生成如 APP..."
                value={appNo}
                onChange={(e) => setAppNo(e.target.value.toUpperCase())}
                className="font-mono uppercase h-apple-xl text-apple-fine-print"
              />
            </div>

            <div>
              <Label required>应用 / 站点名称</Label>
              <Input
                required
                placeholder="如 Brazil Mall Web"
                value={appName}
                onChange={(e) => setAppName(e.target.value)}
                className="h-apple-xl text-apple-fine-print"
              />
            </div>

            <div>
              <Label>应用类型</Label>
              <Select
                value={appType}
                onChange={(e) => setAppType(Number(e.target.value))}
                className="h-apple-xl text-apple-fine-print"
              >
                <option value={1}>Web 独立站</option>
                <option value={2}>iOS App</option>
                <option value={3}>Android App</option>
                <option value={4}>API 直连</option>
              </Select>
            </div>

            <div>
              <Label>站点域名 / 包名</Label>
              <Input
                placeholder="https://shop.example.com"
                value={domain}
                onChange={(e) => setDomain(e.target.value)}
                className="h-apple-xl text-apple-fine-print font-mono"
              />
            </div>

            <div>
              <Label>MCC 行业码 (4 位数字)</Label>
              <Input
                placeholder="如 5999"
                maxLength={4}
                value={mcc}
                onChange={(e) => setMcc(e.target.value)}
                className="h-apple-xl text-apple-fine-print font-mono"
              />
            </div>

            <div>
              <Label>状态</Label>
              <Select
                value={status}
                onChange={(e) => setStatus(Number(e.target.value))}
                className="h-apple-xl text-apple-fine-print"
              >
                <option value={1}>正常</option>
                <option value={3}>审核中</option>
                <option value={2}>禁用</option>
              </Select>
            </div>

            <div className="sm:col-span-3">
              <Label>账单描述符 (Billing Descriptor，国际卡使用)</Label>
              <Input
                placeholder="如 ACME*DIGITALSHOP"
                value={billingDescriptor}
                onChange={(e) => setBillingDescriptor(e.target.value)}
                className="h-apple-xl text-apple-fine-print font-mono"
              />
            </div>

            <div className="sm:col-span-3">
              <Label>备注</Label>
              <Textarea
                rows={2}
                placeholder="站点用途、上线审核说明等"
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                className="text-apple-fine-print"
              />
            </div>

            <div className="sm:col-span-3 flex justify-end gap-apple-xs">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => {
                  setFormOpen(false);
                  setEditingApp(null);
                }}
                disabled={saving}
              >
                取消
              </Button>
              <Button type="submit" size="sm" disabled={saving}>
                {saving ? '保存中...' : editingApp ? '保存修改' : '确认创建'}
              </Button>
            </div>
          </form>
        </Card>
      )}

      {loading ? (
        <Card className="p-apple-xl text-center text-apple-fine-print text-apple-ink-muted-80">加载应用列表中...</Card>
      ) : apps.length === 0 ? (
        <Card className="p-apple-xl text-center text-apple-fine-print text-apple-ink-muted-80 flex flex-col items-center gap-apple-xs">
          <AppWindow className="h-apple-lg w-apple-lg text-apple-ink-muted-48" />
          <span>暂无应用或站点记录</span>
        </Card>
      ) : (
        <div className="space-y-apple-xs">
          {pagedApps.map((app) => {
            const tp = APP_TYPE_META[app.app_type ?? 1] ?? {
              label: `类型 ${app.app_type}`,
              tone: 'slate' as const,
            };
            const st = APP_STATUS_META[app.status ?? 1] ?? {
              label: `状态 ${app.status}`,
              tone: 'slate' as const,
            };

            return (
              <Card
                key={app.id}
                className="p-apple-sm hover:border-apple-hairline transition-colors flex flex-col sm:flex-row sm:items-center justify-between gap-apple-sm"
              >
                <div className="space-y-apple-xxs min-w-0">
                  <div className="flex flex-wrap items-center gap-apple-xs">
                    <span className="font-mono text-apple-fine-print font-semibold text-sky-700 bg-sky-50 px-apple-xs py-apple-xxs rounded-apple-xs border border-sky-100 inline-flex items-center gap-apple-xxs">
                      {app.app_no}
                      <button
                        type="button"
                        onClick={() => void handleCopyAppNo(app.app_no)}
                        className="text-sky-600 hover:text-sky-900 cursor-pointer"
                        title="复制 app_no"
                      >
                        {copiedAppNo === app.app_no ? (
                          <Check className="h-apple-sm w-apple-sm text-emerald-600" />
                        ) : (
                          <Copy className="h-apple-sm w-apple-sm" />
                        )}
                      </button>
                    </span>
                    <span className="text-apple-caption font-semibold text-apple-ink truncate">
                      {app.app_name}
                    </span>
                    <Badge tone={tp.tone}>{tp.label}</Badge>
                    <Badge tone={st.tone} dot>
                      {st.label}
                    </Badge>
                  </div>

                  <div className="flex flex-wrap items-center gap-x-apple-md gap-y-apple-xxs text-apple-fine-print text-apple-ink-muted-80">
                    {app.domain && (
                      <span className="inline-flex items-center gap-apple-xxs font-mono text-apple-ink-muted-80">
                        <Globe className="h-apple-sm w-apple-sm text-apple-ink-muted-48" />
                        {app.domain}
                      </span>
                    )}
                    {app.mcc && <span className="font-mono">MCC: {app.mcc}</span>}
                    {app.billing_descriptor && (
                      <span className="font-mono">Descriptor: {app.billing_descriptor}</span>
                    )}
                  </div>

                  {(app.remark || app.updated_at) && (
                    <div className="flex flex-wrap items-center gap-x-apple-sm text-apple-fine-print text-apple-ink-muted-48">
                      {app.remark && <span>备注：{app.remark}</span>}
                      {app.updated_at && (
                        <span className="font-mono">更新：{formatDateTime(app.updated_at)}</span>
                      )}
                    </div>
                  )}
                </div>

                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => openEdit(app)}
                  className="shrink-0"
                >
                  <Edit3 className="h-apple-sm w-apple-sm" />
                  编辑
                </Button>
              </Card>
            );
          })}
          <PaginationBar
            total={total}
            page={page}
            pageSize={pageSize}
            loading={loading}
            unit="个应用"
            onPageChange={setPage}
            onPageSizeChange={setPageSize}
            className="rounded-apple-lg border border-apple-divider-soft"
          />
        </div>
      )}
      {onShowCredential && (
        <Card className="space-y-apple-sm p-apple-md">
          <div className="flex flex-wrap items-center justify-between gap-apple-sm">
            <div className="space-y-apple-xxs">
              <h2 className="flex items-center gap-apple-xs text-apple-body font-semibold">
                <KeyRound className="size-apple-md" aria-hidden="true" />应用 API 密钥
              </h2>
              <p className="text-apple-caption text-apple-ink-muted-80">代收与代付的密钥分别管理，签发时可选择应用范围。</p>
            </div>
            <div className="flex flex-wrap gap-apple-xs">
              {(['payin', 'payout'] as const).map((scope) => (
                <Button key={scope} type="button" size="sm" variant={keyScope === scope ? 'primary' : 'secondary'}
                  aria-expanded={keyScope === scope} onClick={() => setKeyScope((previous) => previous === scope ? undefined : scope)}>
                  {scope === 'payin' ? '代收密钥' : '代付密钥'}
                </Button>
              ))}
            </div>
          </div>
          {keyScope && <AccessKeysPanel key={keyScope} scope={keyScope} merchantId={merchant.id}
            merchantLabel={merchant.merchant_name} apps={initialApps} onShowCredential={onShowCredential} />}
        </Card>
      )}
    </div>
  );
}
