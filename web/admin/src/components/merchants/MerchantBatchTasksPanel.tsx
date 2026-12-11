import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  ArrowDownLeft,
  ArrowUpRight,
  CheckCircle2,
  Eye,
  RefreshCw,
  ShieldAlert,
  XCircle,
} from 'lucide-react';
import {
  adminApi,
  type MerchantBatchTaskInfo,
  type MerchantBatchTaskItemInfo,
  type MerchantInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  Drawer,
  Input,
  Label,
  Modal,
  PaginationBar,
  PercentInput,
  Select,
  Textarea,
  type BadgeTone,
} from '@/components/ui';
import { isValidPercentInput, percentInputToDecimal } from '@/lib/percent';

const BATCH_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '待审批', tone: 'amber' },
  2: { label: '执行中', tone: 'indigo' },
  3: { label: '全部成功', tone: 'green' },
  4: { label: '部分成功', tone: 'indigo' },
  5: { label: '全部失败', tone: 'red' },
  6: { label: '已驳回', tone: 'slate' },
};

const ITEM_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '待执行', tone: 'amber' },
  2: { label: '成功', tone: 'green' },
  3: { label: '失败', tone: 'red' },
  4: { label: '跳过', tone: 'slate' },
};

const METHOD_OP_LABEL: Record<number, string> = {
  0: '不修改',
  1: '增加支付方式',
  2: '移除(停用)',
  3: '替换支付方式',
};

