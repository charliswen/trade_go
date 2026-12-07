import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  Calendar,
  CloudDownload,
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
  Trash2,
} from 'lucide-react';
import { adminApi, type AdminProfile, type HolidayInfo } from '@/lib/api';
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
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  FINANCE_PERMS,
  HOLIDAY_DAY_TYPE_META,
  hasAdminPermission,
} from './constants';

const POPULAR_COUNTRIES: { code: string; label: string }[] = [
  { code: 'BR', label: 'BR - 巴西' },
  { code: 'US', label: 'US - 美国' },
  { code: 'MX', label: 'MX - 墨西哥' },
  { code: 'SG', label: 'SG - 新加坡' },
  { code: 'PH', label: 'PH - 菲律宾' },
  { code: 'GB', label: 'GB - 英国' },
  { code: 'CN', label: 'CN - 中国' },
  { code: 'HK', label: 'HK - 中国香港' },
  { code: 'ID', label: 'ID - 印度尼西亚' },
  { code: 'CO', label: 'CO - 哥伦比亚' },
  { code: 'CL', label: 'CL - 智利' },
  { code: 'PE', label: 'PE - 秘鲁' },
  { code: 'MY', label: 'MY - 马来西亚' },
  { code: 'TH', label: 'TH - 泰国' },
  { code: 'VN', label: 'VN - 越南' },
  { code: 'IN', label: 'IN - 印度' },
  { code: 'JP', label: 'JP - 日本' },
  { code: 'KR', label: 'KR - 韩国' },
  { code: 'DE', label: 'DE - 德国' },
  { code: 'FR', label: 'FR - 法国' },
  { code: 'CA', label: 'CA - 加拿大' },
  { code: 'AU', label: 'AU - 澳大利亚' },
  { code: 'NG', label: 'NG - 尼日利亚' },
  { code: 'ZA', label: 'ZA - 南非' },
  { code: 'AE', label: 'AE - 阿联酋' },
];

