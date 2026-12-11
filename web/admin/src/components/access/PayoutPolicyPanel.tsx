import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { AlertTriangle, Pencil, Plus, RefreshCw, ShieldCheck } from 'lucide-react';
import {
  adminApi,
  type MerchantAppInfo,
  type PayoutMerchantPolicyInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, Modal, PaginationBar, PercentInput, Select, useClientPagination } from '@/components/ui';
import { decimalToPercentInput, isValidPercentInput, percentInputToDecimal } from '@/lib/percent';
import { formatAppScopeLabel, PAYOUT_DEDUCT_MODE_LABELS } from './constants';

export function PayoutPolicyPanel({
  merchantId,
  merchantLabel,
  apps,
  currencies,
}: {
  merchantId: number;
  merchantLabel: string;
  apps: MerchantAppInfo[];
  currencies: string[];
}) {
  const [items, setItems] = useState<PayoutMerchantPolicyInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [releasingId, setReleasingId] = useState<number | null>(null);

  const {
    page,
    pageSize,
    total,
    pageItems: pagedItems,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(items, 20);

  // 编辑弹窗
  const [editOpen, setEditOpen] = useState(false);
  const [appId, setAppId] = useState<number>(0);
  const [currency, setCurrency] = useState('');
  const [deductMode, setDeductMode] = useState<number>(1);
  const [balanceRatioLimit, setBalanceRatioLimit] = useState('100');
  const [dupCheckIntervalSec, setDupCheckIntervalSec] = useState('60');
  const [confirmAmountThreshold, setConfirmAmountThreshold] = useState('0');
  const [burstWindowSec, setBurstWindowSec] = useState('5');
  const [burstCountThreshold, setBurstCountThreshold] = useState('0');
  const [confirmApprovers, setConfirmApprovers] = useState('');
  const [remind1Min, setRemind1Min] = useState('10');
  const [remind2Min, setRemind2Min] = useState('20');
  const [timeoutMin, setTimeoutMin] = useState('30');
  const [unclaimedEnabled, setUnclaimedEnabled] = useState(false);
  const [apiVersion, setApiVersion] = useState('');
  const [remark, setRemark] = useState('');
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const loadPolicies = useCallback(async () => {
    if (!merchantId) return;
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listPayoutPolicies({ merchant_id: merchantId });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载代付风控策略失败');
    } finally {
      setLoading(false);
    }
  }, [merchantId]);

  useEffect(() => {
    resetPage();
  }, [merchantId, resetPage]);

  useEffect(() => {
    void loadPolicies();
  }, [loadPolicies]);

  const openModal = (item?: PayoutMerchantPolicyInfo) => {
    setAppId(item?.app_id ?? 0);
    setCurrency(item?.currency ?? '');
    setDeductMode(item?.deduct_mode ?? 1);
    setBalanceRatioLimit(decimalToPercentInput(item?.balance_ratio_limit || '1', true) || '100');
    setDupCheckIntervalSec(String(item?.dup_check_interval_sec ?? 60));
    setConfirmAmountThreshold(item?.confirm_amount_threshold || '0');
    setBurstWindowSec(String(item?.burst_window_sec ?? 5));
    setBurstCountThreshold(String(item?.burst_count_threshold ?? 0));
    setConfirmApprovers(item?.confirm_approvers ?? '');
    setRemind1Min(String(item?.confirm_remind_1_min ?? 10));
    setRemind2Min(String(item?.confirm_remind_2_min ?? 20));
    setTimeoutMin(String(item?.confirm_timeout_min ?? 30));
    setUnclaimedEnabled(Boolean(item?.unclaimed_enabled));
    setApiVersion(item?.api_version ?? '');
    setRemark(item?.remark ?? '');
    setFormError('');
    setEditOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!isValidPercentInput(balanceRatioLimit, { min: 0, max: 100, gtMin: true })) {
      setFormError('可用余额最大比例须在 0~100 之间（如 100 表示 100%）');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      await adminApi.upsertPayoutPolicy({
        merchant_id: merchantId,
        app_id: appId,
        currency: currency.trim().toUpperCase(),
        deduct_mode: deductMode,
        balance_ratio_limit: percentInputToDecimal(balanceRatioLimit, '1'),
        dup_check_interval_sec: Number(dupCheckIntervalSec) || 0,
        confirm_amount_threshold: confirmAmountThreshold.trim() || '0',
        burst_window_sec: Number(burstWindowSec) || 5,
        burst_count_threshold: Number(burstCountThreshold) || 0,
        confirm_approvers: confirmApprovers.trim(),
        confirm_remind_1_min: Number(remind1Min) || 0,
        confirm_remind_2_min: Number(remind2Min) || 0,
        confirm_timeout_min: Number(timeoutMin) || 0,
        unclaimed_enabled: unclaimedEnabled,
        api_version: apiVersion.trim(),
        remark: remark.trim(),
      });
      setEditOpen(false);
      await loadPolicies();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存代付风控策略失败');
    } finally {
      setSaving(false);
    }
  };

  const handleReleaseBurstHold = async (item: PayoutMerchantPolicyInfo) => {
    setReleasingId(item.id);
    setError('');
    try {
      await adminApi.upsertPayoutPolicy({
        merchant_id: merchantId,
        app_id: item.app_id ?? 0,
        currency: item.currency ?? '',
        deduct_mode: item.deduct_mode ?? 1,
        balance_ratio_limit: item.balance_ratio_limit || '1.0000',
        dup_check_interval_sec: item.dup_check_interval_sec ?? 60,
        confirm_amount_threshold: item.confirm_amount_threshold || '0',
        burst_window_sec: item.burst_window_sec ?? 5,
        burst_count_threshold: item.burst_count_threshold ?? 0,
        release_burst_hold: true,
        confirm_approvers: item.confirm_approvers ?? '',
        confirm_remind_1_min: item.confirm_remind_1_min ?? 10,
        confirm_remind_2_min: item.confirm_remind_2_min ?? 20,
        confirm_timeout_min: item.confirm_timeout_min ?? 30,
        unclaimed_enabled: Boolean(item.unclaimed_enabled),
        api_version: item.api_version ?? '',
        remark: item.remark ?? '',
      });
      await loadPolicies();
    } catch (err) {
      setError(err instanceof Error ? err.message : '解除突发挂起状态失败');
    } finally {
      setReleasingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5 text-xs text-slate-600">
          <Button type="button" variant="secondary" size="sm" onClick={() => void loadPolicies()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
          <span>控制单笔扣款方式（外扣/内扣）、防重出款间隔及大额/突发盗刷二次确认安全阀。</span>
        </div>

        <Button type="button" size="sm" onClick={() => openModal()}>
          <Plus className="h-3.5 w-3.5" />
          新增 / 覆盖代付策略
        </Button>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      {loading ? (
        <Card className="p-10 text-center text-sm text-slate-500">加载代付风控策略...</Card>
      ) : items.length === 0 ? (
        <Card className="p-12 text-center text-sm text-slate-500">
          <div className="flex flex-col items-center gap-2">
            <ShieldCheck className="h-7 w-7 text-slate-300" />
            <span>暂无定制代付策略（将按系统默认外扣、100% 余额比例与 60s 防重执行）。</span>
          </div>
        </Card>
      ) : (
        <div className="space-y-4">
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            {pagedItems.map((p) => {
            const held = Boolean(p.burst_hold_active);
            return (
              <Card key={p.id} className="p-5 space-y-4">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone="indigo">{p.currency || '全币种默认'}</Badge>
                      <span className="text-xs font-medium text-slate-700">
                        {formatAppScopeLabel(p.app_id, apps)}
                      </span>
                    </div>
                    <div className="text-[11px] font-mono text-slate-400 mt-1">
                      更新于 {formatDateTime(p.updated_at)}
                    </div>
                  </div>
                  <Button type="button" variant="secondary" size="sm" onClick={() => openModal(p)}>
                    <Pencil className="h-3.5 w-3.5" />
                    编辑策略
                  </Button>
                </div>

                {held && (
                  <Alert tone="red" className="flex flex-wrap items-center justify-between gap-2 text-xs">
                    <div className="flex items-center gap-2">
                      <AlertTriangle className="h-4 w-4 text-rose-700 shrink-0" />
                      <span>当前处于短时突发持续挂起状态（burst_hold_active），新代付将挂起等待人工确认！</span>
                    </div>
                    <Button
                      type="button"
                      variant="danger"
                      size="sm"
                      disabled={releasingId === p.id}
                      onClick={() => void handleReleaseBurstHold(p)}
                    >
                      {releasingId === p.id ? '解除中...' : '人工解除突发挂起'}
                    </Button>
                  </Alert>
                )}

                <div className="grid grid-cols-2 gap-3 text-xs">
                  <div className="rounded-lg bg-slate-50 border border-slate-200/70 p-2.5">
                    <div className="text-slate-500">扣款方式</div>
                    <div className="font-medium text-slate-900 mt-0.5">
                      {PAYOUT_DEDUCT_MODE_LABELS[p.deduct_mode ?? 1]}
                    </div>
                  </div>
                  <div className="rounded-lg bg-slate-50 border border-slate-200/70 p-2.5">
                    <div className="text-slate-500">余额可用比例 / 同卡防重</div>
                    <div className="font-mono font-medium text-slate-900 mt-0.5">
                      {decimalToPercentInput(p.balance_ratio_limit || '1', true) || '100'}% · {p.dup_check_interval_sec ?? 0}s
                    </div>
                  </div>
                  <div className="rounded-lg bg-slate-50 border border-slate-200/70 p-2.5">
                    <div className="text-slate-500">单笔超额 / 突发二次确认阈值</div>
                    <div className="font-mono font-medium text-slate-900 mt-0.5">
                      {Number(p.confirm_amount_threshold || 0) > 0 ? p.confirm_amount_threshold : '关闭'} ·{' '}
                      {(p.burst_count_threshold ?? 0) > 0
                        ? `${p.burst_window_sec ?? 5}s 内超 ${p.burst_count_threshold} 笔`
                        : '突发关闭'}
                    </div>
                  </div>
                  <div className="rounded-lg bg-slate-50 border border-slate-200/70 p-2.5">
                    <div className="text-slate-500">催办与超时自动撤单（分钟）</div>
                    <div className="font-mono font-medium text-slate-900 mt-0.5">
                      {p.confirm_remind_1_min ?? 0} / {p.confirm_remind_2_min ?? 0} / {p.confirm_timeout_min ?? 0}
                    </div>
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500 border-t border-slate-100 pt-2.5">
                  <div>
                    审批人：<span className="font-mono text-slate-800">{p.confirm_approvers || '未限制'}</span>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Badge tone={Boolean(p.unclaimed_enabled) ? 'cyan' : 'slate'}>
                      {Boolean(p.unclaimed_enabled) ? '允许待领取链接' : '仅直连出款'}
                    </Badge>
                    {p.api_version && <Badge tone="slate">{p.api_version}</Badge>}
                  </div>
                </div>
              </Card>
            );
          })}
          </div>
          <PaginationBar
            total={total}
            page={page}
            pageSize={pageSize}
            loading={loading}
            unit="条代付策略"
            onPageChange={setPage}
            onPageSizeChange={setPageSize}
            className="rounded-xl border border-slate-200"
          />
        </div>
      )}

      <Modal
        open={editOpen}
        onClose={() => !saving && setEditOpen(false)}
        size="lg"
        title="配置代付风控与二次确认策略"
        subtitle={merchantLabel}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setEditOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="upsert-payout-policy-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : '保存策略'}
            </Button>
          </>
        }
      >
        <form id="upsert-payout-policy-form" onSubmit={handleSave} className="space-y-4">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label>应用维度</Label>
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
              <Label>适用币种（空串代表全币种默认）</Label>
              <Input
                value={currency}
                onChange={(e) => setCurrency(e.target.value.toUpperCase())}
                list="policy-currency-options"
                placeholder="空表示全局默认 / USD"
                className="font-mono uppercase"
              />
              <datalist id="policy-currency-options">
                {currencies.map((c) => (
                  <option key={c} value={c} />
                ))}
              </datalist>
            </div>
            <div>
              <Label required>扣款方式</Label>
              <Select value={deductMode} onChange={(e) => setDeductMode(Number(e.target.value))}>
                <option value={1}>1 · 外扣（扣余额 [金额+费]）</option>
                <option value={2}>2 · 内扣（收款人扣费 [金额-费]）</option>
              </Select>
            </div>

            <div>
              <Label>可用余额最大比例</Label>
              <PercentInput
                value={balanceRatioLimit}
                onChange={(e) => setBalanceRatioLimit(e.target.value)}
                placeholder="如 100"
              />
            </div>
            <div>
              <Label>同收款人防重间隔（秒，0关闭）</Label>
              <Input
                type="number"
                min={0}
                value={dupCheckIntervalSec}
                onChange={(e) => setDupCheckIntervalSec(e.target.value)}
                className="font-mono"
              />
            </div>
            <div>
              <Label>单笔超额二次确认阈值（0关闭）</Label>
              <Input
                value={confirmAmountThreshold}
                onChange={(e) => setConfirmAmountThreshold(e.target.value)}
                placeholder="0"
                className="font-mono"
              />
            </div>

            <div>
              <Label>突发监控窗口（秒）</Label>
              <Input
                type="number"
                min={1}
                value={burstWindowSec}
                onChange={(e) => setBurstWindowSec(e.target.value)}
                className="font-mono"
              />
            </div>
            <div>
              <Label>突发笔数阈值（0关闭）</Label>
              <Input
                type="number"
                min={0}
                value={burstCountThreshold}
                onChange={(e) => setBurstCountThreshold(e.target.value)}
                className="font-mono"
              />
            </div>
            <div>
              <Label>允许二次确认审批人（逗号分隔）</Label>
              <Input
                value={confirmApprovers}
                onChange={(e) => setConfirmApprovers(e.target.value)}
                placeholder="如：alice,bob"
                className="font-mono"
              />
            </div>

            <div>
              <Label>首次催办（分钟，0关闭）</Label>
              <Input
                type="number"
                min={0}
                value={remind1Min}
                onChange={(e) => setRemind1Min(e.target.value)}
                className="font-mono"
              />
            </div>
            <div>
              <Label>二次催办（分钟，0关闭）</Label>
              <Input
                type="number"
                min={0}
                value={remind2Min}
                onChange={(e) => setRemind2Min(e.target.value)}
                className="font-mono"
              />
            </div>
            <div>
              <Label>超时自动取消（分钟，0关闭）</Label>
              <Input
                type="number"
                min={0}
                value={timeoutMin}
                onChange={(e) => setTimeoutMin(e.target.value)}
                className="font-mono"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 items-center">
            <div>
              <Label>代付网关协议版本（可选）</Label>
              <Input value={apiVersion} onChange={(e) => setApiVersion(e.target.value)} className="font-mono" />
            </div>
            <div className="pt-4">
              <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
                <input
                  type="checkbox"
                  checked={unclaimedEnabled}
                  onChange={(e) => setUnclaimedEnabled(e.target.checked)}
                  className="h-4 w-4 accent-slate-900"
                />
                允许待领取链接代付模式 (draw_url)
              </label>
            </div>
          </div>

          <div>
            <Label>备注</Label>
            <Input value={remark} onChange={(e) => setRemark(e.target.value)} placeholder="策略调整说明" />
          </div>
        </form>
      </Modal>
    </div>
  );
}
