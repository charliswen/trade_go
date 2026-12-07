import { useEffect, useState } from 'react';
import { adminApi, type FinanceAccountInfo, type MerchantInfo } from '@/lib/api';
import { Alert, Button, Input, Label, Modal, Select } from '@/components/ui';

const DEFAULT_SUBTYPE_BY_OWNER: Record<number, string> = {
  1: 'MERCHANT_MAIN',
  2: 'AGENT_COMMISSION',
  3: 'PLATFORM_CLEARING',
  4: 'REFERRER_COMMISSION',
};

const PLATFORM_SUBTYPES = [
  'PLATFORM_CLEARING',
  'PLATFORM_FEE',
  'PLATFORM_ADVANCE',
  'PLATFORM_WITHDRAW',
];

export function EnsureAccountModal({
  open,
  onClose,
  currencies,
  merchants,
  defaultOwnerType,
  defaultOwnerId,
  defaultCurrency,
  onEnsured,
}: {
  open: boolean;
  onClose: () => void;
  currencies: string[];
  merchants: MerchantInfo[];
  defaultOwnerType?: number;
  defaultOwnerId?: number;
  defaultCurrency?: string;
  onEnsured: (account: FinanceAccountInfo | undefined) => void;
}) {
  const [ownerType, setOwnerType] = useState<number>(defaultOwnerType || 1);
  const [ownerIdInput, setOwnerIdInput] = useState<string>(
    defaultOwnerId ? String(defaultOwnerId) : '',
  );
  const [currency, setCurrency] = useState<string>(
    defaultCurrency || currencies[0] || 'BRL',
  );
  const [subType, setSubType] = useState<string>(
    DEFAULT_SUBTYPE_BY_OWNER[defaultOwnerType || 1] || 'MERCHANT_MAIN',
  );
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    const initOwnerType = defaultOwnerType && defaultOwnerType >= 1 && defaultOwnerType <= 4 ? defaultOwnerType : 1;
    setOwnerType(initOwnerType);
    setOwnerIdInput(defaultOwnerId && defaultOwnerId > 0 ? String(defaultOwnerId) : '');
    setCurrency(defaultCurrency || currencies[0] || 'BRL');
    setSubType(DEFAULT_SUBTYPE_BY_OWNER[initOwnerType] || 'MERCHANT_MAIN');
    setError('');
  }, [open, defaultOwnerType, defaultOwnerId, defaultCurrency, currencies]);

  const handleOwnerTypeChange = (nextType: number) => {
    setOwnerType(nextType);
    setSubType(DEFAULT_SUBTYPE_BY_OWNER[nextType] || 'MERCHANT_MAIN');
    if (nextType === 3) {
      setOwnerIdInput('0');
    } else if (ownerIdInput === '0') {
      setOwnerIdInput('');
    }
  };

  const filteredSubjects = merchants.filter((m) => {
    if (ownerType === 1) return m.merchant_type === 2;
    if (ownerType === 2) return m.merchant_type === 1;
    if (ownerType === 4) return m.merchant_type === 3;
    return false;
  });

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    const parsedOwnerId = ownerType === 3 ? 0 : Number(ownerIdInput.trim());
    if (ownerType !== 3 && (!Number.isInteger(parsedOwnerId) || parsedOwnerId <= 0)) {
      setError('请选择或输入合法的主体 ID（正整数）');
      return;
    }
    const cleanCurrency = currency.trim().toUpperCase();
    if (!cleanCurrency) {
      setError('请选择币种');
      return;
    }
    setSubmitting(true);
    try {
      const res = await adminApi.ensureFinanceAccount({
        owner_type: ownerType,
        owner_id: parsedOwnerId,
        currency: cleanCurrency,
        account_sub_type: subType.trim() || undefined,
      });
      onEnsured(res.account);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '开立托管账户失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="开立 / 获取托管账户"
      subtitle="幂等开立六池隔离资金账户；若主体+币种+子账户已存在则直接返回现有账户"
      size="md"
      footer={
        <>
          <Button type="button" variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button type="submit" form="ensure-account-form" disabled={submitting}>
            {submitting ? '提交中...' : '确认开立'}
          </Button>
        </>
      }
    >
      <form id="ensure-account-form" onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        {error && <Alert tone="red">{error}</Alert>}

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <div>
            <Label required>归属主体类型</Label>
            <Select
              value={ownerType}
              onChange={(e) => handleOwnerTypeChange(Number(e.target.value))}
            >
              <option value={1}>1 - 商户 (Merchant)</option>
              <option value={2}>2 - 代理 (Agent)</option>
              <option value={3}>3 - 平台自有 (Platform)</option>
              <option value={4}>4 - 介绍人 (Referrer)</option>
            </Select>
          </div>

          <div>
            <Label required>币种</Label>
            <Select value={currency} onChange={(e) => setCurrency(e.target.value)}>
              {currencies.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </div>
        </div>

        {ownerType !== 3 ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div>
              <Label>快捷选择主体</Label>
              <Select
                value={filteredSubjects.some((m) => String(m.id) === ownerIdInput) ? ownerIdInput : ''}
                onChange={(e) => {
                  if (e.target.value) setOwnerIdInput(e.target.value);
                }}
              >
                <option value="">-- 手动输入或从列表选择 --</option>
                {filteredSubjects.map((m) => (
                  <option key={m.id} value={String(m.id)}>
                    #{m.id} · {m.merchant_no} ({m.merchant_name})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>主体 ID (owner_id)</Label>
              <Input
                type="number"
                min={1}
                value={ownerIdInput}
                onChange={(e) => setOwnerIdInput(e.target.value)}
                placeholder="例如：1"
              />
            </div>
          </div>
        ) : (
          <Alert tone="cyan">
            平台自有账户固定使用 `owner_id = 0`，通过子账户类型区分平台清分户、手续费收入户、垫资备付金户或出款专户。
          </Alert>
        )}

        <div>
          <Label>子账户类型 (account_sub_type)</Label>
          {ownerType === 3 ? (
            <Select value={subType} onChange={(e) => setSubType(e.target.value)}>
              {PLATFORM_SUBTYPES.map((st) => (
                <option key={st} value={st}>
                  {st}
                </option>
              ))}
            </Select>
          ) : (
            <Input
              value={subType}
              onChange={(e) => setSubType(e.target.value)}
              placeholder="默认 MERCHANT_MAIN / AGENT_COMMISSION"
            />
          )}
        </div>
      </form>
    </Modal>
  );
}
