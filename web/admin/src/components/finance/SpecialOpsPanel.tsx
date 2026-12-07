import { useCallback, useEffect, useState } from 'react';
import { Lock, RefreshCw, ShieldAlert, TrendingUp } from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type FinanceAccountInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Label,
  Select,
  Textarea,
} from '@/components/ui';
import {
  FINANCE_PERMS,
  formatMoneyCell,
  generateIdempotencyKey,
  hasAdminPermission,
} from './constants';

export function SpecialOpsPanel({
  profile,
  initialOwnerId,
}: {
  profile: AdminProfile | null;
  initialOwnerId?: number;
}) {
  const canReserveManage = hasAdminPermission(profile, FINANCE_PERMS.RESERVE_MANAGE);
  const canManualFreeze = hasAdminPermission(profile, FINANCE_PERMS.ADJUST_CREATE);

  const [accounts, setAccounts] = useState<FinanceAccountInfo[]>([]);
  const [loadingAccounts, setLoadingAccounts] = useState(false);

  // 1. 定额保证金划转/释放
  const [resAccountId, setResAccountId] = useState('');
  const [resAction, setResAction] = useState<1 | 2>(1);
  const [resAmount, setResAmount] = useState('');
  const [resIdemKey, setResIdemKey] = useState(() => generateIdempotencyKey('FIXED_RES'));
  const [resRemark, setResRemark] = useState('');
  const [resSubmitting, setResSubmitting] = useState(false);
  const [resErr, setResErr] = useState('');
  const [resResult, setResResult] = useState('');

  // 2. 发放预支额度
  const [advAccountId, setAdvAccountId] = useState('');
  const [advAmount, setAdvAmount] = useState('');
  const [advDueAt, setAdvDueAt] = useState('');
  const [advIdemKey, setAdvIdemKey] = useState(() => generateIdempotencyKey('ADV'));
  const [advRemark, setAdvRemark] = useState('');
  const [advSubmitting, setAdvSubmitting] = useState(false);
  const [advErr, setAdvErr] = useState('');
  const [advResult, setAdvResult] = useState('');

  // 3. 风控人工冻结/解冻
  const [frzAccountId, setFrzAccountId] = useState('');
  const [frzAction, setFrzAction] = useState<1 | 2>(1);
  const [frzAmount, setFrzAmount] = useState('');
  const [frzNo, setFrzNo] = useState('');
  const [frzReason, setFrzReason] = useState('');
  const [frzIdemKey, setFrzIdemKey] = useState(() => generateIdempotencyKey('MFRZ'));
  const [frzSubmitting, setFrzSubmitting] = useState(false);
  const [frzErr, setFrzErr] = useState('');
  const [frzResult, setFrzResult] = useState('');

  const loadAccounts = useCallback(async () => {
    setLoadingAccounts(true);
    try {
      const res = await adminApi.listFinanceAccounts({
        page: 1,
        page_size: 100,
        owner_id: initialOwnerId || undefined,
      });
      const list = res.items ?? [];
      setAccounts(list);
      if (list[0]) {
        const firstId = String(list[0].id);
        setResAccountId((p) => p || firstId);
        setAdvAccountId((p) => p || firstId);
        setFrzAccountId((p) => p || firstId);
      }
    } finally {
      setLoadingAccounts(false);
    }
  }, [initialOwnerId]);

  useEffect(() => {
    void loadAccounts();
  }, [loadAccounts]);

  const handleFixedReserve = async (e: React.FormEvent) => {
    e.preventDefault();
    setResErr('');
    setResResult('');
    const accId = Number(resAccountId);
    if (!accId || !resAmount.trim()) {
      setResErr('请选择账户并输入金额');
      return;
    }
    setResSubmitting(true);
    try {
      const res = await adminApi.operateFinanceFixedReserve({
        idempotency_key: resIdemKey.trim() || generateIdempotencyKey('FIXED_RES'),
        account_id: accId,
        action: resAction,
        amount: resAmount.trim(),
        remark: resRemark.trim() || undefined,
      });
      setResResult(`执行成功：凭证号 ${res.journal_no} · 保证金单号 ${res.reserve_no}`);
      setResIdemKey(generateIdempotencyKey('FIXED_RES'));
      setResAmount('');
      await loadAccounts();
    } catch (err) {
      setResErr(err instanceof Error ? err.message : '定额保证金操作失败');
    } finally {
      setResSubmitting(false);
    }
  };

  const handleGrantAdvance = async (e: React.FormEvent) => {
    e.preventDefault();
    setAdvErr('');
    setAdvResult('');
    const accId = Number(advAccountId);
    if (!accId || !advAmount.trim()) {
      setAdvErr('请选择账户并输入预支金额');
      return;
    }
    let dueIso: string | undefined;
    if (advDueAt.trim()) {
      const parsed = new Date(advDueAt.trim());
      if (Number.isNaN(parsed.getTime())) {
        setAdvErr('约定归还时间格式无效');
        return;
      }
      dueIso = parsed.toISOString();
    }
    setAdvSubmitting(true);
    try {
      const res = await adminApi.grantFinanceAdvance({
        idempotency_key: advIdemKey.trim() || generateIdempotencyKey('ADV'),
        account_id: accId,
        amount: advAmount.trim(),
        due_at: dueIso,
        remark: advRemark.trim() || undefined,
      });
      setAdvResult(`发放成功：凭证号 ${res.journal_no} · 预支单号 ${res.advance_no}`);
      setAdvIdemKey(generateIdempotencyKey('ADV'));
      setAdvAmount('');
      await loadAccounts();
    } catch (err) {
      setAdvErr(err instanceof Error ? err.message : '发放预支额度失败');
    } finally {
      setAdvSubmitting(false);
    }
  };

  const handleManualFreeze = async (e: React.FormEvent) => {
    e.preventDefault();
    setFrzErr('');
    setFrzResult('');
    const accId = Number(frzAccountId);
    if (!accId || !frzAmount.trim() || !frzReason.trim()) {
      setFrzErr('请选择账户并填写冻结/解冻金额与原因');
      return;
    }
    setFrzSubmitting(true);
    try {
      const res = await adminApi.operateFinanceManualFreeze({
        idempotency_key: frzIdemKey.trim() || generateIdempotencyKey('MFRZ'),
        account_id: accId,
        action: frzAction,
        amount: frzAmount.trim(),
        freeze_no: frzAction === 2 ? frzNo.trim() || undefined : undefined,
        reason: frzReason.trim(),
      });
      setFrzResult(`执行成功：凭证号 ${res.journal_no} · 冻结单号 ${res.freeze_no}`);
      setFrzIdemKey(generateIdempotencyKey('MFRZ'));
      setFrzAmount('');
      await loadAccounts();
    } catch (err) {
      setFrzErr(err instanceof Error ? err.message : '人工冻结/解冻失败');
    } finally {
      setFrzSubmitting(false);
    }
  };

  const renderAccountSelect = (value: string, onChange: (v: string) => void, disabled: boolean) => (
    <Select value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
      <option value="">-- 选择目标托管账户 --</option>
      {accounts.map((a) => (
        <option key={a.id} value={String(a.id)}>
          #{a.id} · {a.account_no} ({a.currency} | 可用 {formatMoneyCell(a.available_balance)} | 冻结{' '}
          {formatMoneyCell(a.frozen_balance)} | 定额保 {formatMoneyCell(a.fixed_reserve_balance)})
        </option>
      ))}
    </Select>
  );

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-xs text-slate-500">
          所有专项资金划转均携带独立幂等键，并实时记入复式分录与对应台账（保证金 / 预支 / 冻结记录）。
        </p>
        <Button
          type="button"
          variant="secondary"
          size="sm"
          onClick={() => void loadAccounts()}
          disabled={loadingAccounts}
        >
          <RefreshCw className={`h-3.5 w-3.5 ${loadingAccounts ? 'animate-spin' : ''}`} />
          刷新账户余额
        </Button>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        {/* 1. 定额保证金 */}
        <Card className="p-5 flex flex-col justify-between space-y-4">
          <form onSubmit={(e) => void handleFixedReserve(e)} className="space-y-3.5">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Lock className="h-4 w-4 text-indigo-600" />
                <h3 className="text-sm font-semibold text-slate-900">定额保证金划转 / 释放</h3>
              </div>
              <Badge tone="indigo">reserve_manage</Badge>
            </div>
            {resErr && <Alert tone="red">{resErr}</Alert>}
            {resResult && <Alert tone="green">{resResult}</Alert>}

            <div>
              <Label required>目标托管账户</Label>
              {renderAccountSelect(resAccountId, setResAccountId, !canReserveManage)}
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <Label required>操作方向</Label>
                <Select
                  disabled={!canReserveManage}
                  value={resAction}
                  onChange={(e) => setResAction(Number(e.target.value) as 1 | 2)}
                >
                  <option value={1}>1 - 划转锁定（可用→定额保）</option>
                  <option value={2}>2 - 释放退回（定额保→可用）</option>
                </Select>
              </div>
              <div>
                <Label required>金额</Label>
                <Input
                  disabled={!canReserveManage}
                  value={resAmount}
                  onChange={(e) => setResAmount(e.target.value)}
                  placeholder="500.00"
                />
              </div>
            </div>
            <div>
              <Label required>幂等键</Label>
              <Input
                disabled={!canReserveManage}
                value={resIdemKey}
                onChange={(e) => setResIdemKey(e.target.value)}
              />
            </div>
            <div>
              <Label>备注</Label>
              <Textarea
                rows={2}
                disabled={!canReserveManage}
                value={resRemark}
                onChange={(e) => setResRemark(e.target.value)}
                placeholder="风控约定定额保证金调整..."
              />
            </div>
            <Button type="submit" className="w-full" disabled={!canReserveManage || resSubmitting}>
              {resSubmitting ? '执行中...' : '确认执行定额保证金操作'}
            </Button>
          </form>
        </Card>

        {/* 2. 发放预支 */}
        <Card className="p-5 flex flex-col justify-between space-y-4">
          <form onSubmit={(e) => void handleGrantAdvance(e)} className="space-y-3.5">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <TrendingUp className="h-4 w-4 text-emerald-600" />
                <h3 className="text-sm font-semibold text-slate-900">发放预支 / 过桥资金</h3>
              </div>
              <Badge tone="indigo">reserve_manage</Badge>
            </div>
            {advErr && <Alert tone="red">{advErr}</Alert>}
            {advResult && <Alert tone="green">{advResult}</Alert>}

            <div>
              <Label required>目标托管账户（需在策略中启用预支）</Label>
              {renderAccountSelect(advAccountId, setAdvAccountId, !canReserveManage)}
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <Label required>发放金额</Label>
                <Input
                  disabled={!canReserveManage}
                  value={advAmount}
                  onChange={(e) => setAdvAmount(e.target.value)}
                  placeholder="1000.00"
                />
              </div>
              <div>
                <Label>约定归还日期（选填）</Label>
                <Input
                  type="datetime-local"
                  disabled={!canReserveManage}
                  value={advDueAt}
                  onChange={(e) => setAdvDueAt(e.target.value)}
                />
              </div>
            </div>
            <div>
              <Label required>幂等键</Label>
              <Input
                disabled={!canReserveManage}
                value={advIdemKey}
                onChange={(e) => setAdvIdemKey(e.target.value)}
              />
            </div>
            <div>
              <Label>备注</Label>
              <Textarea
                rows={2}
                disabled={!canReserveManage}
                value={advRemark}
                onChange={(e) => setAdvRemark(e.target.value)}
                placeholder="节假日垫资额度 / 应急流动性支持..."
              />
            </div>
            <Button type="submit" className="w-full" disabled={!canReserveManage || advSubmitting}>
              {advSubmitting ? '发放中...' : '确认发放预支资金'}
            </Button>
          </form>
        </Card>

        {/* 3. 风控人工冻结/解冻 */}
        <Card className="p-5 flex flex-col justify-between space-y-4">
          <form onSubmit={(e) => void handleManualFreeze(e)} className="space-y-3.5">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <ShieldAlert className="h-4 w-4 text-amber-600" />
                <h3 className="text-sm font-semibold text-slate-900">风控人工冻结 / 解冻</h3>
              </div>
              <Badge tone="amber">adjust_create</Badge>
            </div>
            {frzErr && <Alert tone="red">{frzErr}</Alert>}
            {frzResult && <Alert tone="green">{frzResult}</Alert>}

            <div>
              <Label required>目标托管账户</Label>
              {renderAccountSelect(frzAccountId, setFrzAccountId, !canManualFreeze)}
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <Label required>操作类型</Label>
                <Select
                  disabled={!canManualFreeze}
                  value={frzAction}
                  onChange={(e) => setFrzAction(Number(e.target.value) as 1 | 2)}
                >
                  <option value={1}>1 - 冻结（可用→冻结）</option>
                  <option value={2}>2 - 解冻（冻结→可用）</option>
                </Select>
              </div>
              <div>
                <Label required>金额</Label>
                <Input
                  disabled={!canManualFreeze}
                  value={frzAmount}
                  onChange={(e) => setFrzAmount(e.target.value)}
                  placeholder="200.00"
                />
              </div>
            </div>
            {frzAction === 2 && (
              <div>
                <Label>指定原冻结单号（选填，留空仅更新账户冻结池）</Label>
                <Input
                  disabled={!canManualFreeze}
                  value={frzNo}
                  onChange={(e) => setFrzNo(e.target.value)}
                  placeholder="FRZ..."
                />
              </div>
            )}
            <div>
              <Label required>冻结 / 解冻原因</Label>
              <Input
                disabled={!canManualFreeze}
                value={frzReason}
                onChange={(e) => setFrzReason(e.target.value)}
                placeholder="疑似争议风险先行冻结..."
              />
            </div>
            <div>
              <Label required>幂等键</Label>
              <Input
                disabled={!canManualFreeze}
                value={frzIdemKey}
                onChange={(e) => setFrzIdemKey(e.target.value)}
              />
            </div>
            <Button type="submit" className="w-full" disabled={!canManualFreeze || frzSubmitting}>
              {frzSubmitting ? '执行中...' : '确认执行冻结/解冻'}
            </Button>
          </form>
        </Card>
      </div>
    </div>
  );
}
