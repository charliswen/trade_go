import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { formatDateTime } from '@trade/shared';
import { AlertOctagon, Landmark, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react';
import {
  adminApi,
  type ChannelBankInfo,
  type ChannelErrorMappingInfo,
  type ChannelInfo,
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
  useClientPagination,
} from '@/components/ui';
import { ERROR_CATEGORY_META } from '@/components/channels/opsConstants';
import { cn } from '@/lib/cn';

type MappingSubTab = 'banks' | 'errors';

export function ChannelDictMappingsPanel({ channels }: { channels: ChannelInfo[] }) {
  const [subTab, setSubTab] = useState<MappingSubTab>('banks');

  // ── 银行编码映射状态 ─────────────────────────────────────────────────────
  const [banks, setBanks] = useState<ChannelBankInfo[]>([]);
  const [bankLoading, setBankLoading] = useState(false);
  const [bankError, setBankError] = useState('');
  const [bankNotice, setBankNotice] = useState('');

  const [bankCountryFilter, setBankCountryFilter] = useState('');
  const [bankChannelFilter, setBankChannelFilter] = useState('');
  const [bankCodeFilter, setBankCodeFilter] = useState('');
  const [bankStatusFilter, setBankStatusFilter] = useState('');

  const [bankModalOpen, setBankModalOpen] = useState(false);
  const [editingBank, setEditingBank] = useState<ChannelBankInfo | null>(null);
  const [bankForm, setBankForm] = useState({
    country_code: 'BR',
    bank_code: '',
    bank_name: '',
    bank_short_name: '',
    swift_bic: '',
    channel_code: '',
    channel_bank_code: '',
    support_payin: true,
    support_payout: true,
    status: 1,
  });
  const [bankSaving, setBankSaving] = useState(false);
  const [bankModalError, setBankModalError] = useState('');

  const [deleteBankTarget, setDeleteBankTarget] = useState<ChannelBankInfo | null>(null);
  const [deleteBankSaving, setDeleteBankSaving] = useState(false);
  const [deleteBankError, setDeleteBankError] = useState('');

  // ── 错误码映射状态 ───────────────────────────────────────────────────────
  const [errMappings, setErrMappings] = useState<ChannelErrorMappingInfo[]>([]);
  const [errLoading, setErrLoading] = useState(false);
  const [errError, setErrError] = useState('');
  const [errNotice, setErrNotice] = useState('');

  const [errChannelFilter, setErrChannelFilter] = useState('');
  const [errBizFilter, setErrBizFilter] = useState('');
  const [errRawFilter, setErrRawFilter] = useState('');

  const [errModalOpen, setErrModalOpen] = useState(false);
  const [editingErr, setEditingErr] = useState<ChannelErrorMappingInfo | null>(null);
  const [errForm, setErrForm] = useState({
    channel_code: '',
    biz_type: 3,
    raw_code: '',
    std_code: '',
    error_category: 3,
    is_final_fail: true,
    allow_failover: true,
    i18n_key: '',
    remark: '',
  });
  const [errSaving, setErrSaving] = useState(false);
  const [errModalError, setErrModalError] = useState('');

  const [deleteErrTarget, setDeleteErrTarget] = useState<ChannelErrorMappingInfo | null>(null);
  const [deleteErrSaving, setDeleteErrSaving] = useState(false);
  const [deleteErrError, setDeleteErrError] = useState('');

  const loadBanks = useCallback(async () => {
    setBankLoading(true);
    setBankError('');
    try {
      const res = await adminApi.listChannelBanks({
        country_code: bankCountryFilter || undefined,
        channel_code: bankChannelFilter || undefined,
        bank_code: bankCodeFilter.trim().toUpperCase() || undefined,
        status: bankStatusFilter ? Number(bankStatusFilter) : undefined,
      });
      setBanks(res.items ?? []);
    } catch (err) {
      setBankError(err instanceof Error ? err.message : '加载银行编码映射失败');
    } finally {
      setBankLoading(false);
    }
  }, [bankCountryFilter, bankChannelFilter, bankCodeFilter, bankStatusFilter]);

  const loadErrorMappings = useCallback(async () => {
    setErrLoading(true);
    setErrError('');
    try {
      const res = await adminApi.listErrorMappings({
        channel_code: errChannelFilter || undefined,
        biz_type: errBizFilter ? Number(errBizFilter) : undefined,
        raw_code: errRawFilter.trim() || undefined,
      });
      setErrMappings(res.items ?? []);
    } catch (err) {
      setErrError(err instanceof Error ? err.message : '加载上游错误码映射失败');
    } finally {
      setErrLoading(false);
    }
  }, [errChannelFilter, errBizFilter, errRawFilter]);

  useEffect(() => {
    void loadBanks();
  }, [loadBanks]);

  useEffect(() => {
    void loadErrorMappings();
  }, [loadErrorMappings]);

  const bankPagination = useClientPagination(banks, 20);
  const errPagination = useClientPagination(errMappings, 20);

  useEffect(() => {
    bankPagination.resetPage();
  }, [bankCountryFilter, bankChannelFilter, bankCodeFilter, bankStatusFilter, bankPagination.resetPage]);

  useEffect(() => {
    errPagination.resetPage();
  }, [errChannelFilter, errBizFilter, errRawFilter, errPagination.resetPage]);

  const openBankModal = (item?: ChannelBankInfo) => {
    setEditingBank(item ?? null);
    setBankForm({
      country_code: item?.country_code ?? (bankCountryFilter || 'BR'),
      bank_code: item?.bank_code ?? '',
      bank_name: item?.bank_name ?? '',
      bank_short_name: item?.bank_short_name ?? '',
      swift_bic: item?.swift_bic ?? '',
      channel_code: item?.channel_code ?? '',
      channel_bank_code: item?.channel_bank_code ?? '',
      support_payin: item?.support_payin ?? true,
      support_payout: item?.support_payout ?? true,
      status: item?.status ?? 1,
    });
    setBankModalError('');
    setBankModalOpen(true);
  };

  const handleSaveBank = async (e: FormEvent) => {
    e.preventDefault();
    if (!bankForm.country_code.trim() || !bankForm.bank_code.trim() || !bankForm.bank_name.trim()) {
      setBankModalError('国家、平台银行码与银行名称不能为空');
      return;
    }
    if (bankForm.channel_code.trim() && !bankForm.channel_bank_code.trim()) {
      setBankModalError('指定上游通道时必须填写上游渠道侧银行码');
      return;
    }
    setBankSaving(true);
    setBankModalError('');
    setBankNotice('');
    try {
      await adminApi.upsertChannelBank({
        country_code: bankForm.country_code.trim().toUpperCase(),
        bank_code: bankForm.bank_code.trim().toUpperCase(),
        bank_name: bankForm.bank_name.trim(),
        bank_short_name: bankForm.bank_short_name.trim() || undefined,
        swift_bic: bankForm.swift_bic.trim().toUpperCase() || undefined,
        channel_code: bankForm.channel_code.trim(),
        channel_bank_code: bankForm.channel_bank_code.trim(),
        support_payin: bankForm.support_payin,
        support_payout: bankForm.support_payout,
        status: Number(bankForm.status),
      });
      setBankModalOpen(false);
      setBankNotice(`银行映射 ${bankForm.country_code} / ${bankForm.bank_code.toUpperCase()} 已保存并热更新`);
      await loadBanks();
    } catch (err) {
      setBankModalError(err instanceof Error ? err.message : '保存银行映射失败');
    } finally {
      setBankSaving(false);
    }
  };

  const handleConfirmDeleteBank = async () => {
    if (!deleteBankTarget?.id) return;
    setDeleteBankSaving(true);
    setDeleteBankError('');
    setBankNotice('');
    try {
      await adminApi.deleteChannelBank(deleteBankTarget.id);
      setBankNotice(`已删除银行映射 #${deleteBankTarget.id}`);
      setDeleteBankTarget(null);
      await loadBanks();
    } catch (err) {
      setDeleteBankError(err instanceof Error ? err.message : '删除银行映射失败');
    } finally {
      setDeleteBankSaving(false);
    }
  };

  const openErrModal = (item?: ChannelErrorMappingInfo) => {
    setEditingErr(item ?? null);
    setErrForm({
      channel_code: item?.channel_code ?? (errChannelFilter || channels[0]?.channel_code || ''),
      biz_type: item?.biz_type ?? 3,
      raw_code: item?.raw_code ?? '',
      std_code: item?.std_code ?? '',
      error_category: item?.error_category ?? 3,
      is_final_fail: item?.is_final_fail ?? true,
      allow_failover: item?.allow_failover ?? true,
      i18n_key: item?.i18n_key ?? '',
      remark: item?.remark ?? '',
    });
    setErrModalError('');
    setErrModalOpen(true);
  };

  const handleSaveErr = async (e: FormEvent) => {
    e.preventDefault();
    if (!errForm.channel_code.trim() || !errForm.raw_code.trim() || !errForm.std_code.trim()) {
      setErrModalError('上游通道、原始错误码、平台标准错误码不能为空');
      return;
    }
    setErrSaving(true);
    setErrModalError('');
    setErrNotice('');
    try {
      await adminApi.upsertErrorMapping({
        channel_code: errForm.channel_code.trim(),
        biz_type: Number(errForm.biz_type),
        raw_code: errForm.raw_code.trim(),
        std_code: errForm.std_code.trim().toUpperCase(),
        error_category: Number(errForm.error_category),
        is_final_fail: errForm.is_final_fail,
        allow_failover: errForm.allow_failover,
        i18n_key: errForm.i18n_key.trim() || undefined,
        remark: errForm.remark.trim() || undefined,
      });
      setErrModalOpen(false);
      setErrNotice(`错误码映射 ${errForm.channel_code}: ${errForm.raw_code} → ${errForm.std_code.toUpperCase()} 已保存并热更新`);
      await loadErrorMappings();
    } catch (err) {
      setErrModalError(err instanceof Error ? err.message : '保存错误码映射失败');
    } finally {
      setErrSaving(false);
    }
  };

  const handleConfirmDeleteErr = async () => {
    if (!deleteErrTarget?.id) return;
    setDeleteErrSaving(true);
    setDeleteErrError('');
    setErrNotice('');
    try {
      await adminApi.deleteErrorMapping(deleteErrTarget.id);
      setErrNotice(`已删除错误码映射 #${deleteErrTarget.id}`);
      setDeleteErrTarget(null);
      await loadErrorMappings();
    } catch (err) {
      setDeleteErrError(err instanceof Error ? err.message : '删除错误码映射失败');
    } finally {
      setDeleteErrSaving(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="inline-flex rounded-xl border border-slate-200 bg-white p-1 gap-1 shadow-2xs">
        <button
          type="button"
          onClick={() => setSubTab('banks')}
          className={cn(
            'inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-medium cursor-pointer transition-colors',
            subTab === 'banks' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100',
          )}
        >
          <Landmark className="h-3.5 w-3.5" />
          银行编码映射 ({banks.length})
        </button>
        <button
          type="button"
          onClick={() => setSubTab('errors')}
          className={cn(
            'inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-medium cursor-pointer transition-colors',
            subTab === 'errors' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100',
          )}
        >
          <AlertOctagon className="h-3.5 w-3.5" />
          上游错误码标准映射 ({errMappings.length})
        </button>
      </div>

      {subTab === 'banks' ? (
        <>
          {bankError && <Alert tone="red">{bankError}</Alert>}
          {bankNotice && <Alert tone="green">{bankNotice}</Alert>}

          <Card className="p-4">
            <div className="flex flex-wrap items-end justify-between gap-3">
              <div className="flex flex-wrap items-end gap-3">
                <div className="w-48">
                  <Label>国家/地区</Label>
                  <CountrySelect
                    value={bankCountryFilter}
                    onChange={setBankCountryFilter}
                    emptyLabel="全部国家"
                  />
                </div>
                <div className="w-44">
                  <Label>上游通道</Label>
                  <Select value={bankChannelFilter} onChange={(e) => setBankChannelFilter(e.target.value)}>
                    <option value="">全部（含平台主字典）</option>
                    {channels.map((ch) => (
                      <option key={ch.channel_code} value={ch.channel_code}>
                        {ch.channel_name} ({ch.channel_code})
                      </option>
                    ))}
                  </Select>
                </div>
                <div className="w-40">
                  <Label>平台银行码</Label>
                  <Input
                    value={bankCodeFilter}
                    onChange={(e) => setBankCodeFilter(e.target.value)}
                    placeholder="如 ITUB / SCB"
                  />
                </div>
                <div className="w-32">
                  <Label>状态</Label>
                  <Select value={bankStatusFilter} onChange={(e) => setBankStatusFilter(e.target.value)}>
                    <option value="">全部</option>
                    <option value="1">启用</option>
                    <option value="2">停用</option>
                  </Select>
                </div>
              </div>

              <div className="flex items-center gap-2">
                <Button type="button" variant="secondary" size="sm" onClick={() => void loadBanks()} disabled={bankLoading}>
                  <RefreshCw className={`h-3.5 w-3.5${bankLoading ? ' animate-spin' : ''}`} />
                  刷新
                </Button>
                <Button type="button" size="sm" onClick={() => openBankModal()}>
                  <Plus className="h-3.5 w-3.5" />
                  新增银行映射
                </Button>
              </div>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                    <th className="py-3 px-4 font-medium">国家</th>
                    <th className="py-3 px-4 font-medium">平台银行码 / 名称</th>
                    <th className="py-3 px-4 font-medium">SWIFT / BIC</th>
                    <th className="py-3 px-4 font-medium">上游映射（通道 → 上游码）</th>
                    <th className="py-3 px-4 font-medium">支持能力</th>
                    <th className="py-3 px-4 font-medium">状态</th>
                    <th className="py-3 px-4 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {bankPagination.pageItems.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-10 text-center text-slate-400">
                        {bankLoading ? '正在加载银行编码映射...' : '暂无银行字典或通道映射'}
                      </td>
                    </tr>
                  ) : (
                    bankPagination.pageItems.map((row) => (
                      <tr key={row.id} className="hover:bg-slate-50/70 transition-colors">
                        <td className="py-3 px-4">
                          <Badge tone="indigo">{row.country_code}</Badge>
                        </td>
                        <td className="py-3 px-4">
                          <div className="font-mono font-semibold text-slate-900">{row.bank_code}</div>
                          <div className="text-slate-600">
                            {row.bank_name}
                            {row.bank_short_name ? ` (${row.bank_short_name})` : ''}
                          </div>
                        </td>
                        <td className="py-3 px-4 font-mono text-slate-600">{row.swift_bic || '-'}</td>
                        <td className="py-3 px-4">
                          {row.channel_code ? (
                            <div className="font-mono">
                              <Badge tone="cyan">{row.channel_code}</Badge> →{' '}
                              <span className="font-semibold text-slate-900">{row.channel_bank_code}</span>
                            </div>
                          ) : (
                            <Badge tone="slate">平台主字典</Badge>
                          )}
                        </td>
                        <td className="py-3 px-4">
                          <div className="flex flex-wrap gap-1">
                            {row.support_payin && <Badge tone="indigo">代收</Badge>}
                            {row.support_payout && <Badge tone="green">代付</Badge>}
                            {!row.support_payin && !row.support_payout && <span className="text-slate-400">-</span>}
                          </div>
                        </td>
                        <td className="py-3 px-4">
                          <Badge tone={row.status === 1 ? 'green' : 'slate'}>
                            {row.status === 1 ? '启用' : '停用'}
                          </Badge>
                        </td>
                        <td className="py-3 px-4 text-right">
                          <div className="inline-flex items-center gap-1">
                            <Button type="button" variant="secondary" size="sm" onClick={() => openBankModal(row)}>
                              <Pencil className="h-3 w-3" />
                              编辑
                            </Button>
                            <Button
                              type="button"
                              variant="ghost"
                              size="sm"
                              onClick={() => {
                                setDeleteBankTarget(row);
                                setDeleteBankError('');
                              }}
                            >
                              <Trash2 className="h-3 w-3 text-rose-600" />
                            </Button>
                          </div>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={bankPagination.total}
              page={bankPagination.page}
              pageSize={bankPagination.pageSize}
              loading={bankLoading}
              unit="条银行映射"
              onPageChange={bankPagination.setPage}
              onPageSizeChange={bankPagination.setPageSize}
            />
          </Card>

          <Modal
            open={bankModalOpen}
            onClose={() => setBankModalOpen(false)}
            title={editingBank ? `编辑银行映射 · ${editingBank.bank_code}` : '新增银行编码映射'}
            subtitle="按 (国家, 平台银行码, 通道) 幂等写入并全集群热更新；通道留空表示维护平台主字典"
            size="md"
            footer={
              <>
                <Button type="button" variant="secondary" size="sm" onClick={() => setBankModalOpen(false)}>
                  取消
                </Button>
                <Button type="submit" form="channel-bank-form" size="sm" disabled={bankSaving}>
                  {bankSaving ? '保存中...' : '保存映射'}
                </Button>
              </>
            }
          >
            <form id="channel-bank-form" onSubmit={handleSaveBank} className="space-y-4">
              {bankModalError && <Alert tone="red">{bankModalError}</Alert>}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <Label required>国家/地区</Label>
                  <CountrySelect
                    value={bankForm.country_code}
                    disabled={Boolean(editingBank)}
                    onChange={(code) => setBankForm((prev) => ({ ...prev, country_code: code }))}
                    required
                  />
                </div>
                <div>
                  <Label required>平台标准化银行码</Label>
                  <Input
                    value={bankForm.bank_code}
                    disabled={Boolean(editingBank)}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, bank_code: e.target.value }))}
                    placeholder="例如 ITUB / BBVA / BDO"
                    required
                  />
                </div>
                <div>
                  <Label required>银行全称</Label>
                  <Input
                    value={bankForm.bank_name}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, bank_name: e.target.value }))}
                    placeholder="例如 Banco Itaú Unibanco"
                    required
                  />
                </div>
                <div>
                  <Label>银行简称（可选）</Label>
                  <Input
                    value={bankForm.bank_short_name}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, bank_short_name: e.target.value }))}
                    placeholder="例如 Itau"
                  />
                </div>
                <div>
                  <Label>SWIFT / BIC（可选）</Label>
                  <Input
                    value={bankForm.swift_bic}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, swift_bic: e.target.value }))}
                    placeholder="例如 ITAUBRSP"
                  />
                </div>
                <div>
                  <Label required>状态</Label>
                  <Select
                    value={bankForm.status}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, status: Number(e.target.value) }))}
                  >
                    <option value={1}>启用</option>
                    <option value={2}>停用</option>
                  </Select>
                </div>
                <div>
                  <Label>上游通道（留空表示平台主字典）</Label>
                  <Select
                    value={bankForm.channel_code}
                    disabled={Boolean(editingBank)}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, channel_code: e.target.value }))}
                  >
                    <option value="">（无 — 平台主字典）</option>
                    {channels.map((ch) => (
                      <option key={ch.channel_code} value={ch.channel_code}>
                        {ch.channel_name} ({ch.channel_code})
                      </option>
                    ))}
                  </Select>
                </div>
                <div>
                  <Label required={Boolean(bankForm.channel_code)}>上游通道侧银行编码</Label>
                  <Input
                    value={bankForm.channel_bank_code}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, channel_bank_code: e.target.value }))}
                    placeholder={bankForm.channel_code ? '上游 API 接收的 bankCode' : '仅选通道时必填'}
                  />
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-6 pt-1">
                <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={bankForm.support_payin}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, support_payin: e.target.checked }))}
                    className="rounded border-slate-300"
                  />
                  支持网银/银行卡代收 (PayIn)
                </label>
                <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={bankForm.support_payout}
                    onChange={(e) => setBankForm((prev) => ({ ...prev, support_payout: e.target.checked }))}
                    className="rounded border-slate-300"
                  />
                  支持打款出款 (PayOut)
                </label>
              </div>
            </form>
          </Modal>

          <Modal
            open={Boolean(deleteBankTarget)}
            onClose={() => setDeleteBankTarget(null)}
            title={`确认删除银行映射 ${deleteBankTarget?.country_code ?? ''} · ${deleteBankTarget?.bank_code ?? ''}`}
            size="sm"
            footer={
              <>
                <Button type="button" variant="secondary" size="sm" onClick={() => setDeleteBankTarget(null)}>
                  取消
                </Button>
                <Button type="button" variant="danger" size="sm" disabled={deleteBankSaving} onClick={() => void handleConfirmDeleteBank()}>
                  {deleteBankSaving ? '删除中...' : '确认删除'}
                </Button>
              </>
            }
          >
            {deleteBankError && <Alert tone="red">{deleteBankError}</Alert>}
            <p className="text-xs text-slate-600">
              删除后该银行码{deleteBankTarget?.channel_code ? `在通道 ${deleteBankTarget.channel_code} 的映射` : '主字典记录'}将从全集群缓存中移除。
            </p>
          </Modal>
        </>
      ) : (
        <>
          {errError && <Alert tone="red">{errError}</Alert>}
          {errNotice && <Alert tone="green">{errNotice}</Alert>}

          <Card className="p-4">
            <div className="flex flex-wrap items-end justify-between gap-3">
              <div className="flex flex-wrap items-end gap-3">
                <div className="w-48">
                  <Label>上游通道</Label>
                  <Select value={errChannelFilter} onChange={(e) => setErrChannelFilter(e.target.value)}>
                    <option value="">全部通道</option>
                    {channels.map((ch) => (
                      <option key={ch.channel_code} value={ch.channel_code}>
                        {ch.channel_name} ({ch.channel_code})
                      </option>
                    ))}
                  </Select>
                </div>
                <div className="w-36">
                  <Label>业务类型</Label>
                  <Select value={errBizFilter} onChange={(e) => setErrBizFilter(e.target.value)}>
                    <option value="">全部</option>
                    <option value="1">代收 (PayIn)</option>
                    <option value="2">代付 (PayOut)</option>
                    <option value="3">通用</option>
                  </Select>
                </div>
                <div className="w-48">
                  <Label>上游原始码</Label>
                  <Input
                    value={errRawFilter}
                    onChange={(e) => setErrRawFilter(e.target.value)}
                    placeholder="按 raw_code 精确或前缀"
                  />
                </div>
              </div>

              <div className="flex items-center gap-2">
                <Button type="button" variant="secondary" size="sm" onClick={() => void loadErrorMappings()} disabled={errLoading}>
                  <RefreshCw className={`h-3.5 w-3.5${errLoading ? ' animate-spin' : ''}`} />
                  刷新
                </Button>
                <Button type="button" size="sm" onClick={() => openErrModal()}>
                  <Plus className="h-3.5 w-3.5" />
                  新增错误码映射
                </Button>
              </div>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                    <th className="py-3 px-4 font-medium">通道 / 业务类型</th>
                    <th className="py-3 px-4 font-medium">上游原始码 → 标准码</th>
                    <th className="py-3 px-4 font-medium">错误分类</th>
                    <th className="py-3 px-4 font-medium">路由/状态策略</th>
                    <th className="py-3 px-4 font-medium">i18n Key / 备注</th>
                    <th className="py-3 px-4 font-medium">创建时间</th>
                    <th className="py-3 px-4 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {errPagination.pageItems.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-10 text-center text-slate-400">
                        {errLoading ? '正在加载错误码映射...' : '暂无上游错误码映射规则'}
                      </td>
                    </tr>
                  ) : (
                    errPagination.pageItems.map((row) => {
                      const catMeta = ERROR_CATEGORY_META[row.error_category ?? 3] ?? {
                        label: `分类 ${row.error_category}`,
                        tone: 'slate' as const,
                      };
                      const bizLabel = row.biz_type === 1 ? '代收' : row.biz_type === 2 ? '代付' : '通用';
                      return (
                        <tr key={row.id} className="hover:bg-slate-50/70 transition-colors">
                          <td className="py-3 px-4">
                            <div className="font-mono font-medium text-slate-900">{row.channel_code}</div>
                            <Badge tone={row.biz_type === 2 ? 'amber' : row.biz_type === 1 ? 'indigo' : 'slate'}>
                              {bizLabel}
                            </Badge>
                          </td>
                          <td className="py-3 px-4 font-mono">
                            <span className="text-slate-600">{row.raw_code}</span>
                            <span className="mx-1.5 text-slate-400">→</span>
                            <span className="font-semibold text-slate-900">{row.std_code}</span>
                          </td>
                          <td className="py-3 px-4">
                            <Badge tone={catMeta.tone}>{catMeta.label}</Badge>
                          </td>
                          <td className="py-3 px-4">
                            <div className="flex flex-wrap gap-1">
                              <Badge tone={row.is_final_fail ? 'red' : 'amber'}>
                                {row.is_final_fail ? '终态失败' : '非终态'}
                              </Badge>
                              <Badge tone={row.allow_failover ? 'green' : 'slate'}>
                                {row.allow_failover ? '允许 Failover' : '禁止切通道'}
                              </Badge>
                            </div>
                          </td>
                          <td className="py-3 px-4 text-slate-600 max-w-[200px] truncate" title={row.remark}>
                            {row.i18n_key && <div className="font-mono text-[11px] text-slate-500">{row.i18n_key}</div>}
                            <div>{row.remark || '-'}</div>
                          </td>
                          <td className="py-3 px-4 text-slate-500">
                            {row.created_at ? formatDateTime(row.created_at) : '-'}
                          </td>
                          <td className="py-3 px-4 text-right">
                            <div className="inline-flex items-center gap-1">
                              <Button type="button" variant="secondary" size="sm" onClick={() => openErrModal(row)}>
                                <Pencil className="h-3 w-3" />
                                编辑
                              </Button>
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={() => {
                                  setDeleteErrTarget(row);
                                  setDeleteErrError('');
                                }}
                              >
                                <Trash2 className="h-3 w-3 text-rose-600" />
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
              total={errPagination.total}
              page={errPagination.page}
              pageSize={errPagination.pageSize}
              loading={errLoading}
              unit="条错误码映射"
              onPageChange={errPagination.setPage}
              onPageSizeChange={errPagination.setPageSize}
            />
          </Card>

          <Modal
            open={errModalOpen}
            onClose={() => setErrModalOpen(false)}
            title={editingErr ? `编辑错误码映射 · ${editingErr.raw_code}` : '新增上游错误码映射'}
            subtitle="决定上游错误码标准化归类、是否直接置终态失败，以及路由是否允许自动切换下一条通道"
            size="md"
            footer={
              <>
                <Button type="button" variant="secondary" size="sm" onClick={() => setErrModalOpen(false)}>
                  取消
                </Button>
                <Button type="submit" form="channel-error-mapping-form" size="sm" disabled={errSaving}>
                  {errSaving ? '保存中...' : '保存映射'}
                </Button>
              </>
            }
          >
            <form id="channel-error-mapping-form" onSubmit={handleSaveErr} className="space-y-4">
              {errModalError && <Alert tone="red">{errModalError}</Alert>}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <Label required>上游通道</Label>
                  <Select
                    value={errForm.channel_code}
                    disabled={Boolean(editingErr)}
                    onChange={(e) => setErrForm((prev) => ({ ...prev, channel_code: e.target.value }))}
                    required
                  >
                    <option value="">请选择通道</option>
                    {channels.map((ch) => (
                      <option key={ch.channel_code} value={ch.channel_code}>
                        {ch.channel_name} ({ch.channel_code})
                      </option>
                    ))}
                  </Select>
                </div>
                <div>
                  <Label required>业务类型</Label>
                  <Select
                    value={errForm.biz_type}
                    disabled={Boolean(editingErr)}
                    onChange={(e) => setErrForm((prev) => ({ ...prev, biz_type: Number(e.target.value) }))}
                  >
                    <option value={1}>代收 (PayIn)</option>
                    <option value={2}>代付 (PayOut)</option>
                    <option value={3}>通用 (PayIn + PayOut)</option>
                  </Select>
                </div>
                <div>
                  <Label required>上游原始错误码 (raw_code)</Label>
                  <Input
                    value={errForm.raw_code}
                    disabled={Boolean(editingErr)}
                    onChange={(e) => setErrForm((prev) => ({ ...prev, raw_code: e.target.value }))}
                    placeholder="例如 INSUFFICIENT_FUNDS"
                    required
                  />
                </div>
                <div>
                  <Label required>平台标准错误码 (std_code)</Label>
                  <Input
                    value={errForm.std_code}
                    onChange={(e) => setErrForm((prev) => ({ ...prev, std_code: e.target.value }))}
                    placeholder="例如 CARD_INSUFFICIENT_BALANCE"
                    required
                  />
                </div>
                <div>
                  <Label required>错误分类</Label>
                  <Select
                    value={errForm.error_category}
                    onChange={(e) => setErrForm((prev) => ({ ...prev, error_category: Number(e.target.value) }))}
                  >
                    {Object.entries(ERROR_CATEGORY_META).map(([k, v]) => (
                      <option key={k} value={k}>
                        {v.label}
                      </option>
                    ))}
                  </Select>
                </div>
                <div>
                  <Label>国际化 Key（可选）</Label>
                  <Input
                    value={errForm.i18n_key}
                    onChange={(e) => setErrForm((prev) => ({ ...prev, i18n_key: e.target.value }))}
                    placeholder="例如 err.card.insufficient"
                  />
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-6">
                <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={errForm.is_final_fail}
                    onChange={(e) => setErrForm((prev) => ({ ...prev, is_final_fail: e.target.checked }))}
                    className="rounded border-slate-300"
                  />
                  标记为终态失败（直接关单/代付退回资金）
                </label>
                <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={errForm.allow_failover}
                    onChange={(e) => setErrForm((prev) => ({ ...prev, allow_failover: e.target.checked }))}
                    className="rounded border-slate-300"
                  />
                  允许路由 Failover 自动切换下一通道
                </label>
              </div>
              <div>
                <Label>备注</Label>
                <Textarea
                  rows={2}
                  value={errForm.remark}
                  onChange={(e) => setErrForm((prev) => ({ ...prev, remark: e.target.value }))}
                />
              </div>
            </form>
          </Modal>

          <Modal
            open={Boolean(deleteErrTarget)}
            onClose={() => setDeleteErrTarget(null)}
            title={`确认删除错误码映射 ${deleteErrTarget?.raw_code ?? ''}`}
            size="sm"
            footer={
              <>
                <Button type="button" variant="secondary" size="sm" onClick={() => setDeleteErrTarget(null)}>
                  取消
                </Button>
                <Button type="button" variant="danger" size="sm" disabled={deleteErrSaving} onClick={() => void handleConfirmDeleteErr()}>
                  {deleteErrSaving ? '删除中...' : '确认删除'}
                </Button>
              </>
            }
          >
            {deleteErrError && <Alert tone="red">{deleteErrError}</Alert>}
            <p className="text-xs text-slate-600">
              删除后通道 {deleteErrTarget?.channel_code} 的原始码 {deleteErrTarget?.raw_code} 将回退为默认错误分类处理。
            </p>
          </Modal>
        </>
      )}
    </div>
  );
}
