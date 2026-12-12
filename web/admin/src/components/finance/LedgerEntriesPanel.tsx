import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { CheckCircle2, FileCheck2, RefreshCw, RotateCcw, Scale, Search, XCircle } from 'lucide-react';
import {
  adminApi,
  type CheckLedgerTrialBalanceResp,
  type GetLedgerJournalResp,
  type LedgerEntryInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Modal, PaginationBar, Select } from '@/components/ui';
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

  // 复式凭证借贷平衡核验弹窗
  const [journalOpen, setJournalOpen] = useState(false);
  const [journalLoading, setJournalLoading] = useState(false);
  const [journalDetail, setJournalDetail] = useState<GetLedgerJournalResp | null>(null);

  // 全平台多币种六池总账试算平衡弹窗
  const [trialOpen, setTrialOpen] = useState(false);
  const [trialLoading, setTrialLoading] = useState(false);
  const [trialData, setTrialData] = useState<CheckLedgerTrialBalanceResp | null>(null);

  const openJournalModal = async (journalNo: string) => {
    setJournalOpen(true);
    setJournalLoading(true);
    setJournalDetail(null);
    try {
      const res = await adminApi.getFinanceJournal(journalNo);
      setJournalDetail(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载复式凭证详情失败');
      setJournalOpen(false);
    } finally {
      setJournalLoading(false);
    }
  };

  const openTrialBalance = async () => {
    setTrialOpen(true);
    setTrialLoading(true);
    setTrialData(null);
    try {
      const res = await adminApi.checkFinanceTrialBalance(currency || undefined);
      setTrialData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : '执行总账试算平衡失败');
      setTrialOpen(false);
    } finally {
      setTrialLoading(false);
    }
  };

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
              onClick={() => void openTrialBalance()}
              title="全平台总账试算平衡核验"
            >
              <Scale className="h-3.5 w-3.5" />
              试算平衡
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
                        <div className="text-apple-ink font-medium">{row.entry_no}</div>
                        <button
                          type="button"
                          onClick={() => void openJournalModal(row.journal_no)}
                          className="inline-flex items-center gap-1 text-xs text-apple-primary hover:underline cursor-pointer"
                          title="点击查看整张复式凭证与借贷平衡校验"
                        >
                          <FileCheck2 className="h-3 w-3" />
                          {row.journal_no}
                        </button>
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

      {/* 复式记账凭证借贷平衡核验弹窗 */}
      <Modal
        open={journalOpen}
        onClose={() => setJournalOpen(false)}
        title="复式记账凭证核验"
        subtitle={journalDetail?.journal?.journal_no}
        footer={
          <Button type="button" size="sm" variant="secondary" onClick={() => setJournalOpen(false)}>
            关闭
          </Button>
        }
      >
        {journalLoading ? (
          <div className="py-10 text-center text-xs text-apple-ink-muted-48">
            正在加载复式凭证与分录校验…
          </div>
        ) : journalDetail?.journal ? (
          <div className="space-y-4 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3.5 py-2.5">
              <div className="space-y-0.5">
                <div className="font-mono font-semibold text-apple-ink">
                  {journalDetail.journal.biz_type} · {journalDetail.journal.biz_no}
                </div>
                <div className="text-apple-ink-muted-48">
                  币种 {journalDetail.journal.currency} · 记账时间{' '}
                  {formatDateTime(journalDetail.journal.posted_at || journalDetail.journal.created_at)}
                </div>
              </div>
              <Badge tone={journalDetail.balanced ? 'green' : 'red'}>
                {journalDetail.balanced ? (
                  <span className="inline-flex items-center gap-1">
                    <CheckCircle2 className="h-3.5 w-3.5" />
                    借贷守恒平衡（净和 0）
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1">
                    <XCircle className="h-3.5 w-3.5" />
                    凭证异常（净和 {journalDetail.net_custody_sum}）
                  </span>
                )}
              </Badge>
            </div>

            <div className="grid grid-cols-3 gap-2.5 font-mono">
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">增加方合计 (+)</div>
                <div className="mt-0.5 font-semibold text-emerald-700">
                  +{formatMoneyCell(journalDetail.credit_total)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">减少方合计 (-)</div>
                <div className="mt-0.5 font-semibold text-rose-700">
                  -{formatMoneyCell(journalDetail.debit_total)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">托管清算净和</div>
                <div className="mt-0.5 font-semibold text-apple-ink">
                  {formatMoneyCell(journalDetail.net_custody_sum)}
                </div>
              </div>
            </div>

            <div className="overflow-x-auto rounded-apple-md border border-apple-hairline">
              <table className="w-full text-left border-collapse text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                  <tr>
                    <th className="py-2 px-3 font-medium">账户归属</th>
                    <th className="py-2 px-3 font-medium">资金池</th>
                    <th className="py-2 px-3 font-medium text-right">变动额</th>
                    <th className="py-2 px-3 font-medium text-right">变动前 → 变动后</th>
                    <th className="py-2 px-3 font-medium">说明</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {(journalDetail.entries ?? []).map((e) => {
                    const om = OWNER_TYPE_META[e.owner_type];
                    const pm = POOL_TYPE_META[e.pool_type];
                    const isCredit = e.direction === 1;
                    return (
                      <tr key={e.id}>
                        <td className="py-2 px-3 font-mono">
                          #{e.account_id} · {om?.label ?? '主体'} {e.owner_id}
                        </td>
                        <td className="py-2 px-3">
                          <Badge tone={pm?.tone ?? 'slate'}>{pm?.label ?? `池${e.pool_type}`}</Badge>
                        </td>
                        <td className="py-2 px-3 text-right font-mono font-semibold">
                          <span className={isCredit ? 'text-emerald-700' : 'text-rose-700'}>
                            {isCredit ? '+' : '-'}
                            {formatMoneyCell(e.amount)}
                          </span>
                        </td>
                        <td className="py-2 px-3 text-right font-mono text-apple-ink-muted-80">
                          {formatMoneyCell(e.balance_before)} → {formatMoneyCell(e.balance_after)}
                        </td>
                        <td className="py-2 px-3 text-apple-ink-muted-80">{e.remark || '-'}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>
        ) : null}
      </Modal>

      {/* 全平台多币种六池总账试算平衡弹窗 */}
      <Modal
        open={trialOpen}
        onClose={() => setTrialOpen(false)}
        title="全平台总账试算平衡报告"
        subtitle={trialData?.checked_at ? `核验时间：${formatDateTime(trialData.checked_at)}` : undefined}
        footer={
          <Button type="button" size="sm" variant="secondary" onClick={() => setTrialOpen(false)}>
            关闭
          </Button>
        }
      >
        {trialLoading ? (
          <div className="py-10 text-center text-xs text-apple-ink-muted-48">
            正在汇总全平台账户六池余额并执行试算平衡…
          </div>
        ) : trialData ? (
          <div className="space-y-3 text-xs">
            <Alert tone={trialData.all_balanced ? 'green' : 'red'}>
              {trialData.all_balanced
                ? '全平台所有币种复式总账试算平衡通过（非预支托管/清算净和严格为 0）。'
                : '检测到部分币种总账试算净和不为 0，请立即排查近期调账与异常分录！'}
            </Alert>
            <div className="overflow-x-auto rounded-apple-md border border-apple-hairline">
              <table className="w-full text-left border-collapse text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                  <tr>
                    <th className="py-2 px-3 font-medium">币种</th>
                    <th className="py-2 px-3 font-medium text-right">商户可用 / 待结 / 冻结</th>
                    <th className="py-2 px-3 font-medium text-right">滚保 / 定额保</th>
                    <th className="py-2 px-3 font-medium text-right">平台清算 / 费户</th>
                    <th className="py-2 px-3 font-medium text-right">全局净和</th>
                    <th className="py-2 px-3 font-medium">结果</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft font-mono">
                  {(trialData.items ?? []).map((it) => (
                    <tr key={it.currency}>
                      <td className="py-2 px-3 font-semibold text-apple-ink">
                        {it.currency} ({it.account_count})
                      </td>
                      <td className="py-2 px-3 text-right">
                        {formatMoneyCell(it.merchant_available)} / {formatMoneyCell(it.merchant_pending)} /{' '}
                        {formatMoneyCell(it.merchant_frozen)}
                      </td>
                      <td className="py-2 px-3 text-right">
                        {formatMoneyCell(it.merchant_rolling_reserve)} /{' '}
                        {formatMoneyCell(it.merchant_fixed_reserve)}
                      </td>
                      <td className="py-2 px-3 text-right">
                        {formatMoneyCell(it.platform_clearing)} / {formatMoneyCell(it.platform_fee)}
                      </td>
                      <td className="py-2 px-3 text-right font-semibold">
                        {formatMoneyCell(it.net_custody_sum)}
                      </td>
                      <td className="py-2 px-3">
                        <Badge tone={it.balanced ? 'green' : 'red'}>
                          {it.balanced ? '平衡' : '异常'}
                        </Badge>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        ) : null}
      </Modal>
    </div>
  );
}
