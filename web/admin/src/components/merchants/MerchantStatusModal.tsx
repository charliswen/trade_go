import { useState, type FormEvent } from 'react';
import { Alert, Badge, Button, Label, Modal, Select, Textarea } from '@/components/ui';
import { adminApi, type MerchantInfo } from '@/lib/api';
import { MERCHANT_STATUS_META } from './constants';

const STATUS_OPTIONS = [
  { value: 1, description: '按现有配置开放业务' },
  { value: 5, description: '纳入重点风控监控' },
  { value: 6, description: '限制交易配额' },
  { value: 3, description: '暂停出款与资金动账' },
  { value: 2, description: '停止 API 及登录访问' },
  { value: 4, description: '注销主体并归档' },
];

export const MERCHANT_STATUS_ORDER = STATUS_OPTIONS.map(({ value }) => value);

export function MerchantStatusModal({
  merchant,
  onClose,
  onSaved,
}: {
  merchant: MerchantInfo;
  onClose: () => void;
  onSaved: (message: string) => void;
}) {
  const currentStatus = merchant.status ?? 1;
  const current = MERCHANT_STATUS_META[currentStatus] ?? { label: '未知', tone: 'slate' as const };
  const [targetStatus, setTargetStatus] = useState(0);
  const [reason, setReason] = useState('');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (saving) return;
    if (!targetStatus || targetStatus === currentStatus) {
      setError('请选择与当前不同的目标状态');
      return;
    }
    if (!reason.trim()) {
      setError('请填写变更原因');
      return;
    }
    setSaving(true);
    setError('');
    try {
      await adminApi.updateMerchantStatus(merchant.id, { target_status: targetStatus, reason: reason.trim() });
      onSaved(`${merchant.merchant_no} 的状态已变更为「${MERCHANT_STATUS_META[targetStatus].label}」`);
    } catch (err) {
      setError(err instanceof Error ? err.message : '变更商户状态失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      open
      size="sm"
      title="变更商户状态"
      subtitle={`${merchant.merchant_no} · ${merchant.merchant_name}`}
      badge={<Badge tone={current.tone} dot>当前：{current.label}</Badge>}
      onClose={() => { if (!saving) onClose(); }}
      closeOnBackdrop={!saving}
      footer={(
        <>
          <Button type="button" size="sm" variant="secondary" disabled={saving} onClick={onClose}>取消</Button>
          <Button type="submit" form="merchant-list-status-form" size="sm" disabled={saving}>
            {saving ? '提交中…' : '确认变更'}
          </Button>
        </>
      )}
    >
      <form id="merchant-list-status-form" onSubmit={handleSubmit} className="space-y-apple-sm">
        {error && <Alert tone="red">{error}</Alert>}
        <div>
          <Label htmlFor="merchant-list-target-status" required>目标状态</Label>
          <Select
            id="merchant-list-target-status"
            required
            disabled={saving}
            value={targetStatus || ''}
            onChange={(event) => setTargetStatus(Number(event.target.value))}
          >
            <option value="" disabled>请选择目标状态</option>
            {STATUS_OPTIONS.map(({ value, description }) => (
              <option key={value} value={value} disabled={value === currentStatus}>
                {MERCHANT_STATUS_META[value].label}（{description}）
              </option>
            ))}
          </Select>
        </div>
        <div>
          <Label htmlFor="merchant-list-status-reason" required>变更原因（写入审计日志）</Label>
          <Textarea
            id="merchant-list-status-reason"
            required
            disabled={saving}
            rows={3}
            placeholder="请输入状态变更依据或风控工单号…"
            value={reason}
            onChange={(event) => setReason(event.target.value)}
          />
        </div>
      </form>
    </Modal>
  );
}
