import { useCallback, useEffect, useRef, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  Calculator,
  Calendar,
  FileUp,
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
  Trash2,
} from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type HolidayInfo,
  type ImportHolidayItem,
  type SimulateBusinessDateResp,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  Input,
  Label,
  Modal,
  PaginationBar,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  FINANCE_PERMS,
  HOLIDAY_DAY_TYPE_META,
  hasAdminPermission,
} from './constants';

interface RawOfflineHolidayRecord {
  country_code?: unknown;
  countryCode?: unknown;
  calendar_date?: unknown;
  date?: unknown;
  day_type?: unknown;
  dayType?: unknown;
  name?: unknown;
  localName?: unknown;
  global?: unknown;
}

const SAMPLE_OFFLINE_JSON = `[
  { "calendar_date": "2026-01-01", "day_type": 1, "name": "New Year's Day" },
  { "calendar_date": "2026-12-25", "day_type": 1, "name": "Christmas Day" }
]`;

function parseOfflineHolidayJSON(
  rawText: string,
  defaultCountry: string,
  includeRegional: boolean,
): ImportHolidayItem[] {
  const parsed: unknown = JSON.parse(rawText);
  const rawList: unknown[] = Array.isArray(parsed)
    ? parsed
    : parsed && typeof parsed === 'object' && Array.isArray((parsed as { items?: unknown[] }).items)
      ? (parsed as { items: unknown[] }).items
      : [];

  if (rawList.length === 0) {
    throw new Error('JSON 必须是非空数组，或包含非空 items 数组');
  }

  const normalized: ImportHolidayItem[] = [];
  for (let i = 0; i < rawList.length; i += 1) {
    const rec = rawList[i] as RawOfflineHolidayRecord | null;
    if (!rec || typeof rec !== 'object') {
      continue;
    }
    // 兼容 Nager.Date 离线快照中的 global 字段：默认仅导入全国性假日
    if (!includeRegional && rec.global === false) {
      continue;
    }
    const rawDate = typeof rec.calendar_date === 'string'
      ? rec.calendar_date
      : typeof rec.date === 'string'
        ? rec.date
        : '';
    const calendarDate = rawDate.trim();
    if (!/^\d{4}-\d{2}-\d{2}$/.test(calendarDate)) {
      throw new Error(`第 ${i + 1} 条记录日期格式无效（需 YYYY-MM-DD）：${calendarDate || '(空)'}`);
    }
    const rawCC = typeof rec.country_code === 'string'
      ? rec.country_code
      : typeof rec.countryCode === 'string'
        ? rec.countryCode
        : defaultCountry;
    const rawType = rec.day_type ?? rec.dayType ?? 1;
    const dayType = Number(rawType);
    if (dayType !== 1 && dayType !== 2) {
      throw new Error(`第 ${i + 1} 条记录 day_type 必须为 1（休市）或 2（调休工作日）`);
    }
    const rawName = typeof rec.name === 'string' && rec.name.trim()
      ? rec.name.trim()
      : typeof rec.localName === 'string'
        ? rec.localName.trim()
        : '';
    normalized.push({
      country_code: rawCC.trim().toUpperCase(),
      calendar_date: calendarDate,
      day_type: dayType,
      name: rawName,
    });
  }

  if (normalized.length === 0) {
    throw new Error('过滤后没有可导入的节假日记录（如全为地方假日，请勾选「包含地方/州级假日」）');
  }
  return normalized;
}

