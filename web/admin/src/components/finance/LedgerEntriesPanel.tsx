import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { RefreshCw, RotateCcw, Search } from 'lucide-react';
import { adminApi, type LedgerEntryInfo } from '@/lib/api';
import { Alert, Badge, Button, Card, Input, PaginationBar, Select } from '@/components/ui';
import { OWNER_TYPE_META, POOL_TYPE_META, formatMoneyCell } from './constants';

export function LedgerEntriesPanel({
  currencies,
  initialAccountId,
  initialOwnerType,
  initialOwnerId,
  initialCurrency,
}: {
  currencies: string[];
  initialAccountId?: number;
  initialOwnerType?: number;
  initialOwnerId?: number;
  initialCurrency?: string;
}) {
  const [accountId, setAccountId] = useState(initialAccountId ? String(initialAccountId) : '');
  const [ownerType, setOwnerType] = useState(initialOwnerType || 0);
  const [ownerId, setOwnerId] = useState(initialOwnerId ? String(initialOwnerId) : '');
  const [currency, setCurrency] = useState(initialCurrency || '');
  const [bizType, setBizType] = useState('');
  const [bizNo, setBizNo] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [items, setItems] = useState<LedgerEntryInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    setAccountId(initialAccountId ? String(initialAccountId) : '');
    setOwnerType(initialOwnerType || 0);
    setOwnerId(initialOwnerId ? String(initialOwnerId) : '');
    setCurrency(initialCurrency || '');
    setPage(1);
  }, [initialAccountId, initialOwnerType, initialOwnerId, initialCurrency]);

  const loadEntries = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listLedgerEntries({
        page,
        page_size: pageSize,
        account_id: Number(accountId) || undefined,
        owner_type: ownerType || undefined,
        owner_id: Number(ownerId) || undefined,
        currency: currency || undefined,
        biz_type: bizType.trim() || undefined,
        biz_no: bizNo.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载复式分录流水失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, accountId, ownerType, ownerId, currency, bizType, bizNo]);

  useEffect(() => {
    void loadEntries();
  }, [loadEntries]);

  const handleReset = () => {
    setAccountId('');
    setOwnerType(0);
    setOwnerId('');
    setCurrency('');
    setBizType('');
    setBizNo('');
    setPage(1);
  };

  return (
    <div className="space-y-4">
      <Card className="p-4">
        <div className="grid grid-cols-2 md:grid-cols-6 gap-3">
          <Input
            type="number"
            min={1}
            value={accountId}
            onChange={(e) => {
              setAccountId(e.target.value);
              setPage(1);
            }}
            placeholder="账户 ID"
          />
          <Select
            value={ownerType}
            onChange={(e) => {
              setOwnerType(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>全部主体类型</option>
            <option value={1}>商户</option>
            <option value={2}>代理</option>
            <option value={3}>平台</option>
            <option value={4}>介绍人</option>
          </Select>
          <Input
            type="number"
            min={1}
            value={ownerId}
            onChange={(e) => {
              setOwnerId(e.target.value);
              setPage(1);
            }}
            placeholder="主体 ID"
          />
          <Select
            value={currency}
            onChange={(e) => {
              setCurrency(e.target.value);
              setPage(1);
            }}
          >
            <option value="">全部币种</option>
            {currencies.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </Select>
          <Input
            value={bizType}
            onChange={(e) => {
              setBizType(e.target.value);
              setPage(1);
            }}
            placeholder="业务类型 (如 ADJUST)"
          />
          <div className="flex items-center gap-2">
            <div className="relative flex-1">
              <Search className="h-3.5 w-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
              <Input
                className="pl-8"
                value={bizNo}
                onChange={(e) => {
                  setBizNo(e.target.value);
                  setPage(1);
                }}
                placeholder="业务单号"
              />
            </div>
            <Button type="button" variant="ghost" size="sm" onClick={handleReset} title="重置筛选">
              <RotateCcw className="h-3.5 w-3.5" />
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => void loadEntries()}
              disabled={loading}
              title="刷新"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            </Button>
          </div>
        </div>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                <th className="py-2.5 px-3.5 font-medium">分录号 / 凭证号</th>
                <th className="py-2.5 px-3.5 font-medium">账户归属</th>
                <th className="py-2.5 px-3.5 font-medium">资金池</th>
                <th className="py-2.5 px-3.5 font-medium">业务类型 / 单号</th>
                <th className="py-2.5 px-3.5 font-medium text-right">变动金额</th>
                <th className="py-2.5 px-3.5 font-medium text-right">变动前 → 变动后</th>
                <th className="py-2.5 px-3.5 font-medium">备注</th>
                <th className="py-2.5 px-3.5 font-medium">记账时间</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading && items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-12 text-center text-slate-500">
                    正在加载复式分录流水...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-12 text-center text-slate-400">
                    暂无符合条件的复式分录记录
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const ownerMeta = OWNER_TYPE_META[row.owner_type];
                  const poolMeta = POOL_TYPE_META[row.pool_type];
                  const isCredit = row.direction === 1;
                  return (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      <td className="py-2.5 px-3.5 font-mono">
                        <div className="text-slate-900 font-medium">{row.entry_no}</div>
                        <div className="text-[11px] text-slate-400">{row.journal_no}</div>
                      </td>
                      <td className="py-2.5 px-3.5">
                        <div className="flex items-center gap-1.5">
                          <span className="font-mono text-slate-700">#{row.account_id}</span>
                          <Badge tone={ownerMeta?.tone ?? 'slate'}>
                            {ownerMeta?.label ?? '主体'} {row.owner_id}
                          </Badge>
                          <Badge tone="slate">{row.currency}</Badge>
                        </div>
                      </td>
                      <td className="py-2.5 px-3.5">
                        <Badge tone={poolMeta?.tone ?? 'slate'}>
                          {poolMeta?.label ?? `池${row.pool_type}`}
                        </Badge>
                      </td>
                      <td className="py-2.5 px-3.5 font-mono">
                        <div className="text-slate-800">{row.biz_type}</div>
                        <div className="text-[11px] text-slate-500">{row.biz_no}</div>
                      </td>
                      <td className="py-2.5 px-3.5 text-right font-mono font-semibold">
                        <span className={isCredit ? 'text-emerald-700' : 'text-rose-700'}>
                          {isCredit ? '+' : '-'}
                          {formatMoneyCell(row.amount)}
                        </span>
                      </td>
                      <td className="py-2.5 px-3.5 text-right font-mono text-slate-600 whitespace-nowrap">
                        {formatMoneyCell(row.balance_before)} → {formatMoneyCell(row.balance_after)}
                      </td>
                      <td className="py-2.5 px-3.5 text-slate-600 max-w-[200px] truncate" title={row.remark}>
                        {row.remark || '-'}
                      </td>
                      <td className="py-2.5 px-3.5 font-mono text-slate-500 whitespace-nowrap">
                        {formatDateTime(row.created_at)}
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
          unit="条分录"
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      </Card>
    </div>
  );
}
