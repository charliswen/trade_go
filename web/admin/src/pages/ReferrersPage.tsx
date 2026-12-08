import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatDateTime } from '@trade/shared';
import {
  Building2,
  Link2,
  Percent,
  Plus,
  RefreshCw,
  Search,
  Unlink,
  UserCheck,
  UserPlus,
} from 'lucide-react';
import {
  adminApi,
  type CreateMerchantResp,
  type MerchantInfo,
  type ReferrerBindingInfo,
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
  PageHeader,
  PaginationBar,
  Select,
  Textarea,
  useClientPagination,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  COOP_MODE_META,
  COUNTRY_PRESETS,
  MERCHANT_STATUS_META,
} from '@/components/merchants/constants';
import {
  CredentialModal,
  type CredentialDisplayItem,
} from '@/components/merchants/CredentialModal';

type ReferrerTab = 'bindings' | 'subjects';

export function ReferrersPage() {
  const navigate = useNavigate();
  const [activeTab, setActiveTab] = useState<ReferrerTab>('bindings');

  const [bindings, setBindings] = useState<ReferrerBindingInfo[]>([]);
  const [referrers, setReferrers] = useState<MerchantInfo[]>([]);
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 绑定关系筛选
  const [filterReferrerId, setFilterReferrerId] = useState<number>(0);
  const [filterMerchantId, setFilterMerchantId] = useState<number>(0);

  // 介绍人主体筛选
  const [subjectKeyword, setSubjectKeyword] = useState('');
  const [subjectStatusFilter, setSubjectStatusFilter] = useState<number>(0);

  // 新增绑定弹窗
  const [bindOpen, setBindOpen] = useState(false);
  const [bindMerchantId, setBindMerchantId] = useState<number>(0);
  const [bindReferrerId, setBindReferrerId] = useState<number>(0);
  const [bindCoopMode, setBindCoopMode] = useState<number>(1);
  const [bindRemark, setBindRemark] = useState('');
  const [bindingSaving, setBindingSaving] = useState(false);
  const [bindError, setBindError] = useState('');

  // 解绑确认弹窗
  const [unbindTarget, setUnbindTarget] = useState<ReferrerBindingInfo | null>(null);
  const [unbindReason, setUnbindReason] = useState('');
  const [unbinding, setUnbinding] = useState(false);
  const [unbindError, setUnbindError] = useState('');

  // 新增介绍人主体弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [refNo, setRefNo] = useState('');
  const [refName, setRefName] = useState('');
  const [refCountry, setRefCountry] = useState('BR');
  const [refEmail, setRefEmail] = useState('');
  const [refPhoneCode, setRefPhoneCode] = useState('+55');
  const [refPhone, setRefPhone] = useState('');
  const [refRemark, setRefRemark] = useState('');
  const [createMasterUser, setCreateMasterUser] = useState(true);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState('');

  const [credentialModal, setCredentialModal] = useState<{
    open: boolean;
    title: string;
    subtitle?: string;
    items: CredentialDisplayItem[];
  }>({ open: false, title: '', items: [] });

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [bindRes, refRes, merchRes] = await Promise.all([
        adminApi.listReferrerBindings({
          merchant_id: filterMerchantId || undefined,
          referrer_id: filterReferrerId || undefined,
        }),
        adminApi.listMerchants({ merchant_type: 3, page: 1, page_size: 200 }),
        adminApi.listMerchants({ page: 1, page_size: 200 }),
      ]);
      setBindings(bindRes.items ?? []);
      setReferrers(refRes.items ?? []);
      setMerchants(merchRes.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载介绍人数据失败');
    } finally {
      setLoading(false);
    }
  }, [filterMerchantId, filterReferrerId]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const merchantMap = useMemo(() => {
    const map = new Map<number, MerchantInfo>();
    for (const m of merchants) map.set(m.id, m);
    for (const r of referrers) map.set(r.id, r);
    return map;
  }, [merchants, referrers]);

  const downstreamMerchants = useMemo(
    () => merchants.filter((m) => m.merchant_type !== 3),
    [merchants],
  );

  const bindingCountByReferrer = useMemo(() => {
    const counts = new Map<number, number>();
    for (const b of bindings) {
      if ((b.status ?? 1) === 1) {
        counts.set(b.referrer_id, (counts.get(b.referrer_id) ?? 0) + 1);
      }
    }
    return counts;
  }, [bindings]);

  const filteredSubjects = useMemo(() => {
    const q = subjectKeyword.trim().toLowerCase();
    return referrers.filter((r) => {
      if (subjectStatusFilter > 0 && (r.status ?? 1) !== subjectStatusFilter) return false;
      if (!q) return true;
      return (
        r.merchant_no.toLowerCase().includes(q) ||
        r.merchant_name.toLowerCase().includes(q) ||
        (r.email || '').toLowerCase().includes(q)
      );
    });
  }, [referrers, subjectKeyword, subjectStatusFilter]);

  const {
    page: bindPage,
    pageSize: bindPageSize,
    total: bindTotal,
    pageItems: pagedBindings,
    setPage: setBindPage,
    setPageSize: setBindPageSize,
    resetPage: resetBindPage,
  } = useClientPagination(bindings, 20);

  const {
    page: subjectPage,
    pageSize: subjectPageSize,
    total: subjectTotal,
    pageItems: pagedSubjects,
    setPage: setSubjectPage,
    setPageSize: setSubjectPageSize,
    resetPage: resetSubjectPage,
  } = useClientPagination(filteredSubjects, 20);

  useEffect(() => {
    resetBindPage();
  }, [filterReferrerId, filterMerchantId, resetBindPage]);

  useEffect(() => {
    resetSubjectPage();
  }, [subjectKeyword, subjectStatusFilter, resetSubjectPage]);

  const openBindModal = () => {
    setBindMerchantId(filterMerchantId || downstreamMerchants[0]?.id || 0);
    setBindReferrerId(filterReferrerId || referrers[0]?.id || 0);
    setBindCoopMode(1);
    setBindRemark('');
    setBindError('');
    setBindOpen(true);
  };

  const handleCreateBinding = async (e: React.FormEvent) => {
    e.preventDefault();
    setBindError('');
    if (!bindMerchantId || !bindReferrerId) {
      setBindError('请选择下游商户与介绍人主体');
      return;
    }
    if (bindMerchantId === bindReferrerId) {
      setBindError('商户不能绑定自身作为介绍人');
      return;
    }
    setBindingSaving(true);
    try {
      await adminApi.bindReferrer(bindMerchantId, {
        referrer_id: bindReferrerId,
        coop_mode: bindCoopMode,
        remark: bindRemark.trim() || undefined,
      });
      setBindOpen(false);
      setNotice('介绍人返佣绑定成功');
      await loadAll();
    } catch (err) {
      setBindError(err instanceof Error ? err.message : '绑定介绍人失败');
    } finally {
      setBindingSaving(false);
    }
  };

  const handleConfirmUnbind = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!unbindTarget) return;
    setUnbinding(true);
    setUnbindError('');
    try {
      await adminApi.unbindMerchantReferrer(
        unbindTarget.merchant_id,
        unbindTarget.id,
        unbindReason.trim() || undefined,
      );
      setUnbindTarget(null);
      setUnbindReason('');
      setNotice('已取消该介绍人返佣绑定（历史分润台账仍保留可查）');
      await loadAll();
    } catch (err) {
      setUnbindError(err instanceof Error ? err.message : '取消绑定失败');
    } finally {
      setUnbinding(false);
    }
  };

  const openCreateModal = () => {
    setRefNo('');
    setRefName('');
    setRefCountry('BR');
    setRefEmail('');
    setRefPhoneCode('+55');
    setRefPhone('');
    setRefRemark('');
    setCreateMasterUser(true);
    setCreateError('');
    setCreateOpen(true);
  };

  const handleSelectCountry = (code: string) => {
    setRefCountry(code);
    const preset = COUNTRY_PRESETS.find((p) => p.code === code);
    if (preset) {
      setRefPhoneCode(preset.phoneCode);
    }
  };

  const handleCreateReferrer = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!refName.trim()) {
      setCreateError('请填写介绍人名称');
      return;
    }
    setCreating(true);
    setCreateError('');
    const preset = COUNTRY_PRESETS.find((p) => p.code === refCountry);
    try {
      const resp: CreateMerchantResp = await adminApi.createMerchant({
        merchant_no: refNo.trim() ? refNo.trim().toUpperCase() : undefined,
        merchant_name: refName.trim(),
        merchant_type: 3,
        country_code: refCountry.trim().toUpperCase() || undefined,
        timezone: preset?.timezone || 'UTC',
        locale: preset?.locale || 'en-US',
        email: refEmail.trim() || undefined,
        phone_code: refPhoneCode.trim() || undefined,
        phone: refPhone.trim() || undefined,
        payin_enabled: false,
        payout_enabled: false,
        withdraw_enabled: true,
        create_master_user: createMasterUser,
        remark: refRemark.trim() || undefined,
      });
      setCreateOpen(false);
      setNotice(`已新建介绍人「${resp.merchant?.merchant_name || refName.trim()}」`);
      await loadAll();

      const m = resp.merchant;
      const init = resp.initial_user;
      if (init && (init.user_name || init.login_password || init.funds_password)) {
        setCredentialModal({
          open: true,
          title: '介绍人开户成功 · 门户初始凭证',
          subtitle: m ? `${m.merchant_name} (${m.merchant_no})` : undefined,
          items: [
            ...(m ? [{ label: '介绍人编号', value: m.merchant_no }] : []),
            { label: '门户主账号用户名', value: init.user_name || '-' },
            { label: '初始登录密码', value: init.login_password || '-' },
            { label: '初始资金密码', value: init.funds_password || '-' },
          ],
        });
      }
    } catch (err) {
      setCreateError(err instanceof Error ? err.message : '创建介绍人失败');
    } finally {
      setCreating(false);
    }
  };

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={
          <Badge tone="amber" dot>
            Referrer Management · {referrers.length} 位介绍人 · {bindings.length} 条绑定
          </Badge>
        }
        title="介绍人管理与返佣绑定"
        subtitle="集中管理介绍人主体、下游商户返佣绑定/解绑关系，并可联动配置介绍人返佣规则与定时结算单"
        actions={
          <>
            <Button variant="secondary" size="sm" onClick={() => navigate('/finance/settlement?tab=rules')}>
              <Percent className="h-3.5 w-3.5" />
              返佣规则与方案
            </Button>
            <Button variant="secondary" size="sm" onClick={() => void loadAll()} disabled={loading}>
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
              刷新
            </Button>
            <Button variant="secondary" size="sm" onClick={openCreateModal}>
              <UserPlus className="h-3.5 w-3.5" />
              新增介绍人
            </Button>
            <Button size="sm" onClick={openBindModal}>
              <Plus className="h-3.5 w-3.5" />
              新增返佣绑定
            </Button>
          </>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <div className="flex gap-1.5 rounded-xl border border-slate-200 bg-white p-1.5 shadow-2xs w-fit">
        <button
          type="button"
          onClick={() => setActiveTab('bindings')}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-medium transition-all cursor-pointer',
            activeTab === 'bindings'
              ? 'bg-slate-900 text-white shadow-xs'
              : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
          )}
        >
          <Link2 className="h-3.5 w-3.5" />
          介绍人返佣绑定 ({bindings.length})
        </button>
        <button
          type="button"
          onClick={() => setActiveTab('subjects')}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-medium transition-all cursor-pointer',
            activeTab === 'subjects'
              ? 'bg-slate-900 text-white shadow-xs'
              : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
          )}
        >
          <UserCheck className="h-3.5 w-3.5" />
          介绍人主体列表 ({referrers.length})
        </button>
      </div>

      {activeTab === 'bindings' ? (
        <>
          <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-2.5">
              <Select
                value={filterReferrerId}
                onChange={(e) => setFilterReferrerId(Number(e.target.value))}
                className="h-8 w-56 text-xs"
              >
                <option value={0}>全部介绍人</option>
                {referrers.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.merchant_no} · {r.merchant_name}
                  </option>
                ))}
              </Select>

              <Select
                value={filterMerchantId}
                onChange={(e) => setFilterMerchantId(Number(e.target.value))}
                className="h-8 w-56 text-xs"
              >
                <option value={0}>全部下游商户</option>
                {downstreamMerchants.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.merchant_no} · {m.merchant_name}
                  </option>
                ))}
              </Select>

              {(filterReferrerId > 0 || filterMerchantId > 0) && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setFilterReferrerId(0);
                    setFilterMerchantId(0);
                  }}
                >
                  重置筛选
                </Button>
              )}
            </div>

            <span className="text-xs text-slate-500">
              取消绑定会软停用绑定关系并保留历史返佣台账；后续可重新绑定。
            </span>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-sm text-left">
                <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
                  <tr>
                    <th className="px-4 py-3">绑定 ID</th>
                    <th className="px-4 py-3">介绍人主体</th>
                    <th className="px-4 py-3">关联下游商户</th>
                    <th className="px-4 py-3">返佣合作模式</th>
                    <th className="px-4 py-3">状态</th>
                    <th className="px-4 py-3">备注</th>
                    <th className="px-4 py-3">绑定时间</th>
                    <th className="px-4 py-3 text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {loading ? (
                    <tr>
                      <td colSpan={8} className="px-4 py-10 text-center text-slate-500 text-xs">
                        正在加载介绍人绑定列表...
                      </td>
                    </tr>
                  ) : bindings.length === 0 ? (
                    <tr>
                      <td colSpan={8} className="px-4 py-12 text-center text-slate-500 text-xs">
                        暂无生效中的介绍人返佣绑定记录，点击右上角「新增返佣绑定」开始配置
                      </td>
                    </tr>
                  ) : (
                    pagedBindings.map((b) => {
                      const refInfo = merchantMap.get(b.referrer_id);
                      const merInfo = merchantMap.get(b.merchant_id);
                      const modeLabel =
                        COOP_MODE_META[b.coop_mode ?? 2] ?? `模式 ${b.coop_mode ?? 2}`;
                      return (
                        <tr key={b.id} className="hover:bg-slate-50/80 transition-colors">
                          <td className="px-4 py-3 font-mono text-xs text-slate-500">#{b.id}</td>
                          <td className="px-4 py-3">
                            <div className="font-medium text-slate-900">
                              {refInfo ? refInfo.merchant_name : `介绍人 #${b.referrer_id}`}
                            </div>
                            <div className="text-xs font-mono text-amber-700">
                              {refInfo?.merchant_no || `#${b.referrer_id}`}
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            <div className="flex items-center gap-1.5 font-medium text-slate-900">
                              <Building2 className="h-3.5 w-3.5 text-slate-400 shrink-0" />
                              <span>{merInfo ? merInfo.merchant_name : `商户 #${b.merchant_id}`}</span>
                            </div>
                            <div className="text-xs font-mono text-sky-700">
                              {merInfo?.merchant_no || `#${b.merchant_id}`}
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            <Badge tone="indigo">{modeLabel}</Badge>
                          </td>
                          <td className="px-4 py-3">
                            <Badge tone={(b.status ?? 1) === 1 ? 'green' : 'slate'} dot>
                              {(b.status ?? 1) === 1 ? '生效中' : `状态 ${b.status}`}
                            </Badge>
                          </td>
                          <td className="px-4 py-3 text-xs text-slate-600 max-w-xs truncate">
                            {b.remark || '-'}
                          </td>
                          <td className="px-4 py-3 text-xs font-mono text-slate-500 whitespace-nowrap">
                            {formatDateTime(b.effective_at || b.created_at)}
                          </td>
                          <td className="px-4 py-3 text-right whitespace-nowrap">
                            <Button
                              type="button"
                              variant="secondary"
                              size="sm"
                              onClick={() => {
                                setUnbindTarget(b);
                                setUnbindReason('');
                                setUnbindError('');
                              }}
                              className="text-rose-600 border-rose-200 hover:bg-rose-50 hover:border-rose-300"
                            >
                              <Unlink className="h-3.5 w-3.5" />
                              取消绑定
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
              total={bindTotal}
              page={bindPage}
              pageSize={bindPageSize}
              loading={loading}
              unit="条绑定"
              onPageChange={setBindPage}
              onPageSizeChange={setBindPageSize}
            />
          </Card>
        </>
      ) : (
        <>
          <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-2.5">
              <div className="relative w-64">
                <Search className="h-3.5 w-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
                <Input
                  placeholder="搜索介绍人编号 / 名称 / 邮箱..."
                  value={subjectKeyword}
                  onChange={(e) => setSubjectKeyword(e.target.value)}
                  className="h-8 pl-8 text-xs"
                />
              </div>
              <Select
                value={subjectStatusFilter}
                onChange={(e) => setSubjectStatusFilter(Number(e.target.value))}
                className="h-8 w-36 text-xs"
              >
                <option value={0}>全部状态</option>
                <option value={1}>正常</option>
                <option value={2}>禁用</option>
                <option value={3}>冻结</option>
              </Select>
            </div>
            <span className="text-xs text-slate-500">
              点击「已绑定商户数」可快速筛选查看该介绍人名下的绑定关系。
            </span>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-sm text-left">
                <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
                  <tr>
                    <th className="px-4 py-3">介绍人编号</th>
                    <th className="px-4 py-3">介绍人名称</th>
                    <th className="px-4 py-3">国家 / 联系方式</th>
                    <th className="px-4 py-3">已绑定商户数</th>
                    <th className="px-4 py-3">状态</th>
                    <th className="px-4 py-3">创建时间</th>
                    <th className="px-4 py-3 text-right">快捷操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {loading ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-10 text-center text-slate-500 text-xs">
                        正在加载介绍人主体...
                      </td>
                    </tr>
                  ) : filteredSubjects.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-12 text-center text-slate-500 text-xs">
                        暂无符合条件的介绍人主体，点击右上角「新增介绍人」创建
                      </td>
                    </tr>
                  ) : (
                    pagedSubjects.map((r) => {
                      const stMeta = MERCHANT_STATUS_META[r.status ?? 1] ?? {
                        label: `状态 ${r.status}`,
                        tone: 'slate' as const,
                      };
                      const count = bindingCountByReferrer.get(r.id) ?? 0;
                      return (
                        <tr key={r.id} className="hover:bg-slate-50/80 transition-colors">
                          <td className="px-4 py-3 font-mono text-xs font-semibold text-amber-700">
                            {r.merchant_no}
                          </td>
                          <td className="px-4 py-3">
                            <div className="font-medium text-slate-900">{r.merchant_name}</div>
                            {r.remark && <div className="text-xs text-slate-400">{r.remark}</div>}
                          </td>
                          <td className="px-4 py-3 text-xs text-slate-600">
                            <div>{r.country_code || '-'}</div>
                            <div className="text-slate-400">{r.email || r.phone || '-'}</div>
                          </td>
                          <td className="px-4 py-3">
                            <button
                              type="button"
                              onClick={() => {
                                setFilterReferrerId(r.id);
                                setActiveTab('bindings');
                              }}
                              className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-xs font-mono text-sky-700 hover:bg-sky-50 cursor-pointer"
                            >
                              {count} 家商户
                            </button>
                          </td>
                          <td className="px-4 py-3">
                            <Badge tone={stMeta.tone} dot>
                              {stMeta.label}
                            </Badge>
                          </td>
                          <td className="px-4 py-3 text-xs font-mono text-slate-500 whitespace-nowrap">
                            {formatDateTime(r.created_at)}
                          </td>
                          <td className="px-4 py-3 text-right whitespace-nowrap">
                            <div className="inline-flex items-center gap-1.5">
                              <Button
                                type="button"
                                variant="secondary"
                                size="sm"
                                onClick={() => {
                                  setBindReferrerId(r.id);
                                  setBindMerchantId(downstreamMerchants[0]?.id || 0);
                                  setBindCoopMode(1);
                                  setBindRemark('');
                                  setBindError('');
                                  setBindOpen(true);
                                }}
                              >
                                <Link2 className="h-3.5 w-3.5" />
                                绑定商户
                              </Button>
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={() => navigate('/finance/settlement?tab=statements')}
                              >
                                结算单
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
              total={subjectTotal}
              page={subjectPage}
              pageSize={subjectPageSize}
              loading={loading}
              unit="位介绍人"
              onPageChange={setSubjectPage}
              onPageSizeChange={setSubjectPageSize}
            />
          </Card>
        </>
      )}

      {/* 新增绑定弹窗 */}
      <Modal
        open={bindOpen}
        onClose={() => !bindingSaving && setBindOpen(false)}
        size="md"
        title="新增介绍人返佣绑定"
        subtitle="将下游商户与介绍人建立绑定关系，供清结算按规则自动计提佣金"
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => setBindOpen(false)}
              disabled={bindingSaving}
            >
              取消
            </Button>
            <Button type="submit" form="bind-referrer-form" size="sm" disabled={bindingSaving}>
              {bindingSaving ? '绑定中...' : '确认绑定'}
            </Button>
          </>
        }
      >
        <form id="bind-referrer-form" onSubmit={handleCreateBinding} className="space-y-4">
          {bindError && <Alert tone="red">{bindError}</Alert>}
          <div>
            <Label required>介绍人主体</Label>
            <Select
              value={bindReferrerId}
              onChange={(e) => setBindReferrerId(Number(e.target.value))}
            >
              {referrers.length === 0 && <option value={0}>暂无介绍人，请先点击「新增介绍人」</option>}
              {referrers.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.merchant_no} · {r.merchant_name}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label required>关联下游商户</Label>
            <Select
              value={bindMerchantId}
              onChange={(e) => setBindMerchantId(Number(e.target.value))}
            >
              {downstreamMerchants.length === 0 && <option value={0}>暂无可选商户</option>}
              {downstreamMerchants.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.merchant_no} · {m.merchant_name}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label required>返佣合作模式</Label>
            <Select
              value={bindCoopMode}
              onChange={(e) => setBindCoopMode(Number(e.target.value))}
            >
              <option value={1}>底价差价（商户手续费 - 底价成本）</option>
              <option value={2}>交易额抽佣（固定比例 + 单笔固定额）</option>
            </Select>
          </div>
          <div>
            <Label>绑定备注（可选）</Label>
            <Textarea
              rows={2}
              placeholder="如合作比例说明或商务对接备注..."
              value={bindRemark}
              onChange={(e) => setBindRemark(e.target.value)}
            />
          </div>
        </form>
      </Modal>

      {/* 取消绑定二次确认弹窗 */}
      <Modal
        open={Boolean(unbindTarget)}
        onClose={() => !unbinding && setUnbindTarget(null)}
        size="sm"
        title="确认取消介绍人绑定？"
        subtitle={
          unbindTarget
            ? `${merchantMap.get(unbindTarget.referrer_id)?.merchant_name || `#${unbindTarget.referrer_id}`} ↔ ${
                merchantMap.get(unbindTarget.merchant_id)?.merchant_name || `#${unbindTarget.merchant_id}`
              }`
            : undefined
        }
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => setUnbindTarget(null)}
              disabled={unbinding}
            >
              暂不取消
            </Button>
            <Button
              type="submit"
              form="unbind-referrer-form"
              variant="danger"
              size="sm"
              disabled={unbinding}
            >
              {unbinding ? '处理中...' : '确认取消绑定'}
            </Button>
          </>
        }
      >
        <form id="unbind-referrer-form" onSubmit={handleConfirmUnbind} className="space-y-3.5">
          {unbindError && <Alert tone="red">{unbindError}</Alert>}
          <p className="text-xs text-slate-600 leading-relaxed">
            取消绑定后，新产生的交易将不再向该介绍人计提返佣；已生成的历史返佣台账与结算单不受影响。
          </p>
          <div>
            <Label>解绑原因（可选）</Label>
            <Input
              placeholder="如合作到期 / 商务调整"
              value={unbindReason}
              onChange={(e) => setUnbindReason(e.target.value)}
            />
          </div>
        </form>
      </Modal>

      {/* 新增介绍人主体弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => !creating && setCreateOpen(false)}
        size="md"
        title="新增介绍人主体"
        subtitle="创建类型为「介绍人 (merchant_type=3)」的合作主体，支持绑定多个下游商户"
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => setCreateOpen(false)}
              disabled={creating}
            >
              取消
            </Button>
            <Button type="submit" form="create-referrer-form" size="sm" disabled={creating}>
              {creating ? '创建中...' : '保存并创建'}
            </Button>
          </>
        }
      >
        <form id="create-referrer-form" onSubmit={handleCreateReferrer} className="space-y-4">
          {createError && <Alert tone="red">{createError}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div>
              <Label required>介绍人名称</Label>
              <Input
                required
                placeholder="如 渠道介绍人 · Lucas"
                value={refName}
                onChange={(e) => setRefName(e.target.value)}
              />
            </div>
            <div>
              <Label>自定义编号（留空自动生成）</Label>
              <Input
                placeholder="如 R3000009"
                value={refNo}
                onChange={(e) => setRefNo(e.target.value.toUpperCase())}
                className="font-mono uppercase"
              />
            </div>
            <div>
              <Label>所在国家 / 地区</Label>
              <CountrySelect value={refCountry} onChange={handleSelectCountry} />
            </div>
            <div>
              <Label>联系邮箱</Label>
              <Input
                type="email"
                placeholder="referrer@example.com"
                value={refEmail}
                onChange={(e) => setRefEmail(e.target.value)}
              />
            </div>
            <div>
              <Label>区号</Label>
              <Input
                value={refPhoneCode}
                onChange={(e) => setRefPhoneCode(e.target.value)}
                className="font-mono"
              />
            </div>
            <div>
              <Label>联系电话</Label>
              <Input
                value={refPhone}
                onChange={(e) => setRefPhone(e.target.value)}
                className="font-mono"
              />
            </div>
          </div>
          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              placeholder="商务来源、结算约定等备注..."
              value={refRemark}
              onChange={(e) => setRefRemark(e.target.value)}
            />
          </div>
          <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
            <input
              type="checkbox"
              checked={createMasterUser}
              onChange={(e) => setCreateMasterUser(e.target.checked)}
            />
            同时生成默认门户主账号凭证（用于查看返佣报表与发起提现）
          </label>
        </form>
      </Modal>

      <CredentialModal
        open={credentialModal.open}
        onClose={() => setCredentialModal((prev) => ({ ...prev, open: false }))}
        title={credentialModal.title}
        subtitle={credentialModal.subtitle}
        items={credentialModal.items}
      />
    </div>
  );
}
