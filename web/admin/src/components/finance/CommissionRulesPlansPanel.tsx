import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
} from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type CommissionPlanInfo,
  type CommissionRuleInfo,
  type MerchantInfo,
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
  PercentInput,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { decimalToPercentInput, isValidPercentInput, percentInputToDecimal } from '@/lib/percent';
import {
  BENEFICIARY_TYPE_META,
  COMMISSION_CALC_MODE_META,
  COMMISSION_PAYOUT_MODE_META,
  COMMISSION_SETTLE_CYCLE_META,
  FINANCE_PERMS,
  formatMoneyCell,
  hasAdminPermission,
} from './constants';

type RulePlanSubTab = 'rules' | 'plans';

export function CommissionRulesPlansPanel({
  profile,
  merchants,
  currencies,
}: {
  profile: AdminProfile | null;
  merchants: MerchantInfo[];
  currencies: string[];
}) {
  const canManage = hasAdminPermission(profile, FINANCE_PERMS.COMMISSION_MANAGE);
  const [subTab, setSubTab] = useState<RulePlanSubTab>('rules');

  const merchantMap = useMemo(() => {
    const m = new Map<number, MerchantInfo>();
    for (const item of merchants) m.set(item.id, item);
    return m;
  }, [merchants]);

  // --- 规则筛选与列表 ---
  const [rBeneficiaryType, setRBeneficiaryType] = useState(0);
  const [rBeneficiaryId, setRBeneficiaryId] = useState('');
  const [rCurrency, setRCurrency] = useState('');
  const [rStatus, setRStatus] = useState(0);
  const [rPage, setRPage] = useState(1);
  const [rPageSize, setRPageSize] = useState(20);
  const [rules, setRules] = useState<CommissionRuleInfo[]>([]);
  const [rTotal, setRTotal] = useState(0);
  const [rLoading, setRLoading] = useState(false);
  const [rError, setRError] = useState('');

  // --- 方案筛选与列表 ---
  const [pBeneficiaryType, setPBeneficiaryType] = useState(0);
  const [pBeneficiaryId, setPBeneficiaryId] = useState('');
  const [pCurrency, setPCurrency] = useState('');
  const [pCycle, setPCycle] = useState(0);
  const [pPage, setPPage] = useState(1);
  const [pPageSize, setPPageSize] = useState(20);
  const [plans, setPlans] = useState<CommissionPlanInfo[]>([]);
  const [pTotal, setPTotal] = useState(0);
  const [pLoading, setPLoading] = useState(false);
  const [pError, setPError] = useState('');

  // --- 规则编辑弹窗 ---
  const [ruleModalOpen, setRuleModalOpen] = useState(false);
  const [ruleForm, setRuleForm] = useState({
    id: 0,
    rule_code: '',
    beneficiary_type: 1,
    beneficiary_id: '',
    merchant_id: '0',
    biz_type: 1,
    method_code: '',
    country_code: '',
    currency: currencies[0] || 'BRL',
    calc_mode: 1,
    base_fee_rate: '0',
    base_fixed_fee: '0',
    comm_rate: '0',
    comm_fixed_amount: '0',
    min_comm_amount: '0',
    max_comm_amount: '0',
    priority: '100',
    status: 1,
    remark: '',
  });
  const [ruleSaving, setRuleSaving] = useState(false);
  const [ruleFormErr, setRuleFormErr] = useState('');

  // --- 方案编辑弹窗 ---
  const [planModalOpen, setPlanModalOpen] = useState(false);
  const [planForm, setPlanForm] = useState({
    id: 0,
    plan_code: '',
    beneficiary_type: 1,
    beneficiary_id: '',
    currency: currencies[0] || 'BRL',
    settle_cycle: 3,
    settle_day: '1',
    settle_time: '02:00',
    settle_timezone: 'UTC',
    holiday_defer: true,
    grace_days: '0',
    min_payout_amount: '0',
    deduct_refund: true,
    deduct_dispute: true,
    payout_mode: 1,
    auto_approve: false,
    payout_currency: '',
    payout_target_info: '',
    status: 1,
    remark: '',
  });
  const [planSaving, setPlanSaving] = useState(false);
  const [planFormErr, setPlanFormErr] = useState('');

  const loadRules = useCallback(async () => {
    setRLoading(true);
    setRError('');
    try {
      const res = await adminApi.listFinanceCommissionRules({
        page: rPage,
        page_size: rPageSize,
        beneficiary_type: rBeneficiaryType || undefined,
        beneficiary_id: Number(rBeneficiaryId) || undefined,
        currency: rCurrency || undefined,
        status: rStatus || undefined,
      });
      setRules(res.items ?? []);
      setRTotal(res.total ?? 0);
    } catch (err) {
      setRError(err instanceof Error ? err.message : '加载返佣费率规则失败');
    } finally {
      setRLoading(false);
    }
  }, [rPage, rPageSize, rBeneficiaryType, rBeneficiaryId, rCurrency, rStatus]);

  const loadPlans = useCallback(async () => {
    setPLoading(true);
    setPError('');
    try {
      const res = await adminApi.listFinanceCommissionPlans({
        page: pPage,
        page_size: pPageSize,
        beneficiary_type: pBeneficiaryType || undefined,
        beneficiary_id: Number(pBeneficiaryId) || undefined,
        currency: pCurrency || undefined,
        settle_cycle: pCycle || undefined,
      });
      setPlans(res.items ?? []);
      setPTotal(res.total ?? 0);
    } catch (err) {
      setPError(err instanceof Error ? err.message : '加载返佣结算方案失败');
    } finally {
      setPLoading(false);
    }
  }, [pPage, pPageSize, pBeneficiaryType, pBeneficiaryId, pCurrency, pCycle]);

  useEffect(() => {
    if (subTab === 'rules') void loadRules();
    else void loadPlans();
  }, [subTab, loadRules, loadPlans]);

  const renderBeneficiaryLabel = (bType: number, bId: number) => {
    const m = merchantMap.get(bId);
    const meta = BENEFICIARY_TYPE_META[bType];
    return (
      <div className="flex items-center gap-1.5">
        <Badge tone={meta?.tone ?? 'slate'}>{meta?.label ?? `类型${bType}`}</Badge>
        <span className="text-slate-800 font-medium">
          {m ? `${m.merchant_no} (${m.merchant_name})` : `#${bId}`}
        </span>
      </div>
    );
  };

  const openRuleModal = (existing?: CommissionRuleInfo) => {
    setRuleFormErr('');
    if (existing) {
      setRuleForm({
        id: existing.id,
        rule_code: existing.rule_code,
        beneficiary_type: existing.beneficiary_type,
        beneficiary_id: String(existing.beneficiary_id),
        merchant_id: String(existing.merchant_id),
        biz_type: existing.biz_type,
        method_code: existing.method_code,
        country_code: existing.country_code,
        currency: existing.currency,
        calc_mode: existing.calc_mode,
        base_fee_rate: decimalToPercentInput(existing.base_fee_rate, true) || '0',
        base_fixed_fee: existing.base_fixed_fee,
        comm_rate: decimalToPercentInput(existing.comm_rate, true) || '0',
        comm_fixed_amount: existing.comm_fixed_amount,
        min_comm_amount: existing.min_comm_amount,
        max_comm_amount: existing.max_comm_amount,
        priority: String(existing.priority),
        status: existing.status,
        remark: existing.remark || '',
      });
    } else {
      setRuleForm({
        id: 0,
        rule_code: '',
        beneficiary_type: 1,
        beneficiary_id: '',
        merchant_id: '0',
        biz_type: 1,
        method_code: '',
        country_code: '',
        currency: currencies[0] || 'BRL',
        calc_mode: 1,
        base_fee_rate: '2.5',
        base_fixed_fee: '0',
        comm_rate: '0',
        comm_fixed_amount: '0',
        min_comm_amount: '0',
        max_comm_amount: '0',
        priority: '100',
        status: 1,
        remark: '',
      });
    }
    setRuleModalOpen(true);
  };

  const handleSaveRule = async (e: React.FormEvent) => {
    e.preventDefault();
    setRuleFormErr('');
    const bId = Number(ruleForm.beneficiary_id.trim());
    if (!Number.isInteger(bId) || bId <= 0) {
      setRuleFormErr('请填写或选择合法的受益人 ID（代理或介绍人 ID）');
      return;
    }
    if (
      !isValidPercentInput(ruleForm.base_fee_rate, { max: 100 }) ||
      !isValidPercentInput(ruleForm.comm_rate, { max: 100 })
    ) {
      setRuleFormErr('请填写 0~100 的数字（如 5 表示 5%）');
      return;
    }
    setRuleSaving(true);
    try {
      await adminApi.upsertFinanceCommissionRule({
        id: ruleForm.id || undefined,
        rule_code: ruleForm.rule_code.trim() || undefined,
        beneficiary_type: ruleForm.beneficiary_type,
        beneficiary_id: bId,
        merchant_id: Math.max(0, Number(ruleForm.merchant_id) || 0),
        biz_type: ruleForm.biz_type,
        method_code: ruleForm.method_code.trim().toUpperCase(),
        country_code: ruleForm.country_code.trim().toUpperCase(),
        currency: ruleForm.currency.trim().toUpperCase(),
        calc_mode: ruleForm.calc_mode,
        base_fee_rate: percentInputToDecimal(ruleForm.base_fee_rate, '0'),
        base_fixed_fee: ruleForm.base_fixed_fee.trim() || '0',
        comm_rate: percentInputToDecimal(ruleForm.comm_rate, '0'),
        comm_fixed_amount: ruleForm.comm_fixed_amount.trim() || '0',
        min_comm_amount: ruleForm.min_comm_amount.trim() || '0',
        max_comm_amount: ruleForm.max_comm_amount.trim() || '0',
        priority: Number(ruleForm.priority) || 100,
        status: ruleForm.status,
        remark: ruleForm.remark.trim(),
      });
      setRuleModalOpen(false);
      await loadRules();
    } catch (err) {
      setRuleFormErr(err instanceof Error ? err.message : '保存返佣费率规则失败');
    } finally {
      setRuleSaving(false);
    }
  };

  const openPlanModal = (existing?: CommissionPlanInfo) => {
    setPlanFormErr('');
    if (existing) {
      setPlanForm({
        id: existing.id,
        plan_code: existing.plan_code,
        beneficiary_type: existing.beneficiary_type,
        beneficiary_id: String(existing.beneficiary_id),
        currency: existing.currency,
        settle_cycle: existing.settle_cycle,
        settle_day: String(existing.settle_day),
        settle_time: existing.settle_time || '02:00',
        settle_timezone: existing.settle_timezone || 'UTC',
        holiday_defer: existing.holiday_defer,
        grace_days: String(existing.grace_days),
        min_payout_amount: existing.min_payout_amount,
        deduct_refund: existing.deduct_refund,
        deduct_dispute: existing.deduct_dispute,
        payout_mode: existing.payout_mode,
        auto_approve: existing.auto_approve,
        payout_currency: existing.payout_currency || '',
        payout_target_info: existing.payout_target_info || '',
        status: existing.status,
        remark: existing.remark || '',
      });
    } else {
      setPlanForm({
        id: 0,
        plan_code: '',
        beneficiary_type: 1,
        beneficiary_id: '',
        currency: currencies[0] || 'BRL',
        settle_cycle: 3,
        settle_day: '1',
        settle_time: '02:00',
        settle_timezone: 'UTC',
        holiday_defer: true,
        grace_days: '0',
        min_payout_amount: '100',
        deduct_refund: true,
        deduct_dispute: true,
        payout_mode: 1,
        auto_approve: false,
        payout_currency: '',
        payout_target_info: '',
        status: 1,
        remark: '',
      });
    }
    setPlanModalOpen(true);
  };

  const handleSavePlan = async (e: React.FormEvent) => {
    e.preventDefault();
    setPlanFormErr('');
    const bId = Number(planForm.beneficiary_id.trim());
    if (!Number.isInteger(bId) || bId <= 0) {
      setPlanFormErr('请填写或选择合法的受益人 ID');
      return;
    }
    setPlanSaving(true);
    try {
      const cycle = planForm.settle_cycle;
      const settleDay = cycle === 1 || cycle === 2 ? 0 : Math.max(1, Number(planForm.settle_day) || 1);
      await adminApi.upsertFinanceCommissionPlan({
        id: planForm.id || undefined,
        plan_code: planForm.plan_code.trim() || undefined,
        beneficiary_type: planForm.beneficiary_type,
        beneficiary_id: bId,
        currency: planForm.currency.trim().toUpperCase(),
        settle_cycle: cycle,
        settle_day: settleDay,
        settle_time: planForm.settle_time.trim() || '02:00',
        settle_timezone: planForm.settle_timezone.trim() || 'UTC',
        holiday_defer: planForm.holiday_defer,
        grace_days: Math.max(0, Number(planForm.grace_days) || 0),
        min_payout_amount: planForm.min_payout_amount.trim() || '0',
        deduct_refund: planForm.deduct_refund,
        deduct_dispute: planForm.deduct_dispute,
        payout_mode: planForm.payout_mode,
        auto_approve: planForm.payout_mode === 1 ? planForm.auto_approve : false,
        payout_currency: planForm.payout_currency.trim().toUpperCase() || undefined,
        payout_target_info: planForm.payout_target_info.trim() || undefined,
        status: planForm.status,
        remark: planForm.remark.trim(),
      });
      setPlanModalOpen(false);
      await loadPlans();
    } catch (err) {
      setPlanFormErr(err instanceof Error ? err.message : '保存返佣结算方案失败');
    } finally {
      setPlanSaving(false);
    }
  };

  const beneficiaryCandidates = merchants.filter(
    (m) => m.merchant_type === 1 || m.merchant_type === 3,
  );

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="inline-flex rounded-xl border border-slate-200 bg-slate-50 p-1 gap-1">
          <button
            type="button"
            onClick={() => setSubTab('rules')}
            className={cn(
              'rounded-lg px-3.5 py-1.5 text-xs font-medium transition-all cursor-pointer',
              subTab === 'rules'
                ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                : 'text-slate-600 hover:text-slate-900',
            )}
          >
            返佣费率规则（三模式）
          </button>
          <button
            type="button"
            onClick={() => setSubTab('plans')}
            className={cn(
              'rounded-lg px-3.5 py-1.5 text-xs font-medium transition-all cursor-pointer',
              subTab === 'plans'
                ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                : 'text-slate-600 hover:text-slate-900',
            )}
          >
            定时返佣结算方案
          </button>
        </div>

        {canManage && (
          <Button
            type="button"
            size="sm"
            onClick={() => (subTab === 'rules' ? openRuleModal() : openPlanModal())}
          >
            <Plus className="h-3.5 w-3.5" />
            {subTab === 'rules' ? '新增返佣规则' : '配置结算方案'}
          </Button>
        )}
      </div>

      {subTab === 'rules' && (
        <div className="space-y-4">
          <Card className="p-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
              <Select
                value={rBeneficiaryType}
                onChange={(e) => {
                  setRBeneficiaryType(Number(e.target.value));
                  setRPage(1);
                }}
              >
                <option value={0}>全部受益人类型</option>
                <option value={1}>1 - 代理</option>
                <option value={2}>2 - 介绍人</option>
              </Select>
              <Input
                type="number"
                min={1}
                value={rBeneficiaryId}
                onChange={(e) => {
                  setRBeneficiaryId(e.target.value);
                  setRPage(1);
                }}
                placeholder="受益人 ID"
              />
              <Select
                value={rCurrency}
                onChange={(e) => {
                  setRCurrency(e.target.value);
                  setRPage(1);
                }}
              >
                <option value="">全部币种</option>
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
              <Select
                value={rStatus}
                onChange={(e) => {
                  setRStatus(Number(e.target.value));
                  setRPage(1);
                }}
              >
                <option value={0}>全部状态</option>
                <option value={1}>1 - 启用</option>
                <option value={2}>2 - 停用</option>
              </Select>
              <div className="flex items-center justify-end gap-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setRBeneficiaryType(0);
                    setRBeneficiaryId('');
                    setRCurrency('');
                    setRStatus(0);
                    setRPage(1);
                  }}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void loadRules()}
                  disabled={rLoading}
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', rLoading && 'animate-spin')} />
                </Button>
              </div>
            </div>
          </Card>

          {rError && <Alert tone="red">{rError}</Alert>}

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                    <th className="py-3 px-3.5 font-medium">规则编码 / 优先级</th>
                    <th className="py-3 px-3.5 font-medium">受益人</th>
                    <th className="py-3 px-3.5 font-medium">范围（商户 / 业务 / 方式 / 币种）</th>
                    <th className="py-3 px-3.5 font-medium">计佣模式与参数</th>
                    <th className="py-3 px-3.5 font-medium">保底 / 封顶</th>
                    <th className="py-3 px-3.5 font-medium">状态</th>
                    <th className="py-3 px-3.5 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {rules.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-12 text-center text-slate-400">
                        {rLoading ? '加载中...' : '暂无返佣费率规则'}
                      </td>
                    </tr>
                  ) : (
                    rules.map((row) => (
                      <tr key={row.id} className="hover:bg-slate-50/70">
                        <td className="py-3 px-3.5 font-mono">
                          <div className="font-semibold text-slate-900">{row.rule_code}</div>
                          <div className="text-[11px] text-slate-400">优先级 {row.priority}</div>
                        </td>
                        <td className="py-3 px-3.5">
                          {renderBeneficiaryLabel(row.beneficiary_type, row.beneficiary_id)}
                        </td>
                        <td className="py-3 px-3.5 font-mono">
                          <div>
                            {row.merchant_id > 0 ? `商户 #${row.merchant_id}` : '全绑定商户通用'} ·{' '}
                            {row.biz_type === 1 ? '代收' : '代付'}
                          </div>
                          <div className="text-[11px] text-slate-500">
                            {row.method_code || 'ALL'} / {row.country_code || 'ALL'} / {row.currency}
                          </div>
                        </td>
                        <td className="py-3 px-3.5 font-mono">
                          <div className="font-medium text-slate-800">
                            {COMMISSION_CALC_MODE_META[row.calc_mode] ?? `模式${row.calc_mode}`}
                          </div>
                          <div className="text-[11px] text-slate-500">
                            {row.calc_mode === 1
                              ? `底价率 ${row.base_fee_rate} + 固定 ${formatMoneyCell(row.base_fixed_fee)}`
                              : `比例 ${row.comm_rate} + 固定 ${formatMoneyCell(row.comm_fixed_amount)}`}
                          </div>
                        </td>
                        <td className="py-3 px-3.5 font-mono text-slate-600">
                          {formatMoneyCell(row.min_comm_amount)} ~{' '}
                          {Number(row.max_comm_amount) > 0 ? formatMoneyCell(row.max_comm_amount) : '不限'}
                        </td>
                        <td className="py-3 px-3.5">
                          <Badge tone={row.status === 1 ? 'green' : 'slate'} dot>
                            {row.status === 1 ? '启用' : '停用'}
                          </Badge>
                        </td>
                        <td className="py-3 px-3.5 text-right">
                          {canManage ? (
                            <Button
                              type="button"
                              size="sm"
                              variant="ghost"
                              onClick={() => openRuleModal(row)}
                            >
                              <Pencil className="h-3.5 w-3.5" />
                              编辑
                            </Button>
                          ) : (
                            <span className="text-slate-400">-</span>
                          )}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={rTotal}
              page={rPage}
              pageSize={rPageSize}
              loading={rLoading}
              unit="条规则"
              onPageChange={setRPage}
              onPageSizeChange={(nextSize) => {
                setRPageSize(nextSize);
                setRPage(1);
              }}
            />
          </Card>
        </div>
      )}

      {subTab === 'plans' && (
        <div className="space-y-4">
          <Card className="p-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
              <Select
                value={pBeneficiaryType}
                onChange={(e) => {
                  setPBeneficiaryType(Number(e.target.value));
                  setPPage(1);
                }}
              >
                <option value={0}>全部受益人类型</option>
                <option value={1}>1 - 代理</option>
                <option value={2}>2 - 介绍人</option>
              </Select>
              <Input
                type="number"
                min={1}
                value={pBeneficiaryId}
                onChange={(e) => {
                  setPBeneficiaryId(e.target.value);
                  setPPage(1);
                }}
                placeholder="受益人 ID"
              />
              <Select
                value={pCurrency}
                onChange={(e) => {
                  setPCurrency(e.target.value);
                  setPPage(1);
                }}
              >
                <option value="">全部币种</option>
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
              <Select
                value={pCycle}
                onChange={(e) => {
                  setPCycle(Number(e.target.value));
                  setPPage(1);
                }}
              >
                <option value={0}>全部结算周期</option>
                {Object.entries(COMMISSION_SETTLE_CYCLE_META).map(([k, label]) => (
                  <option key={k} value={k}>
                    {k} - {label}
                  </option>
                ))}
              </Select>
              <div className="flex items-center justify-end gap-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setPBeneficiaryType(0);
                    setPBeneficiaryId('');
                    setPCurrency('');
                    setPCycle(0);
                    setPPage(1);
                  }}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void loadPlans()}
                  disabled={pLoading}
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', pLoading && 'animate-spin')} />
                </Button>
              </div>
            </div>
          </Card>

          {pError && <Alert tone="red">{pError}</Alert>}

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                    <th className="py-3 px-3.5 font-medium">方案编码 / 更新时间</th>
                    <th className="py-3 px-3.5 font-medium">受益人 / 币种</th>
                    <th className="py-3 px-3.5 font-medium">结算周期与窗口</th>
                    <th className="py-3 px-3.5 font-medium text-right">起付门槛 / 宽限天数</th>
                    <th className="py-3 px-3.5 font-medium">发放模式与倒扣策略</th>
                    <th className="py-3 px-3.5 font-medium">状态</th>
                    <th className="py-3 px-3.5 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {plans.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-12 text-center text-slate-400">
                        {pLoading ? '加载中...' : '暂无定时返佣结算方案'}
                      </td>
                    </tr>
                  ) : (
                    plans.map((row) => (
                      <tr key={row.id} className="hover:bg-slate-50/70">
                        <td className="py-3 px-3.5 font-mono">
                          <div className="font-semibold text-slate-900">{row.plan_code}</div>
                          <div className="text-[11px] text-slate-400">{formatDateTime(row.updated_at)}</div>
                        </td>
                        <td className="py-3 px-3.5">
                          {renderBeneficiaryLabel(row.beneficiary_type, row.beneficiary_id)}
                          <div className="mt-1">
                            <Badge tone="slate">{row.currency}</Badge>
                          </div>
                        </td>
                        <td className="py-3 px-3.5">
                          <div className="font-medium text-slate-800">
                            {COMMISSION_SETTLE_CYCLE_META[row.settle_cycle] ?? `周期${row.settle_cycle}`}{' '}
                            {row.settle_day > 0 ? `(第 ${row.settle_day} 日)` : ''}
                          </div>
                          <div className="text-[11px] font-mono text-slate-500">
                            {row.settle_time} {row.settle_timezone} · {row.holiday_defer ? '节假日顺延' : '不顺延'}
                          </div>
                        </td>
                        <td className="py-3 px-3.5 text-right font-mono">
                          <div className="font-medium text-slate-900">
                            {formatMoneyCell(row.min_payout_amount)} {row.currency}
                          </div>
                          <div className="text-[11px] text-slate-400">宽限 {row.grace_days} 天</div>
                        </td>
                        <td className="py-3 px-3.5">
                          <div className="text-slate-800">
                            {COMMISSION_PAYOUT_MODE_META[row.payout_mode] ?? `模式${row.payout_mode}`}
                            {row.auto_approve && ' (免审自动)'}
                          </div>
                          <div className="text-[11px] text-slate-500">
                            {row.deduct_refund ? '退款倒扣' : '不扣退款'} ·{' '}
                            {row.deduct_dispute ? '拒付倒扣' : '不扣拒付'}
                          </div>
                        </td>
                        <td className="py-3 px-3.5">
                          <Badge tone={row.status === 1 ? 'green' : 'slate'} dot>
                            {row.status === 1 ? '启用' : '停用'}
                          </Badge>
                        </td>
                        <td className="py-3 px-3.5 text-right">
                          {canManage ? (
                            <Button
                              type="button"
                              size="sm"
                              variant="ghost"
                              onClick={() => openPlanModal(row)}
                            >
                              <Pencil className="h-3.5 w-3.5" />
                              编辑
                            </Button>
                          ) : (
                            <span className="text-slate-400">-</span>
                          )}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={pTotal}
              page={pPage}
              pageSize={pPageSize}
              loading={pLoading}
              unit="个方案"
              onPageChange={setPPage}
              onPageSizeChange={(nextSize) => {
                setPPageSize(nextSize);
                setPPage(1);
              }}
            />
          </Card>
        </div>
      )}

      {/* 返佣规则编辑弹窗 */}
      <Modal
        open={ruleModalOpen}
        onClose={() => setRuleModalOpen(false)}
        title={ruleForm.id > 0 ? '编辑返佣费率规则' : '新增返佣费率规则'}
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setRuleModalOpen(false)} disabled={ruleSaving}>
              取消
            </Button>
            <Button type="submit" form="commission-rule-form" disabled={ruleSaving}>
              {ruleSaving ? '保存中...' : '保存规则'}
            </Button>
          </>
        }
      >
        <form id="commission-rule-form" onSubmit={(e) => void handleSaveRule(e)} className="space-y-3.5">
          {ruleFormErr && <Alert tone="red">{ruleFormErr}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label required>受益人类型</Label>
              <Select
                value={ruleForm.beneficiary_type}
                onChange={(e) => setRuleForm((p) => ({ ...p, beneficiary_type: Number(e.target.value) }))}
              >
                <option value={1}>1 - 代理</option>
                <option value={2}>2 - 介绍人</option>
              </Select>
            </div>
            <div>
              <Label>快捷选择代理/介绍人</Label>
              <Select
                value={beneficiaryCandidates.some((m) => String(m.id) === ruleForm.beneficiary_id) ? ruleForm.beneficiary_id : ''}
                onChange={(e) => {
                  if (e.target.value) setRuleForm((p) => ({ ...p, beneficiary_id: e.target.value }));
                }}
              >
                <option value="">-- 选择或手填 ID --</option>
                {beneficiaryCandidates.map((m) => (
                  <option key={m.id} value={String(m.id)}>
                    #{m.id} · {m.merchant_no} ({m.merchant_name})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>受益人 ID</Label>
              <Input
                type="number"
                min={1}
                value={ruleForm.beneficiary_id}
                onChange={(e) => setRuleForm((p) => ({ ...p, beneficiary_id: e.target.value }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div>
              <Label>指定商户 ID (0=全部)</Label>
              <Input
                type="number"
                min={0}
                value={ruleForm.merchant_id}
                onChange={(e) => setRuleForm((p) => ({ ...p, merchant_id: e.target.value }))}
              />
            </div>
            <div>
              <Label required>业务类型</Label>
              <Select
                value={ruleForm.biz_type}
                onChange={(e) => setRuleForm((p) => ({ ...p, biz_type: Number(e.target.value) }))}
              >
                <option value={1}>1 - 代收</option>
                <option value={2}>2 - 代付</option>
              </Select>
            </div>
            <div>
              <Label required>交易币种</Label>
              <Select
                value={ruleForm.currency}
                onChange={(e) => setRuleForm((p) => ({ ...p, currency: e.target.value }))}
              >
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>匹配优先级 (越小越优先)</Label>
              <Input
                type="number"
                value={ruleForm.priority}
                onChange={(e) => setRuleForm((p) => ({ ...p, priority: e.target.value }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label>交易方式编码 (空=全方式)</Label>
              <Input
                value={ruleForm.method_code}
                onChange={(e) => setRuleForm((p) => ({ ...p, method_code: e.target.value }))}
                placeholder="PIX / CARD_VISA"
              />
            </div>
            <div>
              <Label>国家码 ISO2 (空=全国家)</Label>
              <CountrySelect
                value={ruleForm.country_code}
                emptyLabel="全国家（不限）"
                onChange={(v) => setRuleForm((p) => ({ ...p, country_code: v }))}
              />
            </div>
            <div>
              <Label required>计佣模式</Label>
              <Select
                value={ruleForm.calc_mode}
                onChange={(e) => setRuleForm((p) => ({ ...p, calc_mode: Number(e.target.value) }))}
              >
                <option value={1}>1 - 底价差价（商户费-底价）</option>
                <option value={2}>2 - 交易额比例 + 单笔固定</option>
                <option value={3}>3 - 平台毛利分成</option>
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div>
              <Label>底价比例 (模式1)</Label>
              <PercentInput
                disabled={ruleForm.calc_mode !== 1}
                value={ruleForm.base_fee_rate}
                onChange={(e) => setRuleForm((p) => ({ ...p, base_fee_rate: e.target.value }))}
                placeholder="如 2.5"
              />
            </div>
            <div>
              <Label>底价固定费 (模式1)</Label>
              <Input
                disabled={ruleForm.calc_mode !== 1}
                value={ruleForm.base_fixed_fee}
                onChange={(e) => setRuleForm((p) => ({ ...p, base_fixed_fee: e.target.value }))}
              />
            </div>
            <div>
              <Label>抽佣/分成比例 (模式2/3)</Label>
              <PercentInput
                disabled={ruleForm.calc_mode === 1}
                value={ruleForm.comm_rate}
                onChange={(e) => setRuleForm((p) => ({ ...p, comm_rate: e.target.value }))}
                placeholder="如 10"
              />
            </div>
            <div>
              <Label>单笔固定佣金 (模式2)</Label>
              <Input
                disabled={ruleForm.calc_mode !== 2}
                value={ruleForm.comm_fixed_amount}
                onChange={(e) => setRuleForm((p) => ({ ...p, comm_fixed_amount: e.target.value }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label>单笔保底金额 (0=不限)</Label>
              <Input
                value={ruleForm.min_comm_amount}
                onChange={(e) => setRuleForm((p) => ({ ...p, min_comm_amount: e.target.value }))}
              />
            </div>
            <div>
              <Label>单笔封顶金额 (0=不限)</Label>
              <Input
                value={ruleForm.max_comm_amount}
                onChange={(e) => setRuleForm((p) => ({ ...p, max_comm_amount: e.target.value }))}
              />
            </div>
            <div>
              <Label>状态</Label>
              <Select
                value={ruleForm.status}
                onChange={(e) => setRuleForm((p) => ({ ...p, status: Number(e.target.value) }))}
              >
                <option value={1}>1 - 启用</option>
                <option value={2}>2 - 停用</option>
              </Select>
            </div>
          </div>

          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={ruleForm.remark}
              onChange={(e) => setRuleForm((p) => ({ ...p, remark: e.target.value }))}
            />
          </div>
        </form>
      </Modal>

      {/* 返佣定时结算方案编辑弹窗 */}
      <Modal
        open={planModalOpen}
        onClose={() => setPlanModalOpen(false)}
        title={planForm.id > 0 ? '编辑定时返佣结算方案' : '新增/覆盖定时返佣结算方案'}
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setPlanModalOpen(false)} disabled={planSaving}>
              取消
            </Button>
            <Button type="submit" form="commission-plan-form" disabled={planSaving}>
              {planSaving ? '保存中...' : '保存方案'}
            </Button>
          </>
        }
      >
        <form id="commission-plan-form" onSubmit={(e) => void handleSavePlan(e)} className="space-y-3.5">
          {planFormErr && <Alert tone="red">{planFormErr}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
            <div>
              <Label required>受益人类型</Label>
              <Select
                value={planForm.beneficiary_type}
                onChange={(e) => setPlanForm((p) => ({ ...p, beneficiary_type: Number(e.target.value) }))}
              >
                <option value={1}>1 - 代理</option>
                <option value={2}>2 - 介绍人</option>
              </Select>
            </div>
            <div>
              <Label>快捷选择</Label>
              <Select
                value={beneficiaryCandidates.some((m) => String(m.id) === planForm.beneficiary_id) ? planForm.beneficiary_id : ''}
                onChange={(e) => {
                  if (e.target.value) setPlanForm((p) => ({ ...p, beneficiary_id: e.target.value }));
                }}
              >
                <option value="">-- 选择 --</option>
                {beneficiaryCandidates.map((m) => (
                  <option key={m.id} value={String(m.id)}>
                    #{m.id} · {m.merchant_no}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>受益人 ID</Label>
              <Input
                type="number"
                min={1}
                value={planForm.beneficiary_id}
                onChange={(e) => setPlanForm((p) => ({ ...p, beneficiary_id: e.target.value }))}
              />
            </div>
            <div>
              <Label required>计佣币种</Label>
              <Select
                value={planForm.currency}
                onChange={(e) => setPlanForm((p) => ({ ...p, currency: e.target.value }))}
              >
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div>
              <Label required>结算周期</Label>
              <Select
                value={planForm.settle_cycle}
                onChange={(e) => setPlanForm((p) => ({ ...p, settle_cycle: Number(e.target.value) }))}
              >
                <option value={1}>1 - 实时 T+0</option>
                <option value={2}>2 - 日结</option>
                <option value={3}>3 - 周结</option>
                <option value={4}>4 - 双周结</option>
                <option value={5}>5 - 月结</option>
              </Select>
            </div>
            <div>
              <Label>执行日 (周1-7 / 月1-28)</Label>
              <Input
                type="number"
                min={0}
                max={28}
                disabled={planForm.settle_cycle === 1 || planForm.settle_cycle === 2}
                value={planForm.settle_cycle <= 2 ? '0' : planForm.settle_day}
                onChange={(e) => setPlanForm((p) => ({ ...p, settle_day: e.target.value }))}
              />
            </div>
            <div>
              <Label required>出单时间 (HH:mm)</Label>
              <Input
                value={planForm.settle_time}
                onChange={(e) => setPlanForm((p) => ({ ...p, settle_time: e.target.value }))}
              />
            </div>
            <div>
              <Label required>IANA 时区</Label>
              <Input
                value={planForm.settle_timezone}
                onChange={(e) => setPlanForm((p) => ({ ...p, settle_timezone: e.target.value }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div>
              <Label>最低起付门槛</Label>
              <Input
                value={planForm.min_payout_amount}
                onChange={(e) => setPlanForm((p) => ({ ...p, min_payout_amount: e.target.value }))}
              />
            </div>
            <div>
              <Label>宽限冷却天数</Label>
              <Input
                type="number"
                min={0}
                value={planForm.grace_days}
                onChange={(e) => setPlanForm((p) => ({ ...p, grace_days: e.target.value }))}
              />
            </div>
            <div>
              <Label required>发放方式</Label>
              <Select
                value={planForm.payout_mode}
                onChange={(e) => {
                  const m = Number(e.target.value);
                  setPlanForm((p) => ({
                    ...p,
                    payout_mode: m,
                    auto_approve: m === 1 ? p.auto_approve : false,
                  }));
                }}
              >
                <option value={1}>1 - 入托管可用余额</option>
                <option value={2}>2 - 财务线下 / USDT 打款</option>
              </Select>
            </div>
            <div>
              <Label>打款目标币种</Label>
              <Input
                value={planForm.payout_currency}
                onChange={(e) => setPlanForm((p) => ({ ...p, payout_currency: e.target.value }))}
                placeholder="默认同计佣币种"
              />
            </div>
          </div>

          <div className="flex flex-wrap gap-4 text-xs text-slate-700 pt-1">
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={planForm.holiday_defer}
                onChange={(e) => setPlanForm((p) => ({ ...p, holiday_defer: e.target.checked }))}
              />
              遇节假日顺延出单
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={planForm.deduct_refund}
                onChange={(e) => setPlanForm((p) => ({ ...p, deduct_refund: e.target.checked }))}
              />
              退款倒扣佣金
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={planForm.deduct_dispute}
                onChange={(e) => setPlanForm((p) => ({ ...p, deduct_dispute: e.target.checked }))}
              />
              拒付倒扣佣金
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                disabled={planForm.payout_mode !== 1}
                checked={planForm.payout_mode === 1 && planForm.auto_approve}
                onChange={(e) => setPlanForm((p) => ({ ...p, auto_approve: e.target.checked }))}
              />
              免审自动出单待发放（仅入余额可用）
            </label>
          </div>

          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={planForm.remark}
              onChange={(e) => setPlanForm((p) => ({ ...p, remark: e.target.value }))}
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
