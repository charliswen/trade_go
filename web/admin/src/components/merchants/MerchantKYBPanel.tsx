import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  CheckCircle2,
  Edit3,
  Plus,
  RefreshCw,
  Search,
  ShieldCheck,
  XCircle,
} from 'lucide-react';
import {
  adminApi,
  type MerchantInfo,
  type MerchantKYBInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  Input,
  Label,
  Modal,
  PaginationBar,
  Select,
  Textarea,
} from '@/components/ui';
import { ENTITY_TYPE_META, KYB_STATUS_META } from './constants';

interface KYBFormState {
  merchant_id: number;
  legal_name: string;
  dba_name: string;
  entity_type: number;
  reg_country: string;
  reg_no: string;
  tax_id: string;
  mcc: string;
  website_url: string;
  reg_address: string;
  contact_name: string;
  contact_email: string;
  ubo_info: string;
  documents: string;
  submit_for_review: boolean;
}

const EMPTY_KYB_FORM: KYBFormState = {
  merchant_id: 0,
  legal_name: '',
  dba_name: '',
  entity_type: 1,
  reg_country: 'BR',
  reg_no: '',
  tax_id: '',
  mcc: '',
  website_url: '',
  reg_address: '',
  contact_name: '',
  contact_email: '',
  ubo_info: '[]',
  documents: '{}',
  submit_for_review: true,
};