function prettyJSON(raw?: string): string {
  if (!raw) return '-';
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

export function MerchantBatchTasksPanel({
  merchants,
  refreshKey,
}: {
  merchants: MerchantInfo[];
  refreshKey?: number;
}) {
  const [items, setItems] = useState<MerchantBatchTaskInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [bizFilter, setBizFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [batchNoSearch, setBatchNoSearch] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 创建批次弹窗（严格隔离 bizType = 1 代收 / 2 代付）
  const [createBizType, setCreateBizType] = useState<1 | 2 | null>(null);
  const [selectedMerchantIds, setSelectedMerchantIds] = useState<number[]>([]);
  const [merchantSearch, setMerchantSearch] = useState('');
  const [selectedFields, setSelectedFields] = useState<string[]>(['fee_rule']);
  const [methodOpType, setMethodOpType] = useState<number>(1);
  const [pmMethodCode, setPmMethodCode] = useState('PIX');
  const [pmCountryCode, setPmCountryCode] = useState('BR');
  const [pmCurrency, setPmCurrency] = useState('BRL');
  const [pmMinAmount, setPmMinAmount] = useState('1');
  const [pmMaxAmount, setPmMaxAmount] = useState('50000');
  const [pmDailyLimit, setPmDailyLimit] = useState('500000');

  const [feeScene, setFeeScene] = useState(1);
  const [feeMethodCode, setFeeMethodCode] = useState('PIX');
  const [feeCountryCode, setFeeCountryCode] = useState('BR');
  const [feeCurrency, setFeeCurrency] = useState('BRL');
  const [feeCalcMode, setFeeCalcMode] = useState(1);
  const [feeRate, setFeeRate] = useState('2.5');
  const [feeFixed, setFeeFixed] = useState('0');

  // 代收专属：结算策略
  const [settleCurrency, setSettleCurrency] = useState('BRL');
  const [settleCycleType, setSettleCycleType] = useState(2);
  const [settleDays, setSettleDays] = useState(1);
  const [settleTime, setSettleTime] = useState('00:00');
  const [settleTimezone, setSettleTimezone] = useState('UTC');

  // 代付专属：风控与扣款策略
  const [payoutCurrency, setPayoutCurrency] = useState('BRL');
  const [deductMode, setDeductMode] = useState(1);
  const [balanceRatioLimit, setBalanceRatioLimit] = useState('100');
  const [dupCheckSec, setDupCheckSec] = useState(60);
  const [confirmThreshold, setConfirmThreshold] = useState('0');

  const [reason, setReason] = useState('');
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState('');

  // 详情 & 审批抽屉
  const [detailBatchNo, setDetailBatchNo] = useState<string | null>(null);
  const [detailTask, setDetailTask] = useState<MerchantBatchTaskInfo | null>(null);
  const [detailItems, setDetailItems] = useState<MerchantBatchTaskItemInfo[]>([]);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState('');
  const [rejectModalOpen, setRejectModalOpen] = useState(false);
  const [rejectReason, setRejectReason] = useState('');
  const [reviewing, setReviewing] = useState(false);
  const [reviewError, setReviewError] = useState('');

  const loadList = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listMerchantBatchTasks({
        page,
        page_size: pageSize,
        biz_type: bizFilter ? Number(bizFilter) : undefined,
        status: statusFilter ? Number(statusFilter) : undefined,
        batch_no: batchNoSearch.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载批量修改任务失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, bizFilter, statusFilter, batchNoSearch]);

  useEffect(() => {
    void loadList();
  }, [loadList, refreshKey]);

  const loadDetail = useCallback(async (batchNo: string) => {
    setDetailLoading(true);
    setDetailError('');
    setReviewError('');
    try {
      const res = await adminApi.getMerchantBatchTask(batchNo);
      setDetailTask(res.task ?? null);
      setDetailItems(res.items ?? []);
    } catch (err) {
      setDetailError(err instanceof Error ? err.message : '加载批次详情失败');
    } finally {
      setDetailLoading(false);
    }
  }, []);

  const openDetail = (batchNo: string) => {
    setDetailBatchNo(batchNo);
    void loadDetail(batchNo);
  };

  const openCreateModal = (bizType: 1 | 2) => {
    setCreateBizType(bizType);
    setCreateError('');
    setSelectedMerchantIds([]);
    setMerchantSearch('');
    setSelectedFields(['fee_rule']);
    setMethodOpType(1);
    setPmMethodCode(bizType === 1 ? 'PIX' : 'PIX_OUT');
    setFeeMethodCode(bizType === 1 ? 'PIX' : 'PIX_OUT');
    setReason('');
  };

  const toggleField = (field: string) => {
    setSelectedFields((prev) =>
      prev.includes(field) ? prev.filter((f) => f !== field) : [...prev, field],
    );
  };

  const toggleMerchant = (id: number) => {
    setSelectedMerchantIds((prev) =>
      prev.includes(id) ? prev.filter((m) => m !== id) : [...prev, id],
    );
  };

  const handleCreateSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!createBizType) return;
    setCreateError('');
    if (selectedMerchantIds.length === 0) {
      setCreateError('请至少选择 1 个目标商户');
      return;
    }
    if (selectedFields.length === 0) {
      setCreateError('请至少勾选 1 项修改字段');
      return;
    }
    if (!reason.trim()) {
      setCreateError('请填写本次批量修改原因');
      return;
    }

    const payload: Record<string, unknown> = {};
    if (selectedFields.includes('payment_method')) {
      payload.payment_method = {
        method_code: pmMethodCode.trim().toUpperCase(),
        country_code: pmCountryCode.trim().toUpperCase(),
        currency: pmCurrency.trim().toUpperCase(),
        min_amount: pmMinAmount.trim() || '0',
        max_amount: pmMaxAmount.trim() || '0',
        daily_limit: pmDailyLimit.trim() || '0',
      };
    }
    if (selectedFields.includes('fee_rule')) {
      if (!isValidPercentInput(feeRate)) {
        setCreateError('比例费率须为非负数字（如 2.5 表示 2.5%）');
        return;
      }
      payload.fee_rule = {
        fee_scene: feeScene,
        method_code: feeMethodCode.trim().toUpperCase(),
        country_code: feeCountryCode.trim().toUpperCase(),
        currency: feeCurrency.trim().toUpperCase(),
        calc_mode: feeCalcMode,
        rate: percentInputToDecimal(feeRate, '0'),
        fixed_fee: feeFixed.trim() || '0',
      };
    }
    if (createBizType === 1 && selectedFields.includes('settle_policy')) {
      payload.settle_policy = {
        currency: settleCurrency.trim().toUpperCase(),
        settle_cycle_type: settleCycleType,
        settle_days: settleDays,
        settle_time: settleTime.trim() || '00:00',
        settle_timezone: settleTimezone.trim() || 'UTC',
      };
    }
    if (createBizType === 2 && selectedFields.includes('payout_policy')) {
      if (!isValidPercentInput(balanceRatioLimit, { min: 0, max: 100, gtMin: true })) {
        setCreateError('余额比例上限须在 0~100 之间（如 100 表示 100%）');
        return;
      }
      payload.payout_policy = {
        currency: payoutCurrency.trim().toUpperCase(),
        deduct_mode: deductMode,
        balance_ratio_limit: percentInputToDecimal(balanceRatioLimit, '1'),
        dup_check_interval_sec: dupCheckSec,
        confirm_amount_threshold: confirmThreshold.trim() || '0',
      };
    }

    setCreating(true);
    try {
      const res = await adminApi.createMerchantBatchTask({
        biz_type: createBizType,
        change_fields: selectedFields.join(','),
        method_op_type: selectedFields.includes('payment_method') ? methodOpType : 0,
        new_config_payload: JSON.stringify(payload),
        merchant_ids: selectedMerchantIds,
        reason: reason.trim(),
      });
      setCreateBizType(null);
      setNotice(
        `批次 ${res.task?.batch_no || ''} 已创建（待双人复核审批，自动跳过 ${res.task?.skipped_count ?? 0} 户未开通商户）`,
      );
      await loadList();
      if (res.task?.batch_no) {
        openDetail(res.task.batch_no);
      }
    } catch (err) {
      setCreateError(err instanceof Error ? err.message : '创建批量修改任务失败');
    } finally {
      setCreating(false);
    }
  };

  const handleApprove = async () => {
    if (!detailTask) return;
    setReviewError('');
    setReviewing(true);
    try {
      const res = await adminApi.reviewMerchantBatchTask(detailTask.batch_no, { action: 1 });
      setDetailTask(res.task ?? null);
      setDetailItems(res.items ?? []);
      setNotice(`批次 ${detailTask.batch_no} 已复核并执行完成`);
      await loadList();
    } catch (err) {
      setReviewError(err instanceof Error ? err.message : '审批执行失败');
    } finally {
      setReviewing(false);
    }
  };

  const handleConfirmReject = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!detailTask) return;
    setReviewError('');
    if (!rejectReason.trim()) {
      setReviewError('驳回批量任务时必须填写驳回原因');
      return;
    }
    setReviewing(true);
    try {
      const res = await adminApi.reviewMerchantBatchTask(detailTask.batch_no, {
        action: 2,
        reject_reason: rejectReason.trim(),
      });
      setRejectModalOpen(false);
      setDetailTask(res.task ?? null);
      setDetailItems(res.items ?? []);
      setNotice(`批次 ${detailTask.batch_no} 已驳回`);
      await loadList();
    } catch (err) {
      setReviewError(err instanceof Error ? err.message : '驳回批次失败');
    } finally {
      setReviewing(false);
    }
  };

  const filteredMerchants = merchants.filter((m) => {
    const kw = merchantSearch.trim().toLowerCase();
    if (!kw) return true;
    return (
      m.merchant_no.toLowerCase().includes(kw) ||
      m.merchant_name.toLowerCase().includes(kw)
    );
  });

  return (
    <div className="space-y-4">
      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <Alert tone="indigo">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span>
            <strong>安全红线：</strong>代收（PayIn）与代付（PayOut）严格分入口、严禁混改；提交后需经
            <strong> 另一名有审批权限的管理员（Maker-Checker）</strong> 复核通过方可执行。
          </span>
        </div>
      </Alert>

      <Card className="p-4">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-wrap items-end gap-2.5 flex-1 min-w-[240px]">
            <div className="w-48">
              <Label>批次编号</Label>
              <Input
                value={batchNoSearch}
                onChange={(e) => {
                  setBatchNoSearch(e.target.value);
                  setPage(1);
                }}
                placeholder="BT..."
                className="font-mono"
              />
            </div>
            <div className="w-32">
              <Label>业务隔离域</Label>
              <Select
                value={bizFilter}
                onChange={(e) => {
                  setBizFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">全部</option>
                <option value="1">代收 (PayIn)</option>
                <option value="2">代付 (PayOut)</option>
              </Select>
            </div>
            <div className="w-32">
              <Label>任务状态</Label>
              <Select
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">全部状态</option>
                <option value="1">待审批</option>
                <option value="3">全部成功</option>
                <option value="4">部分成功</option>
                <option value="5">全部失败</option>
                <option value="6">已驳回</option>
              </Select>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => void loadList()} disabled={loading}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={() => openCreateModal(1)}>
              <ArrowDownLeft className="h-3.5 w-3.5" />
              新建代收批量修改
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={() => openCreateModal(2)}>
              <ArrowUpRight className="h-3.5 w-3.5" />
              新建代付批量修改
            </Button>
          </div>
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-slate-200 text-xs">
            <thead className="bg-slate-50 text-slate-600 font-medium">
              <tr>
                <th className="px-4 py-3 text-left">批次号 / 业务域</th>
                <th className="px-4 py-3 text-left">变更字段</th>
                <th className="px-4 py-3 text-left">执行统计 (总/成/败/跳)</th>
                <th className="px-4 py-3 text-left">状态</th>
                <th className="px-4 py-3 text-left">修改原因</th>
                <th className="px-4 py-3 text-left">创建时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 bg-white">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-12 text-center text-slate-400">
                    {loading ? '正在加载批量任务...' : '暂无批量修改任务，请选择「新建代收」或「新建代付」发起'}
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const stMeta = BATCH_STATUS_META[row.status] ?? {
                    label: `状态${row.status}`,
                    tone: 'slate' as const,
                  };
                  return (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      <td className="px-4 py-3">
                        <div className="font-mono font-semibold text-slate-900">{row.batch_no}</div>
                        <div className="mt-1">
                          <Badge tone={row.biz_type === 1 ? 'cyan' : 'indigo'}>
                            {row.biz_type === 1 ? '代收 PayIn' : '代付 PayOut'}
                          </Badge>
                        </div>
                      </td>
                      <td className="px-4 py-3 font-mono text-slate-700">
                        <div>{row.change_fields}</div>
                        {(row.method_op_type ?? 0) > 0 && (
                          <div className="text-[11px] text-slate-400 mt-0.5">
                            方式：{METHOD_OP_LABEL[row.method_op_type ?? 0]}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3 font-mono">
                        <span className="text-slate-800">{row.total_count ?? 0}</span> /{' '}
                        <span className="text-emerald-700 font-semibold">{row.success_count ?? 0}</span> /{' '}
                        <span className="text-rose-600 font-semibold">{row.failed_count ?? 0}</span> /{' '}
                        <span className="text-slate-500">{row.skipped_count ?? 0}</span>
                      </td>
                      <td className="px-4 py-3">
                        <Badge tone={stMeta.tone} dot>
                          {stMeta.label}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 max-w-[220px] truncate text-slate-600" title={row.reason}>
                        {row.reason}
                      </td>
                      <td className="px-4 py-3 font-mono text-slate-500">
                        {formatDateTime(row.created_at)}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <Button type="button" variant="secondary" size="sm" onClick={() => openDetail(row.batch_no)}>
                          <Eye className="h-3.5 w-3.5" />
                          {row.status === 1 ? '审批 / 明细' : '查看明细'}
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
          unit="个批次任务"
          onPageChange={setPage}
          onPageSizeChange={(s) => {
            setPageSize(s);
            setPage(1);
          }}
        />
      </Card>

      {/* 创建代收/代付批量修改弹窗 */}
      <Modal
        open={createBizType !== null}
        onClose={() => setCreateBizType(null)}
        size="lg"
        title={createBizType === 1 ? '新建代收（PayIn）批量修改任务' : '新建代付（PayOut）批量修改任务'}
        subtitle={
          createBizType === 1
            ? '仅作用于已开通代收的商户（未开通商户将自动标记跳过）；支持代收方式、代收费率、代收结算策略'
            : '仅作用于已开通代付的商户（未开通商户将自动标记跳过）；支持代付方式、代付费率、代付风控策略'
        }
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setCreateBizType(null)} disabled={creating}>
              取消
            </Button>
            <Button type="submit" form="create-batch-task-form" size="sm" disabled={creating}>
              {creating ? '提交中...' : '提交待审批批次'}
            </Button>
          </>
        }
      >
        <form id="create-batch-task-form" onSubmit={handleCreateSubmit} className="space-y-4">
          {createError && <Alert tone="red">{createError}</Alert>}

          {/* 1. 选择目标商户 */}
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label required className="mb-0">
                1. 选择目标商户（已选 {selectedMerchantIds.length} 户）
              </Label>
              <Input
                value={merchantSearch}
                onChange={(e) => setMerchantSearch(e.target.value)}
                placeholder="筛选商户号 / 名称"
                className="w-48 h-7 text-xs"
              />
            </div>
            <div className="max-h-40 overflow-y-auto rounded-xl border border-slate-200 divide-y divide-slate-100">
              {filteredMerchants.map((m) => {
                const checked = selectedMerchantIds.includes(m.id);
                const enabled = createBizType === 1 ? m.payin_enabled : m.payout_enabled;
                return (
                  <label
                    key={m.id}
                    className="flex items-center justify-between px-3 py-2 text-xs hover:bg-slate-50 cursor-pointer"
                  >
                    <span className="flex items-center gap-2">
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => toggleMerchant(m.id)}
                      />
                      <span className="font-mono font-semibold text-slate-800">{m.merchant_no}</span>
                      <span className="text-slate-600">{m.merchant_name}</span>
                    </span>
                    <Badge tone={enabled ? 'green' : 'slate'}>
                      {enabled
                        ? createBizType === 1
                          ? '已开代收'
                          : '已开代付'
                        : '未开通(将跳过)'}
                    </Badge>
                  </label>
                );
              })}
            </div>
          </div>

          {/* 2. 勾选变更项（严格按业务域隔离） */}
          <div className="space-y-2">
            <Label required>2. 勾选变更模块</Label>
            <div className="flex flex-wrap gap-3 text-xs text-slate-700">
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={selectedFields.includes('payment_method')}
                  onChange={() => toggleField('payment_method')}
                />
                支付方式与限额
              </label>
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={selectedFields.includes('fee_rule')}
                  onChange={() => toggleField('fee_rule')}
                />
                收费规则
              </label>
              {createBizType === 1 ? (
                <label className="inline-flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={selectedFields.includes('settle_policy')}
                    onChange={() => toggleField('settle_policy')}
                  />
                  代收结算周期策略
                </label>
              ) : (
                <label className="inline-flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={selectedFields.includes('payout_policy')}
                    onChange={() => toggleField('payout_policy')}
                  />
                  代付扣款与风控策略
                </label>
              )}
            </div>
          </div>

          {/* 3. 各模块参数 */}
          {selectedFields.includes('payment_method') && (
            <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3 space-y-2.5">
              <div className="text-xs font-semibold text-slate-800">支付方式变更参数</div>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                <div>
                  <Label>方式操作</Label>
                  <Select value={methodOpType} onChange={(e) => setMethodOpType(Number(e.target.value))}>
                    <option value={1}>1 - 增加 / 启用</option>
                    <option value={2}>2 - 移除 (停用)</option>
                    <option value={3}>3 - 替换全部方式</option>
                  </Select>
                </div>
                <div>
                  <Label>方式编码 (逗号支持多选)</Label>
                  <Input
                    value={pmMethodCode}
                    onChange={(e) => setPmMethodCode(e.target.value.toUpperCase())}
                    className="font-mono uppercase"
                  />
                </div>
                <div>
                  <Label>国家 / 币种</Label>
                  <div className="flex gap-1.5">
                    <CountrySelect
                      value={pmCountryCode}
                      emptyLabel="不限国家"
                      onChange={setPmCountryCode}
                      className="w-36 shrink-0"
                    />
                    <Input
                      value={pmCurrency}
                      onChange={(e) => setPmCurrency(e.target.value.toUpperCase())}
                      className="font-mono uppercase"
                    />
                  </div>
                </div>
                <div>
                  <Label>单笔最小</Label>
                  <Input value={pmMinAmount} onChange={(e) => setPmMinAmount(e.target.value)} className="font-mono" />
                </div>
                <div>
                  <Label>单笔最大</Label>
                  <Input value={pmMaxAmount} onChange={(e) => setPmMaxAmount(e.target.value)} className="font-mono" />
                </div>
                <div>
                  <Label>日限额</Label>
                  <Input value={pmDailyLimit} onChange={(e) => setPmDailyLimit(e.target.value)} className="font-mono" />
                </div>
              </div>
            </div>
          )}

          {selectedFields.includes('fee_rule') && (
            <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3 space-y-2.5">
              <div className="text-xs font-semibold text-slate-800">
                {createBizType === 1 ? '代收收费规则参数' : '代付收费规则参数'}
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                <div>
                  <Label>费用场景</Label>
                  <Select value={feeScene} onChange={(e) => setFeeScene(Number(e.target.value))}>
                    <option value={1}>{createBizType === 1 ? '1 - 代收成功' : '1 - 代付成功'}</option>
                    <option value={2}>{createBizType === 1 ? '2 - 代收失败' : '2 - 代付失败'}</option>
                    <option value={3}>{createBizType === 1 ? '3 - 退款处理费' : '3 - 部分成功退回'}</option>
                  </Select>
                </div>
                <div>
                  <Label>方式 / 国家 / 币种</Label>
                  <div className="flex gap-1">
                    <Input
                      value={feeMethodCode}
                      onChange={(e) => setFeeMethodCode(e.target.value.toUpperCase())}
                      placeholder="方式"
                      className="font-mono uppercase"
                    />
                    <CountrySelect
                      value={feeCountryCode}
                      emptyLabel="不限"
                      onChange={setFeeCountryCode}
                      className="w-32 shrink-0"
                    />
                    <Input
                      value={feeCurrency}
                      onChange={(e) => setFeeCurrency(e.target.value.toUpperCase())}
                      placeholder="币种"
                      className="font-mono uppercase w-16"
                    />
                  </div>
                </div>
                <div>
                  <Label>计费方式</Label>
                  <Select value={feeCalcMode} onChange={(e) => setFeeCalcMode(Number(e.target.value))}>
                    <option value={1}>1 - 纯比例</option>
                    <option value={2}>2 - 单笔固定</option>
                    <option value={3}>3 - 比例 + 固定</option>
                  </Select>
                </div>
                <div>
                  <Label>比例费率</Label>
                  <PercentInput value={feeRate} onChange={(e) => setFeeRate(e.target.value)} placeholder="如 2.5" />
                </div>
                <div>
                  <Label>单笔固定费</Label>
                  <Input value={feeFixed} onChange={(e) => setFeeFixed(e.target.value)} className="font-mono" />
                </div>
              </div>
            </div>
          )}

          {createBizType === 1 && selectedFields.includes('settle_policy') && (
            <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3 space-y-2.5">
              <div className="text-xs font-semibold text-slate-800">代收结算周期策略参数</div>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                <div>
                  <Label>币种 (留空取默认账户)</Label>
                  <Input
                    value={settleCurrency}
                    onChange={(e) => setSettleCurrency(e.target.value.toUpperCase())}
                    className="font-mono uppercase"
                  />
                </div>
                <div>
                  <Label>结算周期</Label>
                  <Select value={settleCycleType} onChange={(e) => setSettleCycleType(Number(e.target.value))}>
                    <option value={1}>1 - D+N 自然日</option>
                    <option value={2}>2 - T+N 工作日</option>
                    <option value={3}>3 - 实时 T+0</option>
                  </Select>
                </div>
                <div>
                  <Label>周期天数 N</Label>
                  <Input
                    type="number"
                    min={0}
                    max={365}
                    value={settleDays}
                    onChange={(e) => setSettleDays(Number(e.target.value))}
                    className="font-mono"
                  />
                </div>
                <div>
                  <Label>日切时间 (HH:mm)</Label>
                  <Input value={settleTime} onChange={(e) => setSettleTime(e.target.value)} className="font-mono" />
                </div>
                <div>
                  <Label>结算时区</Label>
                  <Input value={settleTimezone} onChange={(e) => setSettleTimezone(e.target.value)} className="font-mono" />
                </div>
              </div>
            </div>
          )}

          {createBizType === 2 && selectedFields.includes('payout_policy') && (
            <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3 space-y-2.5">
              <div className="text-xs font-semibold text-slate-800">代付风控与扣款策略参数</div>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                <div>
                  <Label>币种 (留空表示全局默认)</Label>
                  <Input
                    value={payoutCurrency}
                    onChange={(e) => setPayoutCurrency(e.target.value.toUpperCase())}
                    className="font-mono uppercase"
                  />
                </div>
                <div>
                  <Label>扣款方式</Label>
                  <Select value={deductMode} onChange={(e) => setDeductMode(Number(e.target.value))}>
                    <option value={1}>1 - 外扣</option>
                    <option value={2}>2 - 内扣</option>
                  </Select>
                </div>
                <div>
                  <Label>余额比例上限</Label>
                  <PercentInput value={balanceRatioLimit} onChange={(e) => setBalanceRatioLimit(e.target.value)} placeholder="如 100" />
                </div>
                <div>
                  <Label>同收款账号防重(秒)</Label>
                  <Input
                    type="number"
                    min={0}
                    value={dupCheckSec}
                    onChange={(e) => setDupCheckSec(Number(e.target.value))}
                    className="font-mono"
                  />
                </div>
                <div>
                  <Label>大额二次确认阈值(0关)</Label>
                  <Input value={confirmThreshold} onChange={(e) => setConfirmThreshold(e.target.value)} className="font-mono" />
                </div>
              </div>
            </div>
          )}

          <div>
            <Label required>修改原因</Label>
            <Textarea
              rows={2}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="如：上游 PIX 成本调整，统一下调巴西电商商户费率"
            />
          </div>
        </form>
      </Modal>

      {/* 批次详情 & Maker-Checker 审批抽屉 */}
      <Drawer
        open={detailBatchNo !== null}
        onClose={() => setDetailBatchNo(null)}
        size="xl"
        title={detailTask ? `批次详情 · ${detailTask.batch_no}` : '批次详情'}
        subtitle={
          detailTask
            ? `变更字段：${detailTask.change_fields} · 创建于 ${formatDateTime(detailTask.created_at)}`
            : ''
        }
        badge={
          detailTask && (
            <div className="flex items-center gap-1.5">
              <Badge tone={detailTask.biz_type === 1 ? 'cyan' : 'indigo'}>
                {detailTask.biz_type === 1 ? '代收 PayIn' : '代付 PayOut'}
              </Badge>
              <Badge tone={(BATCH_STATUS_META[detailTask.status] ?? { tone: 'slate' }).tone} dot>
                {(BATCH_STATUS_META[detailTask.status] ?? { label: `状态${detailTask.status}` }).label}
              </Badge>
            </div>
          )
        }
        footer={
          <div className="w-full flex flex-wrap items-center justify-between gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => detailBatchNo && void loadDetail(detailBatchNo)}
              disabled={detailLoading || reviewing}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${detailLoading ? 'animate-spin' : ''}`} />
              刷新明细
            </Button>
            <div className="flex items-center gap-2">
              {detailTask?.status === 1 && (
                <>
                  <Button
                    type="button"
                    variant="danger"
                    size="sm"
                    onClick={() => {
                      setRejectReason('');
                      setReviewError('');
                      setRejectModalOpen(true);
                    }}
                    disabled={reviewing}
                  >
                    <XCircle className="h-3.5 w-3.5" />
                    驳回批次
                  </Button>
                  <Button type="button" size="sm" onClick={() => void handleApprove()} disabled={reviewing}>
                    <CheckCircle2 className="h-3.5 w-3.5" />
                    {reviewing ? '执行中...' : '复核通过并执行'}
                  </Button>
                </>
              )}
              <Button type="button" variant="secondary" size="sm" onClick={() => setDetailBatchNo(null)}>
                关闭
              </Button>
            </div>
          </div>
        }
      >
        {detailError && <Alert tone="red">{detailError}</Alert>}
        {reviewError && <Alert tone="red">{reviewError}</Alert>}

        {detailTask && (
          <div className="space-y-4">
            {detailTask.status === 1 && (
              <Alert tone="amber">
                <div className="flex items-center gap-2 text-xs">
                  <ShieldAlert className="h-4 w-4 shrink-0" />
                  <span>
                    双人复核规则（Maker-Checker）：发起人 #{detailTask.operator_id} 不能审批自己提交的批次，需由其他有权限的管理员复核执行。
                  </span>
                </div>
              </Alert>
            )}

            <Card className="p-3.5 text-xs space-y-2">
              <div className="flex flex-wrap gap-4 text-slate-600">
                <span>
                  总数：<strong className="font-mono text-slate-900">{detailTask.total_count ?? 0}</strong>
                </span>
                <span>
                  成功：<strong className="font-mono text-emerald-700">{detailTask.success_count ?? 0}</strong>
                </span>
                <span>
                  失败：<strong className="font-mono text-rose-600">{detailTask.failed_count ?? 0}</strong>
                </span>
                <span>
                  跳过：<strong className="font-mono text-slate-600">{detailTask.skipped_count ?? 0}</strong>
                </span>
              </div>
              <div className="text-slate-600">
                原因：<span className="text-slate-900">{detailTask.reason}</span>
              </div>
              <div>
                <div className="text-slate-500 mb-1">目标变更参数：</div>
                <pre className="rounded-lg bg-slate-900 text-slate-100 p-2.5 text-[11px] font-mono overflow-x-auto">
                  {prettyJSON(detailTask.new_config_payload)}
                </pre>
              </div>
            </Card>

            <div className="space-y-2.5">
              <div className="text-xs font-semibold text-slate-700">
                逐户执行明细与改前 / 改后快照（共 {detailItems.length} 户）
              </div>
              {detailItems.map((it) => {
                const itMeta = ITEM_STATUS_META[it.status] ?? {
                  label: `状态${it.status}`,
                  tone: 'slate' as const,
                };
                return (
                  <Card key={it.id} className="p-3.5 text-xs space-y-2">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span className="font-mono font-semibold text-slate-900">
                          {it.merchant_no || `#${it.merchant_id}`}
                        </span>
                        <span className="text-slate-600">{it.merchant_name}</span>
                        <Badge tone={itMeta.tone} dot>
                          {itMeta.label}
                        </Badge>
                      </div>
                      {it.executed_at && (
                        <span className="font-mono text-[11px] text-slate-400">
                          {formatDateTime(it.executed_at)}
                        </span>
                      )}
                    </div>

                    {it.fail_reason && (
                      <div className="text-rose-600 bg-rose-50 border border-rose-200 rounded-lg px-2.5 py-1.5">
                        说明：{it.fail_reason}
                      </div>
                    )}

                    {(it.before_config || it.after_config) && (
                      <div className="grid grid-cols-1 lg:grid-cols-2 gap-2">
                        <div>
                          <div className="text-[11px] text-slate-500 mb-1">修改前快照</div>
                          <pre className="rounded-lg bg-slate-100 text-slate-800 p-2 text-[11px] font-mono overflow-x-auto max-h-40">
                            {prettyJSON(it.before_config)}
                          </pre>
                        </div>
                        <div>
                          <div className="text-[11px] text-slate-500 mb-1">修改后快照</div>
                          <pre className="rounded-lg bg-emerald-50 text-emerald-950 border border-emerald-200 p-2 text-[11px] font-mono overflow-x-auto max-h-40">
                            {prettyJSON(it.after_config)}
                          </pre>
                        </div>
                      </div>
                    )}
                  </Card>
                );
              })}
            </div>
          </div>
        )}
      </Drawer>

      {/* 驳回理由弹窗 */}
      <Modal
        open={rejectModalOpen}
        onClose={() => setRejectModalOpen(false)}
        title="驳回批量修改任务"
        subtitle={detailTask?.batch_no}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setRejectModalOpen(false)} disabled={reviewing}>
              取消
            </Button>
            <Button type="submit" form="reject-batch-form" variant="danger" size="sm" disabled={reviewing}>
              {reviewing ? '提交中...' : '确认驳回'}
            </Button>
          </>
        }
      >
        <form id="reject-batch-form" onSubmit={handleConfirmReject} className="space-y-3">
          {reviewError && <Alert tone="red">{reviewError}</Alert>}
          <div>
            <Label required>驳回原因</Label>
            <Textarea
              rows={3}
              value={rejectReason}
              onChange={(e) => setRejectReason(e.target.value)}
              placeholder="请填写驳回原因，方便发起人修正参数后重新提单"
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
