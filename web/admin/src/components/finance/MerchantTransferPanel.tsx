import { useState } from 'react';
import { ArrowRightLeft, RefreshCw } from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type MerchantInfo,
  type TransferMerchantBalanceResp,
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

export function MerchantTransferPanel({
  profile,
  merchants,
  currencies,
  initialMerchantId,
}: {
  profile: AdminProfile | null;
  merchants: MerchantInfo[];
  currencies: string[];
  initialMerchantId?: number;
}) {
  const canTransfer = hasAdminPermission(profile, FINANCE_PERMS.RESERVE_MANAGE);

  const [fromMerchantId, setFromMerchantId] = useState(
    initialMerchantId ? String(initialMerchantId) : '',
  );
  const [toMerchantId, setToMerchantId] = useState('');
  const [currency, setCurrency] = useState(currencies[0] || 'BRL');
  const [amount, setAmount] = useState('');
  const [idemKey, setIdemKey] = useState(() => generateIdempotencyKey('TRF'));
  const [remark, setRemark] = useState('');

  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [receipt, setReceipt] = useState<TransferMerchantBalanceResp | null>(null);

  const merchantSubjects = merchants.filter((m) => m.merchant_type === 2 || m.merchant_type === 1);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setReceipt(null);
    const fromId = Number(fromMerchantId.trim());
    const toId = Number(toMerchantId.trim());
    if (!Number.isInteger(fromId) || fromId <= 0 || !Number.isInteger(toId) || toId <= 0) {
      setError('请选择或填写有效的转出商户 ID 与转入商户 ID');
      return;
    }
    if (fromId === toId) {
      setError('转出商户与转入商户不能为同一主体');
      return;
    }
    if (!amount.trim()) {
      setError('请填写互转金额');
      return;
    }
    setSubmitting(true);
    try {
      const res = await adminApi.transferFinanceMerchantBalance({
        idempotency_key: idemKey.trim() || generateIdempotencyKey('TRF'),
        from_merchant_id: fromId,
        to_merchant_id: toId,
        currency: currency.trim().toUpperCase(),
        amount: amount.trim(),
        remark: remark.trim() || undefined,
      });
      setReceipt(res);
      setIdemKey(generateIdempotencyKey('TRF'));
      setAmount('');
    } catch (err) {
      setError(err instanceof Error ? err.message : '商户余额互转失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="grid grid-cols-1 lg:grid-cols-5 gap-4">
      <Card className="lg:col-span-3 p-5">
        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <ArrowRightLeft className="h-4 w-4 text-slate-800" />
              <h3 className="text-sm font-semibold text-slate-900">同币种商户间可用余额互转</h3>
            </div>
            <Badge tone="indigo">reserve_manage</Badge>
          </div>

          {error && <Alert tone="red">{error}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div>
              <Label required>转出商户 (From)</Label>
              <Select
                disabled={!canTransfer}
                value={fromMerchantId}
                onChange={(e) => setFromMerchantId(e.target.value)}
              >
                <option value="">-- 选择转出商户 --</option>
                {merchantSubjects.map((m) => (
                  <option key={m.id} value={String(m.id)}>
                    #{m.id} · {m.merchant_no} ({m.merchant_name})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>转入商户 (To)</Label>
              <Select
                disabled={!canTransfer}
                value={toMerchantId}
                onChange={(e) => setToMerchantId(e.target.value)}
              >
                <option value="">-- 选择转入商户 --</option>
                {merchantSubjects.map((m) => (
                  <option key={m.id} value={String(m.id)}>
                    #{m.id} · {m.merchant_no} ({m.merchant_name})
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3.5">
            <div>
              <Label required>转出商户 ID</Label>
              <Input
                type="number"
                min={1}
                disabled={!canTransfer}
                value={fromMerchantId}
                onChange={(e) => setFromMerchantId(e.target.value)}
              />
            </div>
            <div>
              <Label required>转入商户 ID</Label>
              <Input
                type="number"
                min={1}
                disabled={!canTransfer}
                value={toMerchantId}
                onChange={(e) => setToMerchantId(e.target.value)}
              />
            </div>
            <div>
              <Label required>互转币种</Label>
              <Select
                disabled={!canTransfer}
                value={currency}
                onChange={(e) => setCurrency(e.target.value)}
              >
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div>
              <Label required>互转金额</Label>
              <Input
                disabled={!canTransfer}
                value={amount}
                onChange={(e) => setAmount(e.target.value)}
                placeholder="100.00"
              />
            </div>
            <div>
              <Label required>幂等键 (idempotency_key)</Label>
              <div className="flex gap-1.5">
                <Input
                  disabled={!canTransfer}
                  value={idemKey}
                  onChange={(e) => setIdemKey(e.target.value)}
                />
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  disabled={!canTransfer}
                  onClick={() => setIdemKey(generateIdempotencyKey('TRF'))}
                  title="重新生成幂等键"
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                </Button>
              </div>
            </div>
          </div>

          <div>
            <Label>互转说明备注</Label>
            <Textarea
              rows={2}
              disabled={!canTransfer}
              value={remark}
              onChange={(e) => setRemark(e.target.value)}
              placeholder="同集团下子商户资金调拨..."
            />
          </div>

          <Button type="submit" disabled={!canTransfer || submitting}>
            {submitting ? '划转处理中...' : '确认执行余额互转'}
          </Button>
        </form>
      </Card>

      <Card className="lg:col-span-2 p-5 space-y-3.5 bg-slate-50/60">
        <h4 className="text-sm font-semibold text-slate-900">划转规则与结果回执</h4>
        <ul className="text-xs text-slate-600 space-y-1.5 list-disc pl-4">
          <li>仅支持同币种可用余额池（<code>MERCHANT_MAIN</code>）划转。</li>
          <li>转出账户必须处于正常态（禁止只进不出/全冻结/销户）；转入账户不得为全冻结或销户。</li>
          <li>采用固定升序行锁加锁防止死锁，并生成双边借贷分录（<code>MERCHANT_TRANSFER</code>）。</li>
        </ul>

        {receipt && (
          <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 space-y-2 text-xs">
            <div className="font-semibold text-emerald-900">互转成功</div>
            <div className="font-mono text-emerald-800">凭证号：{receipt.journal_no}</div>
            {receipt.from_account && (
              <div className="text-slate-700 font-mono">
                转出账户 #{receipt.from_account.id} 可用余额：
                <strong>{formatMoneyCell(receipt.from_account.available_balance)}</strong>{' '}
                {receipt.from_account.currency}
              </div>
            )}
            {receipt.to_account && (
              <div className="text-slate-700 font-mono">
                转入账户 #{receipt.to_account.id} 可用余额：
                <strong>{formatMoneyCell(receipt.to_account.available_balance)}</strong>{' '}
                {receipt.to_account.currency}
              </div>
            )}
          </div>
        )}
      </Card>
    </div>
  );
}
