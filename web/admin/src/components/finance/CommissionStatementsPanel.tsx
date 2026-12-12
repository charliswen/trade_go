import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  CheckCircle2,
  Plus,
  RefreshCw,
  RotateCcw,
  Send,
} from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type CommissionRecordInfo,
  type CommissionStatementInfo,
  type MerchantInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Label,
  Modal,
  PaginationBar,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  BENEFICIARY_TYPE_META,
  COMMISSION_CALC_MODE_META,
  COMMISSION_PAYOUT_MODE_META,
  COMMISSION_RECORD_STATUS_META,
  COMMISSION_SETTLE_CYCLE_META,
  COMMISSION_STATEMENT_STATUS_META,
  FINANCE_PERMS,
  formatMoneyCell,
  hasAdminPermission,
} from './constants';

type StatementSubTab = 'statements' | 'commissions';

export function CommissionStatementsPanel({
  profile,
  merchants,
  currencies,
}: {
  profile: AdminProfile | null;
  merchants: MerchantInfo[];
  currencies: string[];
}) {
  const canManage = hasAdminPermission(profile, FINANCE_PERMS.COMMISSION_MANAGE);
  const canApprove = hasAdminPermission(profile, FINANCE_PERMS.COMMISSION_APPROVE);

  const [subTab, setSubTab] = useState<StatementSubTab>('statements');
  const merchantMap = useMemo(() => {
    const m = new Map<number, MerchantInfo>();
    for (const item of merchants) m.set(item.id, item);
    return m;
  }, [merchants]);

  // --- 结算单查询 ---
  const [sBeneficiaryType, setSBeneficiaryType] = useState(0);
  const [sBeneficiaryId, setSBeneficiaryId] = useState('');
  const [sStatus, setSStatus] = useState(0);
  const [sPeriodKey, setSPeriodKey] = useState('');
  const [sCurrency, setSCurrency] = useState('');
  const [sPage, setSPage] = useState(1);
  const [sPageSize, setSPageSize] = useState(20);
  const [statements, setStatements] = useState<CommissionStatementInfo[]>([]);
  const [sTotal, setSTotal] = useState(0);
  const [sLoading, setSLoading] = useState(false);
  const [sError, setSError] = useState('');

  // --- 分润明细查询 ---
  const [cBeneficiaryType, setCBeneficiaryType] = useState(0);
  const [cBeneficiaryId, setCBeneficiaryId] = useState('');
  const [cCurrency, setCCurrency] = useState('');
  const [cStatus, setCStatus] = useState(0);
  const [cStatementNo, setCStatementNo] = useState('');
  const [cBizNo, setCBizNo] = useState('');
  const [cPage, setCPage] = useState(1);
  const [cPageSize, setCPageSize] = useState(20);
  const [commissions, setCommissions] = useState<CommissionRecordInfo[]>([]);
  const [cTotal, setCTotal] = useState(0);
  const [cLoading, setCLoading] = useState(false);
  const [cError, setCError] = useState('');

  // --- 生成结算单弹窗 ---
  const [genOpen, setGenOpen] = useState(false);
  const [genForm, setGenForm] = useState({
    beneficiary_type: 1,
    beneficiary_id: '',
    currency: currencies[0] || 'BRL',
    period_key: '',
    period_start_at: '',
    period_end_at: '',
    carry_over_in_amount: '',
    manual_adjust_amount: '',
    remark: '',
  });
  const [genSaving, setGenSaving] = useState(false);
  const [genErr, setGenErr] = useState('');

  // --- 审核弹窗 ---
  const [reviewStmt, setReviewStmt] = useState<CommissionStatementInfo | null>(null);
  const [rAction, setRAction] = useState<1 | 2>(1);
  const [rAdjustAmt, setRAdjustAmt] = useState('');
  const [rRemark, setRRemark] = useState('');
  const [reviewing, setReviewing] = useState(false);
  const [reviewErr, setReviewErr] = useState('');

  // --- 发放弹窗 ---
  const [payStmt, setPayStmt] = useState<CommissionStatementInfo | null>(null);
  const [pCurrency, setPCurrency] = useState('');
  const [pFxRate, setPFxRate] = useState('');
  const [pVoucher, setPVoucher] = useState('');
  const [pRemark, setPRemark] = useState('');
  const [paying, setPaying] = useState(false);
  const [payErr, setPayErr] = useState('');
  const [runningDue, setRunningDue] = useState(false);
  const [runDueMsg, setRunDueMsg] = useState('');

  const loadStatements = useCallback(async () => {
    setSLoading(true);
    setSError('');
    try {
      const res = await adminApi.listFinanceCommissionStatements({
        page: sPage,
        page_size: sPageSize,
        beneficiary_type: sBeneficiaryType || undefined,
        beneficiary_id: Number(sBeneficiaryId) || undefined,
        status: sStatus || undefined,
        period_key: sPeriodKey.trim() || undefined,
        currency: sCurrency || undefined,
      });
      setStatements(res.items ?? []);
      setSTotal(res.total ?? 0);
    } catch (err) {
      setSError(err instanceof Error ? err.message : '加载返佣结算单失败');
    } finally {
      setSLoading(false);
    }
  }, [sPage, sPageSize, sBeneficiaryType, sBeneficiaryId, sStatus, sPeriodKey, sCurrency]);

  const loadCommissions = useCallback(async () => {
    setCLoading(true);
    setCError('');
    try {
      const res = await adminApi.listFinanceCommissions({
        page: cPage,
        page_size: cPageSize,
        beneficiary_type: cBeneficiaryType || undefined,
        beneficiary_id: Number(cBeneficiaryId) || undefined,
        currency: cCurrency || undefined,
        status: cStatus || undefined,
        statement_no: cStatementNo.trim() || undefined,
        biz_no: cBizNo.trim() || undefined,
      });
      setCommissions(res.items ?? []);
      setCTotal(res.total ?? 0);
    } catch (err) {
      setCError(err instanceof Error ? err.message : '加载分润明细台账失败');
    } finally {
      setCLoading(false);
    }
  }, [cPage, cPageSize, cBeneficiaryType, cBeneficiaryId, cCurrency, cStatus, cStatementNo, cBizNo]);

  useEffect(() => {
    if (subTab === 'statements') void loadStatements();
    else void loadCommissions();
  }, [subTab, loadStatements, loadCommissions]);

  const handleRunDueStatements = async () => {
    setRunningDue(true);
    setRunDueMsg('');
    setSError('');
    try {
      const res = await adminApi.runFinanceDueCommissionStatements({ limit: 100 });
      setRunDueMsg(
        `周期返佣扫描完成：新生成 ${res.generated_count ?? 0} 张结算单，跳过 ${res.skipped_count ?? 0} 项，失败 ${res.failed_count ?? 0} 项。`,
      );
      await loadStatements();
    } catch (err) {
      setSError(err instanceof Error ? err.message : '触发周期返佣自动出单失败');
    } finally {
      setRunningDue(false);
    }
  };

  const handleGenerate = async (e: React.FormEvent) => {
    e.preventDefault();
    setGenErr('');
    const bId = Number(genForm.beneficiary_id.trim());
    if (!Number.isInteger(bId) || bId <= 0) {
      setGenErr('请填写或选择合法的受益人 ID');
      return;
    }
    if (!genForm.period_key.trim() || !genForm.period_start_at || !genForm.period_end_at) {
      setGenErr('请填写账期键与起止时间');
      return;
    }
    const startISO = new Date(genForm.period_start_at).toISOString();
    const endISO = new Date(genForm.period_end_at).toISOString();
    setGenSaving(true);
    try {
      await adminApi.generateFinanceCommissionStatement({
        beneficiary_type: genForm.beneficiary_type,
        beneficiary_id: bId,
        currency: genForm.currency.trim().toUpperCase(),
        period_key: genForm.period_key.trim(),
        period_start_at: startISO,
        period_end_at: endISO,
        carry_over_in_amount: genForm.carry_over_in_amount.trim() || undefined,
        manual_adjust_amount: genForm.manual_adjust_amount.trim() || undefined,
        remark: genForm.remark.trim() || undefined,
      });
      setGenOpen(false);
      setSPage(1);
      await loadStatements();
    } catch (err) {
      setGenErr(err instanceof Error ? err.message : '生成周期返佣结算单失败');
    } finally {
      setGenSaving(false);
    }
  };

  const handleReview = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!reviewStmt) return;
    if (rAction === 2 && !rRemark.trim()) {
      setReviewErr('驳回结算单时必须填写驳回原因');
      return;
    }
    setReviewing(true);
    setReviewErr('');
    try {
      await adminApi.reviewFinanceCommissionStatement(reviewStmt.statement_no, {
        action: rAction,
        manual_adjust_amount: rAction === 1 && rAdjustAmt.trim() ? rAdjustAmt.trim() : undefined,
        remark: rRemark.trim() || undefined,
      });
      setReviewStmt(null);
      await loadStatements();
    } catch (err) {
      setReviewErr(err instanceof Error ? err.message : '审核返佣结算单失败');
    } finally {
      setReviewing(false);
    }
  };

  const handlePay = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!payStmt) return;
    if (payStmt.payout_mode === 2 && !pVoucher.trim()) {
      setPayErr('线下/USDT 打款模式下必须填写打款凭证或 TxHash');
      return;
    }
    setPaying(true);
    setPayErr('');
    try {
      await adminApi.payFinanceCommissionStatement(payStmt.statement_no, {
        payout_currency: pCurrency.trim().toUpperCase() || undefined,
        fx_rate: pFxRate.trim() || undefined,
        voucher_url: pVoucher.trim() || undefined,
        remark: pRemark.trim() || undefined,
      });
      setPayStmt(null);
      await loadStatements();
    } catch (err) {
      setPayErr(err instanceof Error ? err.message : '发放返佣结算单失败');
    } finally {
      setPaying(false);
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
            onClick={() => setSubTab('statements')}
            className={cn(
              'rounded-lg px-3.5 py-1.5 text-xs font-medium transition-all cursor-pointer',
              subTab === 'statements'
                ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                : 'text-slate-600 hover:text-slate-900',
            )}
          >
            周期返佣结算单
          </button>
          <button
            type="button"
            onClick={() => setSubTab('commissions')}
            className={cn(
              'rounded-lg px-3.5 py-1.5 text-xs font-medium transition-all cursor-pointer',
              subTab === 'commissions'
                ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                : 'text-slate-600 hover:text-slate-900',
            )}
          >
            代理/介绍人分润明细台账
          </button>
        </div>

        {canManage && subTab === 'statements' && (
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              size="sm"
              variant="secondary"
              disabled={runningDue}
              onClick={() => void handleRunDueStatements()}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${runningDue ? 'animate-spin' : ''}`} />
              {runningDue ? '出单扫描中…' : '触发到期自动出单'}
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={() => {
                const now = new Date();
                const weekAgo = new Date(now.getTime() - 7 * 86400 * 1000);
                setGenForm({
                  beneficiary_type: 1,
                  beneficiary_id: beneficiaryCandidates[0]?.id ? String(beneficiaryCandidates[0].id) : '',
                  currency: currencies[0] || 'BRL',
                  period_key: `${now.getUTCFullYear()}-${String(now.getUTCMonth() + 1).padStart(2, '0')}`,
                  period_start_at: weekAgo.toISOString().slice(0, 16),
                  period_end_at: now.toISOString().slice(0, 16),
                  carry_over_in_amount: '',
                  manual_adjust_amount: '',
                  remark: '',
                });
                setGenErr('');
                setGenOpen(true);
              }}
            >
              <Plus className="h-3.5 w-3.5" />
              汇总生成结算单
            </Button>
          </div>
        )}
      </div>

      {runDueMsg && <Alert tone="green">{runDueMsg}</Alert>}

      {subTab === 'statements' && (
        <div className="space-y-4">
          <Card className="p-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
              <Select
                value={sBeneficiaryType}
                onChange={(e) => {
                  setSBeneficiaryType(Number(e.target.value));
                  setSPage(1);
                }}
              >
                <option value={0}>全部受益人类型</option>
                <option value={1}>1 - 代理</option>
                <option value={2}>2 - 介绍人</option>
              </Select>
              <Input
                type="number"
                min={1}
                value={sBeneficiaryId}
                onChange={(e) => {
                  setSBeneficiaryId(e.target.value);
                  setSPage(1);
                }}
                placeholder="受益人 ID"
              />
              <Select
                value={sCurrency}
                onChange={(e) => {
                  setSCurrency(e.target.value);
                  setSPage(1);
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
                value={sStatus}
                onChange={(e) => {
                  setSStatus(Number(e.target.value));
                  setSPage(1);
                }}
              >
                <option value={0}>全部状态</option>
                <option value={1}>1 - 待财务复核</option>
                <option value={2}>2 - 已通过待发放</option>
                <option value={3}>3 - 已发放完结</option>
                <option value={4}>4 - 未达门槛滚存</option>
                <option value={5}>5 - 已驳回</option>
              </Select>
              <Input
                value={sPeriodKey}
                onChange={(e) => {
                  setSPeriodKey(e.target.value);
                  setSPage(1);
                }}
                placeholder="账期键 (如 2026-W49)"
              />
              <div className="flex items-center justify-end gap-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setSBeneficiaryType(0);
                    setSBeneficiaryId('');
                    setSCurrency('');
                    setSStatus(0);
                    setSPeriodKey('');
                    setSPage(1);
                  }}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void loadStatements()}
                  disabled={sLoading}
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', sLoading && 'animate-spin')} />
                </Button>
              </div>
            </div>
          </Card>

          {sError && <Alert tone="red">{sError}</Alert>}

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                    <th className="py-3 px-3.5 font-medium">结算单号 / 账期</th>
                    <th className="py-3 px-3.5 font-medium">受益人</th>
                    <th className="py-3 px-3.5 font-medium text-right">上期滚存 / 本期毛利 / 倒扣</th>
                    <th className="py-3 px-3.5 font-medium text-right">净应付 / 实发金额</th>
                    <th className="py-3 px-3.5 font-medium">发放方式 / 凭证</th>
                    <th className="py-3 px-3.5 font-medium">状态</th>
                    <th className="py-3 px-3.5 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {statements.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-12 text-center text-slate-400">
                        {sLoading ? '加载中...' : '暂无返佣周期结算单'}
                      </td>
                    </tr>
                  ) : (
                    statements.map((row) => {
                      const st = COMMISSION_STATEMENT_STATUS_META[row.status];
                      const bt = BENEFICIARY_TYPE_META[row.beneficiary_type];
                      const m = merchantMap.get(row.beneficiary_id);
                      return (
                        <tr key={row.id} className="hover:bg-slate-50/70">
                          <td className="py-3 px-3.5 font-mono">
                            <div className="font-semibold text-slate-900">{row.statement_no}</div>
                            <div className="text-[11px] text-slate-500">
                              {row.period_key} · {COMMISSION_SETTLE_CYCLE_META[row.settle_cycle] ?? ''}
                            </div>
                          </td>
                          <td className="py-3 px-3.5">
                            <Badge tone={bt?.tone ?? 'slate'} className="mr-1.5">
                              {bt?.label ?? '受益人'}
                            </Badge>
                            <span className="text-slate-800 font-medium">
                              {m ? `${m.merchant_no} (${m.merchant_name})` : `#${row.beneficiary_id}`}
                            </span>
                            <div className="mt-0.5 text-[11px] text-slate-400">
                              {row.trade_count} 笔计提 / {row.clawback_count} 笔倒扣
                            </div>
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono">
                            <div>
                              滚入 {formatMoneyCell(row.carry_over_in_amount)} · 计提{' '}
                              {formatMoneyCell(row.gross_comm_amount)}
                            </div>
                            <div className="text-[11px] text-slate-400">
                              倒扣 {formatMoneyCell(row.clawback_amount)} · 调账{' '}
                              {formatMoneyCell(row.manual_adjust_amount)}
                            </div>
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono">
                            <div className="font-semibold text-emerald-700">
                              {formatMoneyCell(row.net_payable_amount)} {row.currency}
                            </div>
                            <div className="text-[11px] text-slate-500">
                              {row.status === 4
                                ? `滚存下期 ${formatMoneyCell(row.carry_over_out_amount)}`
                                : `实发 ${formatMoneyCell(row.payout_amount)} ${row.payout_currency || row.currency}`}
                            </div>
                          </td>
                          <td className="py-3 px-3.5">
                            <div className="text-slate-700">
                              {COMMISSION_PAYOUT_MODE_META[row.payout_mode] ?? `模式${row.payout_mode}`}
                            </div>
                            <div className="font-mono text-[11px] text-slate-400 truncate max-w-[160px]">
                              {row.journal_no || row.voucher_url || '-'}
                            </div>
                          </td>
                          <td className="py-3 px-3.5">
                            <Badge tone={st?.tone ?? 'slate'} dot>
                              {st?.label ?? `状态${row.status}`}
                            </Badge>
                          </td>
                          <td className="py-3 px-3.5 text-right whitespace-nowrap">
                            <div className="inline-flex items-center gap-1">
                              <Button
                                type="button"
                                size="sm"
                                variant="ghost"
                                onClick={() => {
                                  setCStatementNo(row.statement_no);
                                  setCPage(1);
                                  setSubTab('commissions');
                                }}
                              >
                                明细
                              </Button>
                              {row.status === 1 && canApprove && (
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="secondary"
                                  onClick={() => {
                                    setReviewStmt(row);
                                    setRAction(1);
                                    setRAdjustAmt(row.manual_adjust_amount || '0');
                                    setRRemark('');
                                    setReviewErr('');
                                  }}
                                >
                                  <CheckCircle2 className="h-3.5 w-3.5" />
                                  审核
                                </Button>
                              )}
                              {row.status === 2 && canApprove && (
                                <Button
                                  type="button"
                                  size="sm"
                                  onClick={() => {
                                    setPayStmt(row);
                                    setPCurrency(row.payout_currency || row.currency);
                                    setPFxRate(row.fx_rate || '1');
                                    setPVoucher('');
                                    setPRemark('');
                                    setPayErr('');
                                  }}
                                >
                                  <Send className="h-3.5 w-3.5" />
                                  确认发放
                                </Button>
                              )}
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
              total={sTotal}
              page={sPage}
              pageSize={sPageSize}
              loading={sLoading}
              unit="张结算单"
              onPageChange={setSPage}
              onPageSizeChange={(nextSize) => {
                setSPageSize(nextSize);
                setSPage(1);
              }}
            />
          </Card>
        </div>
      )}

      {subTab === 'commissions' && (
        <div className="space-y-4">
          <Card className="p-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
              <Select
                value={cBeneficiaryType}
                onChange={(e) => {
                  setCBeneficiaryType(Number(e.target.value));
                  setCPage(1);
                }}
              >
                <option value={0}>全部受益人类型</option>
                <option value={1}>1 - 代理</option>
                <option value={2}>2 - 介绍人</option>
              </Select>
              <Input
                type="number"
                min={1}
                value={cBeneficiaryId}
                onChange={(e) => {
                  setCBeneficiaryId(e.target.value);
                  setCPage(1);
                }}
                placeholder="受益人 ID"
              />
              <Select
                value={cCurrency}
                onChange={(e) => {
                  setCCurrency(e.target.value);
                  setCPage(1);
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
                value={cStatus}
                onChange={(e) => {
                  setCStatus(Number(e.target.value));
                  setCPage(1);
                }}
              >
                <option value={0}>全部状态</option>
                <option value={1}>1 - 待结算</option>
                <option value={2}>2 - 已锁定入单</option>
                <option value={3}>3 - 已结算发放</option>
                <option value={4}>4 - 已作废</option>
              </Select>
              <Input
                value={cStatementNo}
                onChange={(e) => {
                  setCStatementNo(e.target.value);
                  setCPage(1);
                }}
                placeholder="归属结算单号"
              />
              <div className="flex items-center gap-2">
                <Input
                  value={cBizNo}
                  onChange={(e) => {
                    setCBizNo(e.target.value);
                    setCPage(1);
                  }}
                  placeholder="源交易单号"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setCBeneficiaryType(0);
                    setCBeneficiaryId('');
                    setCCurrency('');
                    setCStatus(0);
                    setCStatementNo('');
                    setCBizNo('');
                    setCPage(1);
                  }}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void loadCommissions()}
                  disabled={cLoading}
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', cLoading && 'animate-spin')} />
                </Button>
              </div>
            </div>
          </Card>

          {cError && <Alert tone="red">{cError}</Alert>}

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                    <th className="py-3 px-3.5 font-medium">分润单号 / 时间</th>
                    <th className="py-3 px-3.5 font-medium">受益人 / 商户</th>
                    <th className="py-3 px-3.5 font-medium">源交易</th>
                    <th className="py-3 px-3.5 font-medium">计佣模式与费率</th>
                    <th className="py-3 px-3.5 font-medium text-right">订单额 / 佣金变动</th>
                    <th className="py-3 px-3.5 font-medium">状态 / 结算单</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {commissions.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="py-12 text-center text-slate-400">
                        {cLoading ? '加载中...' : '暂无分润明细台账'}
                      </td>
                    </tr>
                  ) : (
                    commissions.map((row) => {
                      const st = COMMISSION_RECORD_STATUS_META[row.status];
                      const bt = BENEFICIARY_TYPE_META[row.beneficiary_type];
                      const isNeg = row.commission_amount.startsWith('-');
                      return (
                        <tr key={row.id} className="hover:bg-slate-50/70">
                          <td className="py-3 px-3.5 font-mono">
                            <div className="font-medium text-slate-900">{row.commission_no}</div>
                            <div className="text-[11px] text-slate-400">{formatDateTime(row.created_at)}</div>
                          </td>
                          <td className="py-3 px-3.5">
                            <Badge tone={bt?.tone ?? 'slate'} className="mr-1">
                              {bt?.label ?? '受益人'} #{row.agent_id}
                            </Badge>
                            <span className="text-slate-600">商户 #{row.merchant_id}</span>
                          </td>
                          <td className="py-3 px-3.5 font-mono">
                            <div>{row.biz_type} · {row.method_code || '-'}</div>
                            <div className="text-[11px] text-slate-500">{row.biz_no}</div>
                          </td>
                          <td className="py-3 px-3.5 font-mono">
                            <div>{COMMISSION_CALC_MODE_META[row.calc_mode] ?? `模式${row.calc_mode}`}</div>
                            <div className="text-[11px] text-slate-400">
                              率 {row.commission_rate} · 底价 {formatMoneyCell(row.base_fee_amount)}
                            </div>
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono">
                            <div className={cn('font-semibold', isNeg ? 'text-rose-700' : 'text-emerald-700')}>
                              {formatMoneyCell(row.commission_amount)} {row.currency}
                            </div>
                            <div className="text-[11px] text-slate-400">
                              交易 {formatMoneyCell(row.order_amount)}
                            </div>
                          </td>
                          <td className="py-3 px-3.5">
                            <Badge tone={st?.tone ?? 'slate'}>{st?.label ?? `状态${row.status}`}</Badge>
                            {row.statement_no && (
                              <div className="mt-1 font-mono text-[11px] text-slate-500">
                                {row.statement_no}
                              </div>
                            )}
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={cTotal}
              page={cPage}
              pageSize={cPageSize}
              loading={cLoading}
              unit="条分润明细"
              onPageChange={setCPage}
              onPageSizeChange={(nextSize) => {
                setCPageSize(nextSize);
                setCPage(1);
              }}
            />
          </Card>
        </div>
      )}

      {/* 汇总生成周期结算单 */}
      <Modal
        open={genOpen}
        onClose={() => setGenOpen(false)}
        title="汇总生成周期返佣结算单"
        subtitle="锁定窗口内全部待结算分润，自动承接最近一期未达门槛滚存并判定当期起付门槛"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setGenOpen(false)} disabled={genSaving}>
              取消
            </Button>
            <Button type="submit" form="generate-statement-form" disabled={genSaving}>
              {genSaving ? '汇总中...' : '生成结算单'}
            </Button>
          </>
        }
      >
        <form id="generate-statement-form" onSubmit={(e) => void handleGenerate(e)} className="space-y-3.5">
          {genErr && <Alert tone="red">{genErr}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label required>受益人类型</Label>
              <Select
                value={genForm.beneficiary_type}
                onChange={(e) => setGenForm((p) => ({ ...p, beneficiary_type: Number(e.target.value) }))}
              >
                <option value={1}>1 - 代理</option>
                <option value={2}>2 - 介绍人</option>
              </Select>
            </div>
            <div>
              <Label required>受益人 ID</Label>
              <Input
                type="number"
                min={1}
                value={genForm.beneficiary_id}
                onChange={(e) => setGenForm((p) => ({ ...p, beneficiary_id: e.target.value }))}
              />
            </div>
            <div>
              <Label required>计佣币种</Label>
              <Select
                value={genForm.currency}
                onChange={(e) => setGenForm((p) => ({ ...p, currency: e.target.value }))}
              >
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label required>账期唯一键 (period_key)</Label>
              <Input
                value={genForm.period_key}
                onChange={(e) => setGenForm((p) => ({ ...p, period_key: e.target.value }))}
                placeholder="2026-W49 / 2026-12"
              />
            </div>
            <div>
              <Label required>账期开始时间</Label>
              <Input
                type="datetime-local"
                value={genForm.period_start_at}
                onChange={(e) => setGenForm((p) => ({ ...p, period_start_at: e.target.value }))}
              />
            </div>
            <div>
              <Label required>账期结束时间</Label>
              <Input
                type="datetime-local"
                value={genForm.period_end_at}
                onChange={(e) => setGenForm((p) => ({ ...p, period_end_at: e.target.value }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>上期滚存转入（留空自动承接）</Label>
              <Input
                value={genForm.carry_over_in_amount}
                onChange={(e) => setGenForm((p) => ({ ...p, carry_over_in_amount: e.target.value }))}
                placeholder="留空自动读上期滚存"
              />
            </div>
            <div>
              <Label>人工补差金额（选填，可正负）</Label>
              <Input
                value={genForm.manual_adjust_amount}
                onChange={(e) => setGenForm((p) => ({ ...p, manual_adjust_amount: e.target.value }))}
                placeholder="0"
              />
            </div>
          </div>
          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={genForm.remark}
              onChange={(e) => setGenForm((p) => ({ ...p, remark: e.target.value }))}
            />
          </div>
        </form>
      </Modal>

      {/* 审核结算单弹窗 */}
      <Modal
        open={reviewStmt !== null}
        onClose={() => setReviewStmt(null)}
        title="审核返佣周期结算单"
        subtitle={
          reviewStmt
            ? `${reviewStmt.statement_no} · 账期 ${reviewStmt.period_key} · 净应付 ${formatMoneyCell(reviewStmt.net_payable_amount)} ${reviewStmt.currency}`
            : undefined
        }
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setReviewStmt(null)} disabled={reviewing}>
              取消
            </Button>
            <Button
              type="submit"
              form="review-statement-form"
              variant={rAction === 2 ? 'danger' : 'primary'}
              disabled={reviewing}
            >
              {reviewing ? '处理中...' : rAction === 1 ? '通过并待发放' : '驳回并释放分润'}
            </Button>
          </>
        }
      >
        <form id="review-statement-form" onSubmit={(e) => void handleReview(e)} className="space-y-3.5">
          {reviewErr && <Alert tone="red">{reviewErr}</Alert>}
          <div className="flex gap-2">
            <Button
              type="button"
              size="sm"
              variant={rAction === 1 ? 'primary' : 'secondary'}
              onClick={() => setRAction(1)}
            >
              1 - 核对通过
            </Button>
            <Button
              type="button"
              size="sm"
              variant={rAction === 2 ? 'danger' : 'secondary'}
              onClick={() => setRAction(2)}
            >
              2 - 驳回重算
            </Button>
          </div>
          {rAction === 1 && (
            <div>
              <Label>人工微调金额（可正可负，提交后将重算净应付及起付门槛）</Label>
              <Input
                value={rAdjustAmt}
                onChange={(e) => setRAdjustAmt(e.target.value)}
              />
            </div>
          )}
          <div>
            <Label required={rAction === 2}>审核备注 / 驳回原因</Label>
            <Textarea
              rows={2}
              value={rRemark}
              onChange={(e) => setRRemark(e.target.value)}
            />
          </div>
        </form>
      </Modal>

      {/* 发放结算单弹窗 */}
      <Modal
        open={payStmt !== null}
        onClose={() => setPayStmt(null)}
        title={payStmt?.payout_mode === 1 ? '发放入受益人托管可用余额' : '确认线下/USDT 打款核销'}
        subtitle={
          payStmt
            ? `${payStmt.statement_no} · 净应付 ${formatMoneyCell(payStmt.net_payable_amount)} ${payStmt.currency}`
            : undefined
        }
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setPayStmt(null)} disabled={paying}>
              取消
            </Button>
            <Button type="submit" form="pay-statement-form" disabled={paying}>
              {paying ? '发放中...' : '确认完成发放'}
            </Button>
          </>
        }
      >
        <form id="pay-statement-form" onSubmit={(e) => void handlePay(e)} className="space-y-3.5">
          {payErr && <Alert tone="red">{payErr}</Alert>}
          {payStmt?.payout_mode === 1 ? (
            <Alert tone="cyan">
              将从平台应付返佣科目（PLATFORM_COMM_PAYABLE）原子划转{' '}
              <strong>
                {formatMoneyCell(payStmt.net_payable_amount)} {payStmt.currency}
              </strong>{' '}
              至受益人托管账户可用余额，并生成复式分录。
            </Alert>
          ) : (
            <>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <Label>实际打款币种</Label>
                  <Input
                    value={pCurrency}
                    onChange={(e) => setPCurrency(e.target.value)}
                    placeholder="USDT"
                  />
                </div>
                <div>
                  <Label>成交折算汇率</Label>
                  <Input
                    value={pFxRate}
                    onChange={(e) => setPFxRate(e.target.value)}
                    placeholder="1"
                  />
                </div>
              </div>
              <div>
                <Label required>打款凭证 / 链上 TxHash</Label>
                <Input
                  value={pVoucher}
                  onChange={(e) => setPVoucher(e.target.value)}
                  placeholder="https://... 或链上 TxHash"
                />
              </div>
            </>
          )}
          <div>
            <Label>发放备注</Label>
            <Textarea
              rows={2}
              value={pRemark}
              onChange={(e) => setPRemark(e.target.value)}
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
