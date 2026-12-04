import { useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { adminApi, type MerchantInfo } from '@/lib/api';
import { Alert, Badge, Card, Input } from '@/components/ui';

export function MerchantsPage() {
  const [items, setItems] = useState<MerchantInfo[]>([]);
  const [keyword, setKeyword] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    setLoading(true);
    adminApi
      .listMerchants({ page: 1, page_size: 50, keyword })
      .then((res) => {
        setItems(res.items ?? []);
        setError('');
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载商户列表失败'))
      .finally(() => setLoading(false));
  }, [keyword]);

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">下游商户</h1>
          <p className="text-sm text-slate-500 mt-0.5">查看已接入收单/代付平台的商户主体与状态</p>
        </div>
        <div className="w-64">
          <Input
            placeholder="搜索商户号或名称..."
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
          />
        </div>
      </div>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <table className="w-full text-sm text-left">
          <thead className="bg-slate-50 border-b border-slate-200/80 text-xs font-medium text-slate-500">
            <tr>
              <th className="px-4 py-3">商户号</th>
              <th className="px-4 py-3">商户名称</th>
              <th className="px-4 py-3">国家 / 币种</th>
              <th className="px-4 py-3">状态</th>
              <th className="px-4 py-3">创建时间</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {loading ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-slate-400">
                  加载中...
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-slate-400">
                  暂无商户数据
                </td>
              </tr>
            ) : (
              items.map((m) => (
                <tr key={m.id} className="hover:bg-slate-50/70">
                  <td className="px-4 py-3 font-mono text-xs text-slate-700">{m.merchant_no}</td>
                  <td className="px-4 py-3 font-medium text-slate-900">{m.merchant_name}</td>
                  <td className="px-4 py-3 text-slate-600">
                    {m.country_code || '-'} / {m.default_currency || '-'}
                  </td>
                  <td className="px-4 py-3">
                    <Badge tone={m.status === 1 ? 'green' : 'slate'}>
                      {m.status === 1 ? '正常' : `状态 ${m.status}`}
                    </Badge>
                  </td>
                  <td className="px-4 py-3 text-xs text-slate-500">{formatDateTime(m.created_at)}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </Card>
    </div>
  );
}