export function HolidayCalendarPanel({ profile }: { profile: AdminProfile | null }) {
  const canEdit = hasAdminPermission(profile, FINANCE_PERMS.POLICY_EDIT);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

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
  const [importSuccessMsg, setImportSuccessMsg] = useState('');

  // 手动新增/编辑弹窗
  const [modalOpen, setModalOpen] = useState(false);
  const [editingRow, setEditingRow] = useState<HolidayInfo | null>(null);
  const [fCountry, setFCountry] = useState('');
  const [fDate, setFDate] = useState('');
  const [fDayType, setFDayType] = useState(1);
  const [fName, setFName] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveErr, setSaveErr] = useState('');

  // 离线 JSON 年度导入弹窗（零公网出站）
  const [importOpen, setImportOpen] = useState(false);
  const [importCountry, setImportCountry] = useState('BR');
  const [importYear, setImportYear] = useState(() => String(new Date().getUTCFullYear()));
  const [importOverwrite, setImportOverwrite] = useState(false);
  const [importIncludeRegional, setImportIncludeRegional] = useState(false);
  const [importJsonText, setImportJsonText] = useState('');
  const [importFileName, setImportFileName] = useState('');
  const [importing, setImporting] = useState(false);
  const [importErr, setImportErr] = useState('');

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

  const openImportModal = () => {
    const cleanFilter = countryCode.trim().toUpperCase();
    setImportCountry(cleanFilter.length === 2 ? cleanFilter : 'BR');
    setImportYear(String(new Date().getUTCFullYear()));
    setImportOverwrite(false);
    setImportIncludeRegional(false);
    setImportJsonText('');
    setImportFileName('');
    setImportErr('');
    setImportOpen(true);
  };

  const handleJsonFilePick = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setImportErr('');
    try {
      const text = await file.text();
      setImportFileName(file.name);
      setImportJsonText(text);
    } catch {
      setImportErr('读取本地 JSON 文件失败，请检查文件编码');
    } finally {
      e.target.value = '';
    }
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

  const handleImport = async (e: React.FormEvent) => {
    e.preventDefault();
    setImportErr('');
    setImportSuccessMsg('');

    const cc = importCountry.trim().toUpperCase();
    if (cc && !/^[A-Z]{2}$/.test(cc)) {
      setImportErr('国家/地区码必须留空（通用国际）或为 2 位 ISO 码（如 BR、US、MX、SG）');
      return;
    }
    const yearTrimmed = importYear.trim();
    let yr: number | undefined;
    if (yearTrimmed) {
      const parsedYr = Number(yearTrimmed);
      if (!Number.isInteger(parsedYr) || parsedYr < 2000 || parsedYr > 2100) {
        setImportErr('校验年份留空，或在 2000 ~ 2100 之间');
        return;
      }
      yr = parsedYr;
    }
    if (!importJsonText.trim()) {
      setImportErr('请上传本地年度节假日 JSON 文件或粘贴 JSON 内容');
      return;
    }

    let parsedItems: ImportHolidayItem[];
    try {
      parsedItems = parseOfflineHolidayJSON(importJsonText, cc, importIncludeRegional);
    } catch (err) {
      setImportErr(err instanceof Error ? err.message : '解析离线 JSON 失败');
      return;
    }

    setImporting(true);
    try {
      const res = await adminApi.importFinanceHolidays({
        country_code: cc,
        year: yr,
        overwrite: importOverwrite,
        items: parsedItems,
      });
      setImportOpen(false);
      const label = cc || '通用国际';
      const yearLabel = yr ? ` (${yr} 年)` : '';
      setImportSuccessMsg(
        `离线导入 ${label}${yearLabel} 完成：共解析 ${res.total_count ?? parsedItems.length} 条，新增 ${res.inserted_count ?? 0} 条，更新 ${res.updated_count ?? 0} 条，跳过已有 ${res.skipped_count ?? 0} 条。`,
      );
      if (cc) {
        setCountryCode(cc);
      }
      if (yr) {
        setStartDate(`${yr}-01-01`);
        setEndDate(`${yr}-12-31`);
      }
      setDayType(0);
      setPage(1);
    } catch (err) {
      setImportErr(err instanceof Error ? err.message : '导入年度离线 JSON 失败');
    } finally {
      setImporting(false);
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

  // T+N 工作日结算日试算器
  const [simCountry, setSimCountry] = useState('BR');
  const [simBaseDate, setSimBaseDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [simDays, setSimDays] = useState('2');
  const [simLoading, setSimLoading] = useState(false);
  const [simResult, setSimResult] = useState<SimulateBusinessDateResp | null>(null);

  const handleSimulate = async () => {
    const n = Number(simDays);
    if (!Number.isInteger(n) || n < 0 || n > 90) {
      setError('T+N 工作日数须为 0 ~ 90 的整数');
      return;
    }
    setSimLoading(true);
    setError('');
    try {
      const res = await adminApi.simulateFinanceBusinessDate({
        country_code: simCountry.trim().toUpperCase() || undefined,
        base_date: simBaseDate || undefined,
        days: n,
      });
      setSimResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'T+N 工作日试算失败');
    } finally {
      setSimLoading(false);
    }
  };

  return (
    <div className="space-y-4">
      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
          <CountrySelect
            value={countryCode}
            emptyLabel="全部国家 / 地区"
            extraCodes={items.map((r) => r.country_code)}
            onChange={(v) => {
              setCountryCode(v);
              setPage(1);
            }}
          />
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
                setImportSuccessMsg('');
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
                <Button type="button" variant="secondary" size="sm" onClick={openImportModal}>
                  <FileUp className="h-3.5 w-3.5" />
                  导入年度离线 JSON（零公网出站）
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

      {importSuccessMsg && <Alert tone="green">{importSuccessMsg}</Alert>}
      {error && <Alert tone="red">{error}</Alert>}

      {/* T+N 工作日结算日交互试算器 */}
      <Card className="p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="inline-flex items-center gap-2 text-xs font-semibold text-apple-ink">
            <Calculator className="h-4 w-4 text-apple-primary" />
            T+N 工作日结算日试算器
          </div>
          <span className="text-xs text-apple-ink-muted-48">
            按当前已导入的法定节假日与调休工作日实时推演实际释放日
          </span>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 items-end">
          <div>
            <Label htmlFor="sim-country" className="mb-1">
              国家 / 地区日历
            </Label>
            <CountrySelect
              value={simCountry}
              emptyLabel="通用国际日历"
              extraCodes={items.map((r) => r.country_code)}
              onChange={(v) => setSimCountry(v)}
            />
          </div>
          <div>
            <Label htmlFor="sim-base-date" className="mb-1">
              交易基准日 (UTC)
            </Label>
            <Input
              id="sim-base-date"
              type="date"
              value={simBaseDate}
              onChange={(e) => setSimBaseDate(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="sim-days" className="mb-1">
              结算周期 T+N (工作日)
            </Label>
            <Input
              id="sim-days"
              type="number"
              min={0}
              max={90}
              value={simDays}
              onChange={(e) => setSimDays(e.target.value)}
            />
          </div>
          <div>
            <Button
              type="button"
              size="sm"
              className="w-full"
              disabled={simLoading}
              onClick={() => void handleSimulate()}
            >
              <Calculator className="h-3.5 w-3.5" />
              {simLoading ? '试算中…' : '立即试算'}
            </Button>
          </div>
        </div>
        {simResult && (
          <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3 space-y-2 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="font-mono text-apple-ink">
                基准日 <strong>{simResult.base_date}</strong> + T+{simResult.days} 工作日 → 预计结算日{' '}
                <strong className="text-apple-primary">{simResult.settle_date}</strong>
              </div>
              <Badge tone="indigo">顺延跳过 {simResult.skipped_days ?? 0} 天</Badge>
            </div>
            {(simResult.steps?.length ?? 0) > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {(simResult.steps ?? []).map((st) => (
                  <Badge key={st.date} tone={st.is_workday ? 'green' : 'amber'}>
                    {st.date} · {st.reason}
                  </Badge>
                ))}
              </div>
            )}
          </div>
        )}
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-apple-hairline bg-apple-canvas-parchment text-apple-ink-muted-48">
                <th className="py-3 px-3.5 font-semibold">日期</th>
                <th className="py-3 px-3.5 font-semibold">适用国家 / 地区</th>
                <th className="py-3 px-3.5 font-semibold">类型</th>
                <th className="py-3 px-3.5 font-semibold">节假日 / 调休名称</th>
                <th className="py-3 px-3.5 font-semibold">创建时间</th>
                <th className="py-3 px-3.5 font-semibold text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="py-12 text-center text-apple-ink-muted-48">
                    {loading
                      ? '加载中...'
                      : '暂无自定义节假日或调休工作日配置（可通过右上角「导入年度离线 JSON（零公网出站）」批量导入，或手动新增）'}
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const dt = HOLIDAY_DAY_TYPE_META[row.day_type];
                  return (
                    <tr key={row.id} className="hover:bg-apple-canvas-parchment/60">
                      <td className="py-3 px-3.5 font-mono font-semibold text-apple-ink">
                        <span className="inline-flex items-center gap-1.5">
                          <Calendar className="h-3.5 w-3.5 text-apple-ink-muted-48" />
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
                      <td className="py-3 px-3.5 text-apple-ink-muted-80">{row.name || '-'}</td>
                      <td className="py-3 px-3.5 font-mono text-apple-ink-muted-48">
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
                          <span className="text-apple-ink-muted-48">-</span>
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
              <CountrySelect
                value={fCountry}
                disabled={editingRow !== null}
                emptyLabel="通用国际日历"
                onChange={setFCountry}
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

      {/* 导入年度离线 JSON 弹窗（零公网出站） */}
      <Modal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title="导入年度离线 JSON（零公网出站）"
        subtitle="符合 PCI DSS 账务隔离红线，后端不访问公网接口。支持上传或粘贴标准节假日 JSON 数组，兼容 Nager.Date 离线导出格式。"
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setImportOpen(false)} disabled={importing}>
              取消
            </Button>
            <Button type="submit" form="holiday-import-form" disabled={importing}>
              <FileUp className="h-3.5 w-3.5" />
              {importing ? '正在校验并入库...' : '确认离线导入'}
            </Button>
          </>
        }
      >
        <form id="holiday-import-form" onSubmit={(e) => void handleImport(e)} className="space-y-4">
          {importErr && <Alert tone="red">{importErr}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>默认国家 / 地区 (ISO2)</Label>
              <CountrySelect
                value={importCountry}
                emptyLabel="通用国际日历"
                onChange={setImportCountry}
              />
            </div>
            <div>
              <Label>校验目标年份（可选）</Label>
              <Input
                type="number"
                min={2000}
                max={2100}
                value={importYear}
                onChange={(e) => setImportYear(e.target.value)}
                placeholder="留空则不限制年份"
              />
            </div>
          </div>

          <div className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <Label required>节假日 JSON 内容</Label>
              <div className="flex items-center gap-2">
                <input
                  ref={fileInputRef}
                  type="file"
                  accept="application/json,.json"
                  className="hidden"
                  onChange={(e) => void handleJsonFilePick(e)}
                />
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => fileInputRef.current?.click()}
                >
                  <FileUp className="h-3.5 w-3.5" />
                  选择本地 .json 文件
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setImportJsonText(SAMPLE_OFFLINE_JSON);
                    setImportFileName('');
                    setImportErr('');
                  }}
                >
                  填充示例
                </Button>
              </div>
            </div>
            {importFileName && (
              <p className="text-xs text-apple-ink-muted-48">
                已载入文件：<span className="font-mono text-apple-ink">{importFileName}</span>
              </p>
            )}
            <Textarea
              rows={7}
              value={importJsonText}
              onChange={(e) => setImportJsonText(e.target.value)}
              placeholder={SAMPLE_OFFLINE_JSON}
              className="font-mono text-xs"
            />
          </div>

          <div className="rounded-apple-md border border-apple-hairline bg-apple-canvas-parchment p-3.5 space-y-2.5 text-xs text-apple-ink-muted-80">
            <label className="flex items-start gap-2 cursor-pointer">
              <input
                type="checkbox"
                checked={importOverwrite}
                onChange={(e) => setImportOverwrite(e.target.checked)}
                className="mt-0.5 rounded border-apple-hairline"
              />
              <span>
                <strong className="font-semibold text-apple-ink">覆盖已存在的同日记录</strong>
                <span className="block text-xs text-apple-ink-muted-48">
                  默认不勾选：自动跳过库中已有的日期，防止冲掉已手工调整的调休工作日或备注。
                </span>
              </span>
            </label>

            <label className="flex items-start gap-2 cursor-pointer">
              <input
                type="checkbox"
                checked={importIncludeRegional}
                onChange={(e) => setImportIncludeRegional(e.target.checked)}
                className="mt-0.5 rounded border-apple-hairline"
              />
              <span>
                <strong className="font-semibold text-apple-ink">包含地方 / 州级假日 (global=false)</strong>
                <span className="block text-xs text-apple-ink-muted-48">
                  导入 Nager.Date 离线快照时默认仅导入全国性假日，避免个别州假期影响整体 T+N 顺延。
                </span>
              </span>
            </label>
          </div>
        </form>
      </Modal>
    </div>
  );
}
