import { useEffect, useState } from 'react';
import { RefreshCw, ShieldCheck } from 'lucide-react';
import {
  adminApi,
  type FinanceAccountInfo,
  type FinanceAccountPolicyInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Drawer, Input, Label, PercentInput, Select, Textarea } from '@/components/ui';
import { decimalToPercentInput, isValidPercentInput, percentInputToDecimal } from '@/lib/percent';
import { OWNER_TYPE_META, formatMoneyCell } from './constants';

interface PolicyFormState {
  settle_cycle_type: number;
  settle_days: string;
  settle_time: string;
  settle_timezone: string;
  rolling_reserve_enabled: boolean;
  rolling_reserve_rate: string;
  rolling_reserve_days: string;
  rolling_reserve_cap: string;
  fixed_reserve_target: string;
  fixed_reserve_auto_fill: boolean;
  advance_enabled: boolean;
  advance_limit: string;
  advance_auto_repay: boolean;
  warn_balance: string;
  withdraw_fee_type: number;
  withdraw_fee_rate: string;
  withdraw_fee_fixed: string;
  withdraw_fx_markup: string;
  remark: string;
}

const DEFAULT_POLICY_FORM: PolicyFormState = {
  settle_cycle_type: 2,
  settle_days: '1',
  settle_time: '00:00',
  settle_timezone: 'UTC',
  rolling_reserve_enabled: false,
  rolling_reserve_rate: '0',
  rolling_reserve_days: '180',
  rolling_reserve_cap: '0',
  fixed_reserve_target: '0',
  fixed_reserve_auto_fill: false,
  advance_enabled: false,
  advance_limit: '0',
  advance_auto_repay: true,
  warn_balance: '0',
  withdraw_fee_type: 1,
  withdraw_fee_rate: '0',
  withdraw_fee_fixed: '0',
  withdraw_fx_markup: '0',
  remark: '',
};

function policyToForm(policy?: FinanceAccountPolicyInfo): PolicyFormState {
  if (!policy) return { ...DEFAULT_POLICY_FORM };
  return {
    settle_cycle_type: policy.settle_cycle_type || 2,
    settle_days: String(policy.settle_days ?? 1),
    settle_time: policy.settle_time || '00:00',
    settle_timezone: policy.settle_timezone || 'UTC',
    rolling_reserve_enabled: Boolean(policy.rolling_reserve_enabled),
    rolling_reserve_rate: decimalToPercentInput(policy.rolling_reserve_rate, true) || '0',
    rolling_reserve_days: String(policy.rolling_reserve_days ?? 180),
    rolling_reserve_cap: policy.rolling_reserve_cap || '0',
    fixed_reserve_target: policy.fixed_reserve_target || '0',
    fixed_reserve_auto_fill: Boolean(policy.fixed_reserve_auto_fill),
    advance_enabled: Boolean(policy.advance_enabled),
    advance_limit: policy.advance_limit || '0',
    advance_auto_repay: Boolean(policy.advance_auto_repay),
    warn_balance: policy.warn_balance || '0',
    withdraw_fee_type: policy.withdraw_fee_type || 1,
    withdraw_fee_rate: decimalToPercentInput(policy.withdraw_fee_rate, true) || '0',
    withdraw_fee_fixed: policy.withdraw_fee_fixed || '0',
    withdraw_fx_markup: decimalToPercentInput(policy.withdraw_fx_markup, true) || '0',
    remark: policy.remark || '',
  };
}