export function MerchantKYBPanel({
  merchants,
  initialMerchantId,
  refreshKey,
}: {
  merchants: MerchantInfo[];
  initialMerchantId?: number;
  refreshKey?: number;
}) {
  const [items, setItems] = useState<MerchantKYBInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [statusFilter, setStatusFilter] = useState<string>('');
  const [countryFilter, setCountryFilter] = useState('');
  const [keyword, setKeyword] = useState('');
  const [merchantFilter, setMerchantFilter] = useState<string>(
    initialMerchantId ? String(initialMerchantId) : '',
  );
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 编辑 / 补录 KYB
  const [editOpen, setEditOpen] = useState(false);
  const [form, setForm] = useState<KYBFormState>(EMPTY_KYB_FORM);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState('');

  // 审核 KYB
  const [reviewTarget, setReviewTarget] = useState<MerchantKYBInfo | null>(null);
  const [reviewStatus, setReviewStatus] = useState<number>(2);
  const [rejectReason, setRejectReason] = useState('');
  const [reviewing, setReviewing] = useState(false);
  const [reviewError, setReviewError] = useState('');

  useEffect(() => {
    if (initialMerchantId && initialMerchantId > 0) {
      setMerchantFilter(String(initialMerchantId));
      setPage(1);
    }
  }, [initialMerchantId]);

  const loadList = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listMerchantKYBs({
        page,
        page_size: pageSize,
        merchant_id: merchantFilter ? Number(merchantFilter) : undefined,
        kyb_status: statusFilter !== '' ? Number(statusFilter) : undefined,
        reg_country: countryFilter.trim().toUpperCase() || undefined,
        keyword: keyword.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载 KYB 审核列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, merchantFilter, statusFilter, countryFilter, keyword]);

  useEffect(() => {
    void loadList();
  }, [loadList, refreshKey]);

  const openCreateOrEdit = (row?: MerchantKYBInfo) => {
    setSaveError('');
    if (row) {
      setForm({
        merchant_id: row.merchant_id,
        legal_name: row.legal_name || '',
        dba_name: row.dba_name || '',
        entity_type: row.entity_type || 1,
        reg_country: row.reg_country || 'BR',
        reg_no: row.reg_no || '',
        tax_id: row.tax_id || '',
        mcc: row.mcc || '',
        website_url: row.website_url || '',
        reg_address: row.reg_address || '',
        contact_name: row.contact_name || '',
        contact_email: row.contact_email || '',
        ubo_info: row.ubo_info || '[]',
        documents: row.documents || '{}',
        submit_for_review: (row.kyb_status ?? 0) === 0 || (row.kyb_status ?? 0) === 3,
      });
    } else {
      const defaultMid = merchantFilter ? Number(merchantFilter) : merchants[0]?.id ?? 0;
      setForm({
        ...EMPTY_KYB_FORM,
        merchant_id: defaultMid,
      });
    }
    setEditOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaveError('');
    if (!form.merchant_id) {
      setSaveError('请选择目标商户');
      return;
    }
    if (!form.legal_name.trim()) {
      setSaveError('请填写企业法定名称');
      return;
    }
    setSaving(true);
    try {
      await adminApi.upsertMerchantKYB(form.merchant_id, {
        legal_name: form.legal_name.trim(),
        dba_name: form.dba_name.trim() || undefined,
        entity_type: form.entity_type,
        reg_country: form.reg_country.trim().toUpperCase() || undefined,
        reg_no: form.reg_no.trim() || undefined,
        tax_id: form.tax_id.trim() || undefined,
        mcc: form.mcc.trim() || undefined,
        website_url: form.website_url.trim() || undefined,
        reg_address: form.reg_address.trim() || undefined,
        contact_name: form.contact_name.trim() || undefined,
        contact_email: form.contact_email.trim() || undefined,
        ubo_info: form.ubo_info.trim() || undefined,
        documents: form.documents.trim() || undefined,
        submit_for_review: form.submit_for_review,
      });
      setEditOpen(false);
      setNotice('KYB 资质档案已保存');
      await loadList();
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : '保存 KYB 资质失败');
    } finally {
      setSaving(false);
    }
  };

  const openReview = (row: MerchantKYBInfo, presetStatus = 2) => {
    setReviewTarget(row);
    setReviewStatus(presetStatus);
    setRejectReason(row.reject_reason || '');
    setReviewError('');
  };

  const handleConfirmReview = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!reviewTarget) return;
    setReviewError('');
    if (reviewStatus === 3 && !rejectReason.trim()) {
      setReviewError('驳回 KYB 时必须填写驳回原因');
      return;
    }
    setReviewing(true);
    try {
      await adminApi.reviewMerchantKYB(reviewTarget.merchant_id, {
        target_status: reviewStatus,
        reject_reason: reviewReasonOrEmpty(reviewStatus, rejectReason),
      });
      setReviewTarget(null);
      setNotice(`已更新商户 ${reviewTarget.merchant_no || reviewTarget.merchant_id} 的 KYB 审核状态`);
      await loadList();
    } catch (err) {
      setReviewError(err instanceof Error ? err.message : 'KYB 审核提交失败');
    } finally {
      setReviewing(false);
    }
  };

  return (
    <div className="space-y-4">
      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <Card className="p-4">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-wrap items-end gap-2.5 flex-1 min-w-[260px]">
            <div className="w-56">
              <Label>关键词检索</Label>
              <div className="relative">
                <Search className="h-3.5 w-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                <Input
                  value={keyword}
                  onChange={(e) => {
                    setKeyword(e.target.value);
                    setPage(1);
                  }}
                  placeholder="商户号 / 法定名称 / 注册号"
                  className="pl-8"
                />
              </div>
            </div>

            <div className="w-40">
              <Label>指定商户</Label>
              <Select
                value={merchantFilter}
                onChange={(e) => {
                  setMerchantFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">全部商户</option>
                {merchants.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.merchant_no} · {m.merchant_name}
                  </option>
                ))}
              </Select>
            </div>

            <div className="w-32">
              <Label>KYB 状态</Label>
              <Select
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">全部状态</option>
                <option value="0">待提交</option>
                <option value="1">审核中</option>
                <option value="2">已通过</option>
                <option value="3">已驳回</option>
                <option value="4">待复审</option>
              </Select>
            </div>

            <div className="w-44">
              <Label>注册国家</Label>
              <CountrySelect
                value={countryFilter}
                emptyLabel="全部国家 / 地区"
                extraCodes={items.map((r) => r.reg_country)}
                onChange={(v) => {
                  setCountryFilter(v);
                  setPage(1);
                }}
              />
            </div>
          </div>

          <div className="flex items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => void loadList()} disabled={loading}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={() => openCreateOrEdit()}>
              <Plus className="h-3.5 w-3.5" />
              补录 / 录入 KYB
            </Button>
          </div>
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-slate-200 text-xs">
            <thead className="bg-slate-50 text-slate-600 font-medium">
              <tr>
                <th className="px-4 py-3 text-left">商户</th>
                <th className="px-4 py-3 text-left">企业法定名称 / DBA</th>
                <th className="px-4 py-3 text-left">国家 / MCC / 注册号</th>
                <th className="px-4 py-3 text-left">状态与审核说明</th>
                <th className="px-4 py-3 text-left">更新时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 bg-white">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-slate-400">
                    {loading ? '正在加载 KYB 档案...' : '暂无 KYB 档案，可点击右上角为商户录入企业合规资质'}
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const st = row.kyb_status ?? 0;
                  const meta = KYB_STATUS_META[st] ?? { label: `状态${st}`, tone: 'slate' as const };
                  return (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      <td className="px-4 py-3">
                        <div className="font-mono font-semibold text-slate-900">
                          {row.merchant_no || `#${row.merchant_id}`}
                        </div>
                        <div className="text-slate-500">{row.merchant_name || '-'}</div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-medium text-slate-900">{row.legal_name}</div>
                        <div className="text-slate-500">
                          {row.dba_name ? `DBA: ${row.dba_name} · ` : ''}
                          {ENTITY_TYPE_META[row.entity_type ?? 1] || '企业'}
                        </div>
                      </td>
                      <td className="px-4 py-3 font-mono text-slate-700">
                        <div>
                          {row.reg_country || '-'} · MCC {row.mcc || '-'}
                        </div>
                        <div className="text-[11px] text-slate-500">注册号：{row.reg_no || '-'}</div>
                      </td>
                      <td className="px-4 py-3">
                        <Badge tone={meta.tone} dot>
                          {meta.label}
                        </Badge>
                        {row.reject_reason && (
                          <div className="text-[11px] text-rose-600 mt-1 max-w-[240px] truncate" title={row.reject_reason}>
                            驳回：{row.reject_reason}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3 font-mono text-slate-500">
                        <div>{formatDateTime(row.updated_at)}</div>
                        {row.reviewed_at && (
                          <div className="text-[11px] text-slate-400">
                            审：{formatDateTime(row.reviewed_at)}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <div className="inline-flex items-center gap-1.5">
                          <Button type="button" variant="ghost" size="sm" onClick={() => openCreateOrEdit(row)}>
                            <Edit3 className="h-3.5 w-3.5" />
                            编辑
                          </Button>
                          <Button type="button" variant="secondary" size="sm" onClick={() => openReview(row, 2)}>
                            <ShieldCheck className="h-3.5 w-3.5" />
                            审核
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
          unit="份 KYB 档案"
          onPageChange={setPage}
          onPageSizeChange={(s) => {
            setPageSize(s);
            setPage(1);
          }}
        />
      </Card>

      <Modal
        open={editOpen}
        onClose={() => setEditOpen(false)}
        size="lg"
        title="录入 / 编辑商户 KYB 合规资质"
        subtitle="维护企业法定主体、税号、MCC 行业码、官网及 UBO 实控人结构"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setEditOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="kyb-upsert-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : '保存资质档案'}
            </Button>
          </>
        }
      >
        <form id="kyb-upsert-form" onSubmit={handleSave} className="space-y-4">
          {saveError && <Alert tone="red">{saveError}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label required>目标商户</Label>
              <Select
                value={form.merchant_id || ''}
                onChange={(e) => setForm((f) => ({ ...f, merchant_id: Number(e.target.value) }))}
              >
                <option value="">请选择商户</option>
                {merchants.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.merchant_no} · {m.merchant_name}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>主体类型</Label>
              <Select
                value={form.entity_type}
                onChange={(e) => setForm((f) => ({ ...f, entity_type: Number(e.target.value) }))}
              >
                <option value={1}>有限责任公司 (LLC / Ltd)</option>
                <option value={2}>股份有限公司 (Corp)</option>
                <option value={3}>个体 / 独资企业</option>
              </Select>
            </div>
            <div>
              <Label required>企业法定名称</Label>
              <Input
                value={form.legal_name}
                onChange={(e) => setForm((f) => ({ ...f, legal_name: e.target.value }))}
                placeholder="如 Acme Payments Tecnologia Ltda."
              />
            </div>
            <div>
              <Label>经营名称 (DBA)</Label>
              <Input
                value={form.dba_name}
                onChange={(e) => setForm((f) => ({ ...f, dba_name: e.target.value }))}
                placeholder="品牌展示名称"
              />
            </div>
            <div>
              <Label>注册国家 (ISO-2)</Label>
              <CountrySelect
                value={form.reg_country}
                emptyLabel="请选择国家 / 地区"
                onChange={(v) => setForm((f) => ({ ...f, reg_country: v }))}
              />
            </div>
            <div>
              <Label>MCC 行业码 (4 位数字)</Label>
              <Input
                value={form.mcc}
                onChange={(e) => setForm((f) => ({ ...f, mcc: e.target.value }))}
                maxLength={4}
                placeholder="如 5999"
                className="font-mono"
              />
            </div>
            <div>
              <Label>企业注册号</Label>
              <Input
                value={form.reg_no}
                onChange={(e) => setForm((f) => ({ ...f, reg_no: e.target.value }))}
                className="font-mono"
              />
            </div>
            <div>
              <Label>税务识别号 (Tax ID)</Label>
              <Input
                value={form.tax_id}
                onChange={(e) => setForm((f) => ({ ...f, tax_id: e.target.value }))}
                className="font-mono"
              />
            </div>
            <div>
              <Label>商户官网</Label>
              <Input
                value={form.website_url}
                onChange={(e) => setForm((f) => ({ ...f, website_url: e.target.value }))}
                placeholder="https://example.com"
              />
            </div>
            <div>
              <Label>注册地址</Label>
              <Input
                value={form.reg_address}
                onChange={(e) => setForm((f) => ({ ...f, reg_address: e.target.value }))}
              />
            </div>
            <div>
              <Label>合规联系人</Label>
              <Input
                value={form.contact_name}
                onChange={(e) => setForm((f) => ({ ...f, contact_name: e.target.value }))}
              />
            </div>
            <div>
              <Label>合规联系邮箱</Label>
              <Input
                value={form.contact_email}
                onChange={(e) => setForm((f) => ({ ...f, contact_email: e.target.value }))}
                placeholder="compliance@example.com"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>UBO 实际受益人 JSON</Label>
              <Textarea
                rows={3}
                value={form.ubo_info}
                onChange={(e) => setForm((f) => ({ ...f, ubo_info: e.target.value }))}
                className="font-mono text-xs"
              />
            </div>
            <div>
              <Label>证件附件链接 JSON</Label>
              <Textarea
                rows={3}
                value={form.documents}
                onChange={(e) => setForm((f) => ({ ...f, documents: e.target.value }))}
                className="font-mono text-xs"
              />
            </div>
          </div>

          <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
            <input
              type="checkbox"
              checked={form.submit_for_review}
              onChange={(e) => setForm((f) => ({ ...f, submit_for_review: e.target.checked }))}
              className="rounded border-slate-300"
            />
            保存后直接提交合规审核（状态转为「审核中」）
          </label>
        </form>
      </Modal>

      <Modal
        open={reviewTarget !== null}
        onClose={() => setReviewTarget(null)}
        title="KYB 合规审核结论"
        subtitle={
          reviewTarget
            ? `${reviewTarget.merchant_no || `#${reviewTarget.merchant_id}`} · ${reviewTarget.legal_name}`
            : ''
        }
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setReviewTarget(null)} disabled={reviewing}>
              取消
            </Button>
            <Button
              type="submit"
              form="kyb-review-form"
              variant={reviewStatus === 3 ? 'danger' : 'primary'}
              size="sm"
              disabled={reviewing}
            >
              {reviewing ? '提交中...' : '确认审核结果'}
            </Button>
          </>
        }
      >
        <form id="kyb-review-form" onSubmit={handleConfirmReview} className="space-y-4">
          {reviewError && <Alert tone="red">{reviewError}</Alert>}
          <div className="grid grid-cols-3 gap-2">
            {[
              { status: 2, label: '审核通过', icon: CheckCircle2 },
              { status: 3, label: '驳回资料', icon: XCircle },
              { status: 4, label: '标记待复审', icon: RefreshCw },
            ].map((opt) => {
              const Icon = opt.icon;
              const active = reviewStatus === opt.status;
              return (
                <button
                  key={opt.status}
                  type="button"
                  onClick={() => setReviewStatus(opt.status)}
                  className={`rounded-xl border p-3 text-xs font-medium flex flex-col items-center gap-1.5 cursor-pointer transition-colors ${
                    active
                      ? 'border-slate-900 bg-slate-900 text-white'
                      : 'border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
                  }`}
                >
                  <Icon className="h-4 w-4" />
                  {opt.label}
                </button>
              );
            })}
          </div>

          <div>
            <Label required={reviewStatus === 3}>
              {reviewStatus === 3 ? '驳回原因（必填）' : '审核说明 / 备注'}
            </Label>
            <Textarea
              rows={3}
              value={rejectReason}
              onChange={(e) => setRejectReason(e.target.value)}
              placeholder={
                reviewStatus === 3
                  ? '请明确指出缺少的证件、官网不符或 UBO 核验异常原因'
                  : '可选：补充合规备注或复审触发说明'
              }
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}

function reviewReasonOrEmpty(status: number, reason: string): string | undefined {
  if (status === 2) return undefined;
  return reason.trim() || undefined;
}