export function HolidayCalendarPanel({ profile }: { profile: AdminProfile | null }) {
  const canEdit = hasAdminPermission(profile, FINANCE_PERMS.POLICY_EDIT);

  const [countryCode, setCountryCode] = useState('');
  const [startDate, setStartDate] = useState('');
  const [endDate, setEndDate] = useState('');
  const [dayType, setDayType] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [items, setItems] = useState<HolidayInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [syncSuccessMsg, setSyncSuccessMsg] = useState('');

  // 手动新增/编辑弹窗
  const [modalOpen, setModalOpen] = useState(false);
  const [editingRow, setEditingRow] = useState<HolidayInfo | null>(null);
  const [fCountry, setFCountry] = useState('');
  const [fDate, setFDate] = useState('');
  const [fDayType, setFDayType] = useState(1);
  const [fName, setFName] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveErr, setSaveErr] = useState('');

  // 一键从 Nager.Date 同步全年节假日弹窗
  const [syncOpen, setSyncOpen] = useState(false);
  const [syncCountry, setSyncCountry] = useState('BR');
  const [syncYear, setSyncYear] = useState(() => String(new Date().getUTCFullYear()));
  const [syncOverwrite, setSyncOverwrite] = useState(false);
  const [syncIncludeRegional, setSyncIncludeRegional] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [syncErr, setSyncErr] = useState('');

  const loadHolidays = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listFinanceHolidays({
        page,
        page_size: pageSize,
        country_code: countryCode.trim().toUpperCase() || undefined,
        start_date: startDate || undefined,
        end_date: endDate || undefined,
        day_type: dayType || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载节假日日历失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, countryCode, startDate, endDate, dayType]);

  useEffect(() => {
    void loadHolidays();
  }, [loadHolidays]);

  const openCreateModal = () => {
    setEditingRow(null);
    setFCountry(countryCode.trim().toUpperCase());
    setFDate(new Date().toISOString().slice(0, 10));
    setFDayType(1);
    setFName('');
    setSaveErr('');
    setModalOpen(true);
  };

  const openEditModal = (row: HolidayInfo) => {
    setEditingRow(row);
    setFCountry(row.country_code);
    setFDate(row.calendar_date);
    setFDayType(row.day_type);
    setFName(row.name);
    setSaveErr('');
    setModalOpen(true);
  };

  const openSyncModal = () => {
    const cleanFilter = countryCode.trim().toUpperCase();
    setSyncCountry(cleanFilter.length === 2 ? cleanFilter : 'BR');
    setSyncYear(String(new Date().getUTCFullYear()));
    setSyncOverwrite(false);
    setSyncIncludeRegional(false);
    setSyncErr('');
    setSyncOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaveErr('');
    if (!fDate) {
      setSaveErr('请选择日期');
      return;
    }
    setSaving(true);
    try {
      await adminApi.upsertFinanceHoliday({
        country_code: fCountry.trim().toUpperCase(),
        calendar_date: fDate,
        day_type: fDayType,
        name: fName.trim(),
      });
      setModalOpen(false);
      await loadHolidays();
    } catch (err) {
      setSaveErr(err instanceof Error ? err.message : '保存节假日日历失败');
    } finally {
      setSaving(false);
    }
  };

  const handleSync = async (e: React.FormEvent) => {
    e.preventDefault();
    setSyncErr('');
    setSyncSuccessMsg('');
    const cc = syncCountry.trim().toUpperCase();
    if (!/^[A-Z]{2}$/.test(cc)) {
      setSyncErr('请输入 2 位国家/地区码（如 BR、US、MX、SG）');
      return;
    }
    const yr = Number(syncYear.trim());
    if (!Number.isInteger(yr) || yr < 2000 || yr > 2100) {
      setSyncErr('年份必须在 2000 ~ 2100 之间');
      return;
    }
    setSyncing(true);
    try {
      const res = await adminApi.syncFinanceHolidays({
        country_code: cc,
        year: yr,
        overwrite: syncOverwrite,
        include_regional: syncIncludeRegional,
      });
      setSyncOpen(false);
      setSyncSuccessMsg(
        `同步 ${cc} (${yr} 年) 完成：共获取 ${res.fetched_count ?? 0} 天，新增 ${res.inserted_count ?? 0} 条，更新 ${res.updated_count ?? 0} 条，跳过已有 ${res.skipped_count ?? 0} 条。`,
      );
      setCountryCode(cc);
      setStartDate(`${yr}-01-01`);
      setEndDate(`${yr}-12-31`);
      setDayType(0);
      setPage(1);
    } catch (err) {
      setSyncErr(err instanceof Error ? err.message : '拉取全年节假日失败');
    } finally {
      setSyncing(false);
    }
  };

  const handleDelete = async (row: HolidayInfo) => {
    setError('');
    try {
      await adminApi.deleteFinanceHoliday(row.id);
      await loadHolidays();
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除节假日记录失败');
    }
  };

  const filterCountryOptions = useMemo(() => {
    const map = new Map<string, string>();
    for (const c of POPULAR_COUNTRIES) {
      map.set(c.code, c.label);
    }
    for (const row of items) {
      const cc = row.country_code?.trim().toUpperCase();
      if (cc && !map.has(cc)) {
        map.set(cc, cc);
      }
    }
    const cur = countryCode.trim().toUpperCase();
    if (cur && !map.has(cur)) {
      map.set(cur, cur);
    }
    return Array.from(map.entries()).map(([code, label]) => ({ code, label }));
  }, [items, countryCode]);

  return (
    <div className="space-y-4">
      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
          <Select
            value={countryCode.trim().toUpperCase()}
            onChange={(e) => {
              setCountryCode(e.target.value);
              setPage(1);
            }}
          >
            <option value="">全部国家 / 地区</option>
            {filterCountryOptions.map((c) => (
              <option key={c.code} value={c.code}>
                {c.label}
              </option>
            ))}
          </Select>
          <Input
            type="date"
            value={startDate}
            onChange={(e) => {
              setStartDate(e.target.value);
              setPage(1);
            }}
          />
          <Input
            type="date"
            value={endDate}
            onChange={(e) => {
              setEndDate(e.target.value);
              setPage(1);
            }}
          />
          <Select
            value={dayType}
            onChange={(e) => {
              setDayType(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>全部日期类型</option>
            <option value={1}>1 - 法定休市</option>
            <option value={2}>2 - 调休工作日</option>
          </Select>
          <div className="lg:col-span-2 flex flex-wrap items-center justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setCountryCode('');
                setStartDate('');
                setEndDate('');
                setDayType(0);
                setSyncSuccessMsg('');
                setPage(1);
              }}
              title="重置筛选"
            >
              <RotateCcw className="h-3.5 w-3.5" />
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => void loadHolidays()}
              disabled={loading}
              title="刷新"
            >
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
            </Button>
            {canEdit && (
              <>
                <Button type="button" variant="secondary" size="sm" onClick={openSyncModal}>
                  <CloudDownload className="h-3.5 w-3.5" />
                  一键同步全年节假日
                </Button>
                <Button type="button" size="sm" onClick={openCreateModal}>
                  <Plus className="h-3.5 w-3.5" />
                  新增 / 覆盖日期
                </Button>
              </>
            )}
          </div>
        </div>
      </Card>

      {syncSuccessMsg && <Alert tone="green">{syncSuccessMsg}</Alert>}
      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                <th className="py-3 px-3.5 font-medium">日期</th>
                <th className="py-3 px-3.5 font-medium">适用国家 / 地区</th>
                <th className="py-3 px-3.5 font-medium">类型</th>
                <th className="py-3 px-3.5 font-medium">节假日 / 调休名称</th>
                <th className="py-3 px-3.5 font-medium">创建时间</th>
                <th className="py-3 px-3.5 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="py-12 text-center text-slate-400">
                    {loading
                      ? '加载中...'
                      : '暂无自定义节假日或调休工作日配置（可通过右上角「一键同步全年节假日」自动导入，或手动新增）'}
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const dt = HOLIDAY_DAY_TYPE_META[row.day_type];
                  return (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      <td className="py-3 px-3.5 font-mono font-semibold text-slate-900">
                        <span className="inline-flex items-center gap-1.5">
                          <Calendar className="h-3.5 w-3.5 text-slate-400" />
                          {row.calendar_date}
                        </span>
                      </td>
                      <td className="py-3 px-3.5">
                        <Badge tone="slate">
                          {row.country_code ? row.country_code : '通用国际日历'}
                        </Badge>
                      </td>
                      <td className="py-3 px-3.5">
                        <Badge tone={dt?.tone ?? 'slate'} dot>
                          {dt?.label ?? `类型${row.day_type}`}
                        </Badge>
                      </td>
                      <td className="py-3 px-3.5 text-slate-700">{row.name || '-'}</td>
                      <td className="py-3 px-3.5 font-mono text-slate-400">
                        {formatDateTime(row.created_at)}
                      </td>
                      <td className="py-3 px-3.5 text-right whitespace-nowrap">
                        {canEdit ? (
                          <div className="inline-flex items-center gap-1">
                            <Button
                              type="button"
                              size="sm"
                              variant="ghost"
                              onClick={() => openEditModal(row)}
                            >
                              <Pencil className="h-3.5 w-3.5" />
                              编辑
                            </Button>
                            <Button
                              type="button"
                              size="sm"
                              variant="ghost"
                              onClick={() => void handleDelete(row)}
                            >
                              <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                              删除
                            </Button>
                          </div>
                        ) : (
                          <span className="text-slate-400">-</span>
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
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="条日历规则"
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      </Card>

      {/* 手动新增 / 修改弹窗 */}
      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editingRow ? '修改节假日 / 调休配置' : '配置结算节假日 / 调休工作日'}
        subtitle="同国家码+日期重复写入将自动覆盖更新；T+N 结算顺延与返佣顺延将依据此日历判定工作日"
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setModalOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="holiday-upsert-form" disabled={saving}>
              {saving ? '保存中...' : '确认保存'}
            </Button>
          </>
        }
      >
        <form id="holiday-upsert-form" onSubmit={(e) => void handleSave(e)} className="space-y-3.5">
          {saveErr && <Alert tone="red">{saveErr}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>国家 / 地区码（留空=通用国际）</Label>
              <Input
                value={fCountry}
                disabled={editingRow !== null}
                onChange={(e) => setFCountry(e.target.value)}
                placeholder="BR / US / SG / CN"
                maxLength={2}
              />
            </div>
            <div>
              <Label required>日期</Label>
              <Input
                type="date"
                disabled={editingRow !== null}
                value={fDate}
                onChange={(e) => setFDate(e.target.value)}
              />
            </div>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label required>类型</Label>
              <Select value={fDayType} onChange={(e) => setFDayType(Number(e.target.value))}>
                <option value={1}>1 - 法定节假日 / 休市</option>
                <option value={2}>2 - 调休工作日（周末照常结算）</option>
              </Select>
            </div>
            <div>
              <Label>节假日名称</Label>
              <Input
                value={fName}
                onChange={(e) => setFName(e.target.value)}
                placeholder="如 圣诞节 / 国庆调休"
              />
            </div>
          </div>
        </form>
      </Modal>

      {/* 一键从 Nager.Date 同步全年节假日弹窗 */}
      <Modal
        open={syncOpen}
        onClose={() => setSyncOpen(false)}
        title="从 Nager.Date 一键同步全年节假日"
        subtitle="由后端请求 Nager.Date 公共节假日服务（支持配置切换内网私有化 Docker 地址），同步后仍可手动单条修改或增加调休"
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setSyncOpen(false)} disabled={syncing}>
              取消
            </Button>
            <Button type="submit" form="holiday-sync-form" disabled={syncing}>
              <CloudDownload className="h-3.5 w-3.5" />
              {syncing ? '正在拉取并入库...' : '立即同步全年'}
            </Button>
          </>
        }
      >
        <form id="holiday-sync-form" onSubmit={(e) => void handleSync(e)} className="space-y-4">
          {syncErr && <Alert tone="red">{syncErr}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label>常用国家/地区快捷选</Label>
              <Select
                value={POPULAR_COUNTRIES.some((c) => c.code === syncCountry.trim().toUpperCase()) ? syncCountry.trim().toUpperCase() : ''}
                onChange={(e) => {
                  if (e.target.value) setSyncCountry(e.target.value);
                }}
              >
                <option value="">-- 快捷选择 --</option>
                {POPULAR_COUNTRIES.map((c) => (
                  <option key={c.code} value={c.code}>
                    {c.label}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>国家/地区码 (ISO2)</Label>
              <Input
                value={syncCountry}
                maxLength={2}
                onChange={(e) => setSyncCountry(e.target.value.toUpperCase())}
                placeholder="如 BR / US / SG"
              />
            </div>
            <div>
              <Label required>目标年份</Label>
              <Input
                type="number"
                min={2000}
                max={2100}
                value={syncYear}
                onChange={(e) => setSyncYear(e.target.value)}
              />
            </div>
          </div>

          <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 space-y-2.5 text-xs text-slate-700">
            <label className="flex items-start gap-2 cursor-pointer">
              <input
                type="checkbox"
                checked={syncOverwrite}
                onChange={(e) => setSyncOverwrite(e.target.checked)}
                className="mt-0.5 rounded border-slate-300"
              />
              <span>
                <strong>覆盖已存在的同日记录</strong>
                <span className="block text-[11px] text-slate-500">
                  默认不勾选：自动跳过库中已有的日期，防止冲掉你手动改过的调休工作日或节假日备注。
                </span>
              </span>
            </label>

            <label className="flex items-start gap-2 cursor-pointer">
              <input
                type="checkbox"
                checked={syncIncludeRegional}
                onChange={(e) => setSyncIncludeRegional(e.target.checked)}
                className="mt-0.5 rounded border-slate-300"
              />
              <span>
                <strong>包含地方/州级假日 (global=false)</strong>
                <span className="block text-[11px] text-slate-500">
                  默认不勾选：仅导入全国性法定节假日，避免个别州假期导致整体 T+N 顺延。
                </span>
              </span>
            </label>
          </div>
        </form>
      </Modal>
    </div>
  );
}