export function AccountPolicyDrawer({
  account,
  canEdit,
  onClose,
  onSaved,
}: {
  account: FinanceAccountInfo | null;
  canEdit: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [form, setForm] = useState<PolicyFormState>({ ...DEFAULT_POLICY_FORM });
  const [exists, setExists] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [successMsg, setSuccessMsg] = useState('');

  useEffect(() => {
    if (!account) return;
    let cancelled = false;
    setLoading(true);
    setError('');
    setSuccessMsg('');
    adminApi
      .getFinanceAccountPolicy(account.id)
      .then((res) => {
        if (cancelled) return;
        setExists(Boolean(res.exists));
        setForm(policyToForm(res.policy));
      })
      .catch((err) => {
        if (cancelled) return;
        setError(err instanceof Error ? err.message : '加载账户结算策略失败');
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [account]);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!account || !canEdit) return;
    if (!isValidPercentInput(form.rolling_reserve_rate, { max: 100 })) {
      setError('滚保比例须填写 0~100 的数字（如 10 表示 10%）');
      return;
    }
    if (!isValidPercentInput(form.withdraw_fee_rate, { max: 100 })) {
      setError('提现比例费率须填写 0~100 的数字（如 1.5 表示 1.5%）');
      return;
    }
    if (!isValidPercentInput(form.withdraw_fx_markup)) {
      setError('换汇加点率须填写非负数字（如 0.5 表示 0.5%）');
      return;
    }
    setSaving(true);
    setError('');
    setSuccessMsg('');
    try {
      const res = await adminApi.upsertFinanceAccountPolicy(account.id, {
        settle_cycle_type: form.settle_cycle_type,
        settle_days: form.settle_cycle_type === 3 ? 0 : Math.max(0, Number(form.settle_days) || 0),
        settle_time: form.settle_time.trim() || '00:00',
        settle_timezone: form.settle_timezone.trim() || 'UTC',
        rolling_reserve_enabled: form.rolling_reserve_enabled,
        rolling_reserve_rate: percentInputToDecimal(form.rolling_reserve_rate, '0'),
        rolling_reserve_days: Math.max(0, Number(form.rolling_reserve_days) || 0),
        rolling_reserve_cap: form.rolling_reserve_cap.trim() || '0',
        fixed_reserve_target: form.fixed_reserve_target.trim() || '0',
        fixed_reserve_auto_fill: form.fixed_reserve_auto_fill,
        advance_enabled: form.advance_enabled,
        advance_limit: form.advance_limit.trim() || '0',
        advance_auto_repay: form.advance_auto_repay,
        warn_balance: form.warn_balance.trim() || '0',
        withdraw_fee_type: form.withdraw_fee_type,
        withdraw_fee_rate: percentInputToDecimal(form.withdraw_fee_rate, '0'),
        withdraw_fee_fixed: form.withdraw_fee_fixed.trim() || '0',
        withdraw_fx_markup: percentInputToDecimal(form.withdraw_fx_markup, '0'),
        remark: form.remark.trim(),
      });
      setExists(true);
      if (res.policy) setForm(policyToForm(res.policy));
      setSuccessMsg('账户结算与风控策略已保存并同步账务缓存。');
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存账户策略失败');
    } finally {
      setSaving(false);
    }
  };

  const ownerMeta = account ? OWNER_TYPE_META[account.owner_type] : undefined;

  return (
    <Drawer
      open={account !== null}
      onClose={onClose}
      size="xl"
      title="账户结算、保证金与预支策略"
      subtitle={
        account
          ? `${account.account_no} · 账户 ID #${account.id} · ${account.currency}`
          : undefined
      }
      badge={
        account && (
          <div className="flex items-center gap-1.5">
            <Badge tone={ownerMeta?.tone ?? 'slate'}>{ownerMeta?.label ?? '主体'}</Badge>
            <Badge tone={exists ? 'green' : 'amber'}>
              {exists ? '已配置专属策略' : '使用默认回退策略'}
            </Badge>
          </div>
        )
      }
      footer={
        <div className="w-full flex items-center justify-between gap-2">
          <span className="text-xs text-slate-500">
            {canEdit ? '修改后立即生效于后续入账与提现报价计算' : '当前账号仅持有查看权限，禁止修改策略'}
          </span>
          <div className="flex items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={onClose}>
              关闭
            </Button>
            {canEdit && (
              <Button
                type="submit"
                form="account-policy-form"
                size="sm"
                disabled={loading || saving}
              >
                {saving ? '保存中...' : '保存策略'}
              </Button>
            )}
          </div>
        </div>
      }
    >
      {loading ? (
        <div className="py-16 flex items-center justify-center gap-2 text-xs text-slate-500">
          <RefreshCw className="h-4 w-4 animate-spin" />
          正在读取账户结算策略...
        </div>
      ) : (
        <form id="account-policy-form" onSubmit={(e) => void handleSave(e)} className="space-y-5">
          {error && <Alert tone="red">{error}</Alert>}
          {successMsg && <Alert tone="green">{successMsg}</Alert>}
          {!exists && (
            <Alert tone="amber">
              该账户尚未显式落库专属策略，以下数值为系统默认策略模板（实时 T+0 需显式保存才会跳过待结算池）。
            </Alert>
          )}

          {account && (
            <div className="grid grid-cols-3 sm:grid-cols-6 gap-2 rounded-xl border border-slate-200 bg-slate-50 p-3 text-xs">
              <div>
                <div className="text-slate-500">可用</div>
                <div className="font-mono font-semibold text-slate-900">
                  {formatMoneyCell(account.available_balance)}
                </div>
              </div>
              <div>
                <div className="text-slate-500">待结算</div>
                <div className="font-mono font-semibold text-slate-900">
                  {formatMoneyCell(account.pending_balance)}
                </div>
              </div>
              <div>
                <div className="text-slate-500">冻结</div>
                <div className="font-mono font-semibold text-slate-900">
                  {formatMoneyCell(account.frozen_balance)}
                </div>
              </div>
              <div>
                <div className="text-slate-500">滚保</div>
                <div className="font-mono font-semibold text-slate-900">
                  {formatMoneyCell(account.rolling_reserve_balance)}
                </div>
              </div>
              <div>
                <div className="text-slate-500">定额保</div>
                <div className="font-mono font-semibold text-slate-900">
                  {formatMoneyCell(account.fixed_reserve_balance)}
                </div>
              </div>
              <div>
                <div className="text-slate-500">已预支</div>
                <div className="font-mono font-semibold text-rose-700">
                  {formatMoneyCell(account.advance_balance)}
                </div>
              </div>
            </div>
          )}

          {/* 1. 结算周期 */}
          <section className="rounded-xl border border-slate-200 p-4 space-y-3">
            <div className="flex items-center gap-2">
              <ShieldCheck className="h-4 w-4 text-slate-700" />
              <h4 className="text-sm font-semibold text-slate-900">1. 清结算周期与时区</h4>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
              <div>
                <Label required>结算周期模式</Label>
                <Select
                  disabled={!canEdit}
                  value={form.settle_cycle_type}
                  onChange={(e) => {
                    const nextType = Number(e.target.value);
                    setForm((prev) => ({
                      ...prev,
                      settle_cycle_type: nextType,
                      settle_days: nextType === 3 ? '0' : prev.settle_days === '0' ? '1' : prev.settle_days,
                    }));
                  }}
                >
                  <option value={1}>1 - D+N 自然日</option>
                  <option value={2}>2 - T+N 工作日</option>
                  <option value={3}>3 - 实时 T+0</option>
                </Select>
              </div>
              <div>
                <Label>结算天数 (N)</Label>
                <Input
                  type="number"
                  min={0}
                  disabled={!canEdit || form.settle_cycle_type === 3}
                  value={form.settle_cycle_type === 3 ? '0' : form.settle_days}
                  onChange={(e) => setForm((p) => ({ ...p, settle_days: e.target.value }))}
                />
              </div>
              <div>
                <Label>批处理结算点 (HH:MM)</Label>
                <Input
                  disabled={!canEdit}
                  value={form.settle_time}
                  onChange={(e) => setForm((p) => ({ ...p, settle_time: e.target.value }))}
                  placeholder="00:00"
                />
              </div>
              <div>
                <Label>IANA 时区</Label>
                <Input
                  disabled={!canEdit}
                  value={form.settle_timezone}
                  onChange={(e) => setForm((p) => ({ ...p, settle_timezone: e.target.value }))}
                  placeholder="UTC / America/Sao_Paulo"
                />
              </div>
            </div>
          </section>

          {/* 2. 保证金规则 */}
          <section className="rounded-xl border border-slate-200 p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h4 className="text-sm font-semibold text-slate-900">2. 滚动保证金与定额保证金</h4>
              <label className="inline-flex items-center gap-2 text-xs font-medium text-slate-700 cursor-pointer">
                <input
                  type="checkbox"
                  disabled={!canEdit}
                  checked={form.rolling_reserve_enabled}
                  onChange={(e) =>
                    setForm((p) => ({ ...p, rolling_reserve_enabled: e.target.checked }))
                  }
                  className="rounded border-slate-300"
                />
                启用交易自动计提滚动保证金
              </label>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <Label>滚保比例</Label>
                <PercentInput
                  disabled={!canEdit || !form.rolling_reserve_enabled}
                  value={form.rolling_reserve_rate}
                  onChange={(e) => setForm((p) => ({ ...p, rolling_reserve_rate: e.target.value }))}
                  placeholder="如 10"
                />
              </div>
              <div>
                <Label>滚保冻结天数（自然日）</Label>
                <Input
                  type="number"
                  min={0}
                  disabled={!canEdit || !form.rolling_reserve_enabled}
                  value={form.rolling_reserve_days}
                  onChange={(e) => setForm((p) => ({ ...p, rolling_reserve_days: e.target.value }))}
                />
              </div>
              <div>
                <Label>滚保上限（0 表示不设封顶）</Label>
                <Input
                  disabled={!canEdit || !form.rolling_reserve_enabled}
                  value={form.rolling_reserve_cap}
                  onChange={(e) => setForm((p) => ({ ...p, rolling_reserve_cap: e.target.value }))}
                />
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
              <div>
                <Label>定额保证金目标水位</Label>
                <Input
                  disabled={!canEdit}
                  value={form.fixed_reserve_target}
                  onChange={(e) => setForm((p) => ({ ...p, fixed_reserve_target: e.target.value }))}
                />
              </div>
              <div className="flex items-end pb-2">
                <label className="inline-flex items-center gap-2 text-xs font-medium text-slate-700 cursor-pointer">
                  <input
                    type="checkbox"
                    disabled={!canEdit}
                    checked={form.fixed_reserve_auto_fill}
                    onChange={(e) =>
                      setForm((p) => ({ ...p, fixed_reserve_auto_fill: e.target.checked }))
                    }
                    className="rounded border-slate-300"
                  />
                  入账时自动从可用余额补足定额保证金缺口
                </label>
              </div>
            </div>
          </section>

          {/* 3. 预支授信与预警 */}
          <section className="rounded-xl border border-slate-200 p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h4 className="text-sm font-semibold text-slate-900">3. 预支授信与低余额预警</h4>
              <label className="inline-flex items-center gap-2 text-xs font-medium text-slate-700 cursor-pointer">
                <input
                  type="checkbox"
                  disabled={!canEdit}
                  checked={form.advance_enabled}
                  onChange={(e) => setForm((p) => ({ ...p, advance_enabled: e.target.checked }))}
                  className="rounded border-slate-300"
                />
                允许预支/透支额度
              </label>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <Label>最大预支授信额度</Label>
                <Input
                  disabled={!canEdit || !form.advance_enabled}
                  value={form.advance_limit}
                  onChange={(e) => setForm((p) => ({ ...p, advance_limit: e.target.value }))}
                />
              </div>
              <div>
                <Label>低可用余额预警阈值</Label>
                <Input
                  disabled={!canEdit}
                  value={form.warn_balance}
                  onChange={(e) => setForm((p) => ({ ...p, warn_balance: e.target.value }))}
                />
              </div>
              <div className="flex items-end pb-2">
                <label className="inline-flex items-center gap-2 text-xs font-medium text-slate-700 cursor-pointer">
                  <input
                    type="checkbox"
                    disabled={!canEdit}
                    checked={form.advance_auto_repay}
                    onChange={(e) =>
                      setForm((p) => ({ ...p, advance_auto_repay: e.target.checked }))
                    }
                    className="rounded border-slate-300"
                  />
                  入账/归集自动 FIFO 抵扣预支欠款
                </label>
              </div>
            </div>
          </section>

          {/* 4. 提现收费与备注 */}
          <section className="rounded-xl border border-slate-200 p-4 space-y-3">
            <h4 className="text-sm font-semibold text-slate-900">4. 提现手续费与换汇加点</h4>
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
              <div>
                <Label>提现费率模式</Label>
                <Select
                  disabled={!canEdit}
                  value={form.withdraw_fee_type}
                  onChange={(e) =>
                    setForm((p) => ({ ...p, withdraw_fee_type: Number(e.target.value) }))
                  }
                >
                  <option value={1}>1 - 单笔固定</option>
                  <option value={2}>2 - 比例费率</option>
                  <option value={3}>3 - 比例 + 固定</option>
                </Select>
              </div>
              <div>
                <Label>比例费率</Label>
                <PercentInput
                  disabled={!canEdit || form.withdraw_fee_type === 1}
                  value={form.withdraw_fee_rate}
                  onChange={(e) => setForm((p) => ({ ...p, withdraw_fee_rate: e.target.value }))}
                  placeholder="如 1.5"
                />
              </div>
              <div>
                <Label>单笔固定费用</Label>
                <Input
                  disabled={!canEdit || form.withdraw_fee_type === 2}
                  value={form.withdraw_fee_fixed}
                  onChange={(e) => setForm((p) => ({ ...p, withdraw_fee_fixed: e.target.value }))}
                />
              </div>
              <div>
                <Label>换汇加点率（Markup）</Label>
                <PercentInput
                  disabled={!canEdit}
                  value={form.withdraw_fx_markup}
                  onChange={(e) => setForm((p) => ({ ...p, withdraw_fx_markup: e.target.value }))}
                  placeholder="如 0.5"
                />
              </div>
            </div>
            <div>
              <Label>策略备注</Label>
              <Textarea
                rows={2}
                disabled={!canEdit}
                value={form.remark}
                onChange={(e) => setForm((p) => ({ ...p, remark: e.target.value }))}
                placeholder="填写费率依据、保证金调整说明..."
              />
            </div>
          </section>
        </form>
      )}
    </Drawer>
  );
}
