import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatDateTime } from '@trade/shared';
import { Edit3, FolderKanban, GitBranch, Plus, Power, Search } from 'lucide-react';
import { adminApi, type MerchantGroupInfo } from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Drawer,
  Input,
  Label,
  PaginationBar,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { GROUP_STATUS_META } from './constants';

export function MerchantGroupsDrawer({
  open,
  onClose,
  onChanged,
}: {
  open: boolean;
  onClose: () => void;
  onChanged: () => void;
}) {
  const navigate = useNavigate();
  const [items, setItems] = useState<MerchantGroupInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [keyword, setKeyword] = useState('');
  const [statusFilter, setStatusFilter] = useState<number>(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);

  // 编辑/新增表单状态
  const [formOpen, setFormOpen] = useState(false);
  const [editingGroup, setEditingGroup] = useState<MerchantGroupInfo | null>(null);
  const [groupCode, setGroupCode] = useState('');
  const [groupName, setGroupName] = useState('');
  const [groupStatus, setGroupStatus] = useState<number>(1);
  const [remark, setRemark] = useState('');
  const [saving, setSaving] = useState(false);
  const [togglingId, setTogglingId] = useState<number | null>(null);

  const loadGroups = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listMerchantGroups({
        page,
        page_size: pageSize,
        status: statusFilter,
        keyword: keyword.trim() || undefined,
      });
      const list = res.items ?? [];
      setItems(list);
      setTotal(res.total ?? list.length);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户分组失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, keyword, statusFilter]);

  useEffect(() => {
    if (!open) return;
    void loadGroups();
  }, [open, loadGroups]);

  const openCreateForm = () => {
    setEditingGroup(null);
    setGroupCode('');
    setGroupName('');
    setGroupStatus(1);
    setRemark('');
    setFormOpen(true);
    setError('');
  };

  const openEditForm = (g: MerchantGroupInfo) => {
    setEditingGroup(g);
    setGroupCode(g.group_code);
    setGroupName(g.group_name);
    setGroupStatus(g.status ?? 1);
    setRemark(g.remark ?? '');
    setFormOpen(true);
    setError('');
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!groupName.trim()) {
      setError('请填写分组名称');
      return;
    }
    if (!editingGroup && !groupCode.trim()) {
      setError('请填写分组编码');
      return;
    }

    setSaving(true);
    try {
      if (editingGroup) {
        await adminApi.updateMerchantGroup(editingGroup.id, {
          group_name: groupName.trim(),
          status: groupStatus,
          remark: remark.trim(),
        });
      } else {
        await adminApi.createMerchantGroup({
          group_code: groupCode.trim().toUpperCase(),
          group_name: groupName.trim(),
          status: groupStatus,
          remark: remark.trim() || undefined,
        });
      }
      setFormOpen(false);
      setEditingGroup(null);
      await loadGroups();
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存分组失败');
    } finally {
      setSaving(false);
    }
  };

  const handleToggleStatus = async (g: MerchantGroupInfo) => {
    const nextStatus = (g.status ?? 1) === 1 ? 2 : 1;
    setTogglingId(g.id);
    setError('');
    try {
      await adminApi.updateMerchantGroup(g.id, {
        group_name: g.group_name,
        status: nextStatus,
        remark: g.remark ?? '',
      });
      await loadGroups();
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换分组状态失败');
    } finally {
      setTogglingId(null);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      size="lg"
      title="商户分组管理"
      subtitle="按客群或风控等级归类商户，并供智能路由策略按组引用"
      badge={<Badge tone="indigo">{total} 个分组</Badge>}
      footer={
        <Button variant="secondary" size="sm" onClick={onClose}>
          关闭
        </Button>
      }
    >
      {error && <Alert tone="red">{error}</Alert>}

      {/* 工具栏 */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex flex-wrap items-center gap-2 flex-1 min-w-0">
          <div className="relative w-full sm:w-56">
            <Search className="h-3.5 w-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              placeholder="搜索分组编码或名称..."
              value={keyword}
              onChange={(e) => {
                setKeyword(e.target.value);
                setPage(1);
              }}
              className="pl-8 h-8 text-xs"
            />
          </div>
          <div className="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5">
            {[
              { value: 0, label: '全部' },
              { value: 1, label: '启用' },
              { value: 2, label: '禁用' },
            ].map((opt) => (
              <button
                key={opt.value}
                type="button"
                onClick={() => {
                  setStatusFilter(opt.value);
                  setPage(1);
                }}
                className={cn(
                  'px-2.5 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer',
                  statusFilter === opt.value
                    ? 'bg-white text-slate-900 shadow-2xs'
                    : 'text-slate-600 hover:text-slate-900',
                )}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        <Button size="sm" onClick={openCreateForm}>
          <Plus className="h-3.5 w-3.5" />
          新建分组
        </Button>
      </div>

      {/* 新增 / 编辑内联卡片 */}
      {formOpen && (
        <Card className="p-4 border-slate-300 bg-slate-50/70">
          <div className="flex items-center justify-between border-b border-slate-200 pb-2.5 mb-3">
            <span className="text-xs font-semibold text-slate-900">
              {editingGroup ? `编辑分组 · ${editingGroup.group_code}` : '新建商户分组'}
            </span>
            <Badge tone={editingGroup ? 'amber' : 'cyan'}>
              {editingGroup ? '编辑模式' : '新增模式'}
            </Badge>
          </div>
          <form onSubmit={handleSave} className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label required>分组编码</Label>
              <Input
                required
                disabled={Boolean(editingGroup)}
                placeholder="如 VIP_LATAM"
                value={groupCode}
                onChange={(e) => setGroupCode(e.target.value.toUpperCase())}
                className="font-mono uppercase h-8 text-xs"
              />
            </div>
            <div>
              <Label required>分组名称</Label>
              <Input
                required
                placeholder="如 拉美高净值商户"
                value={groupName}
                onChange={(e) => setGroupName(e.target.value)}
                className="h-8 text-xs"
              />
            </div>
            <div>
              <Label>状态</Label>
              <Select
                value={groupStatus}
                onChange={(e) => setGroupStatus(Number(e.target.value))}
                className="h-8 text-xs"
              >
                <option value={1}>启用</option>
                <option value={2}>禁用</option>
              </Select>
            </div>
            <div className="sm:col-span-3">
              <Label>备注</Label>
              <Textarea
                rows={2}
                placeholder="说明该分组适用客群或关联路由策略"
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                className="text-xs"
              />
            </div>
            <div className="sm:col-span-3 flex justify-end gap-2">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => {
                  setFormOpen(false);
                  setEditingGroup(null);
                }}
                disabled={saving}
              >
                取消
              </Button>
              <Button type="submit" size="sm" disabled={saving}>
                {saving ? '保存中...' : editingGroup ? '保存修改' : '创建分组'}
              </Button>
            </div>
          </form>
        </Card>
      )}

      {/* 分组列表 */}
      <div className="space-y-2.5">
        {loading ? (
          <Card className="p-8 text-center text-xs text-slate-500">加载分组列表中...</Card>
        ) : items.length === 0 ? (
          <Card className="p-8 text-center text-xs text-slate-500 flex flex-col items-center gap-2">
            <FolderKanban className="h-6 w-6 text-slate-300" />
            <span>暂无符合条件的商户分组</span>
          </Card>
        ) : (
          items.map((g) => {
            const st = g.status ?? 1;
            const stMeta = GROUP_STATUS_META[st] ?? { label: `状态 ${st}`, tone: 'slate' as const };
            return (
              <Card
                key={g.id}
                className="p-3.5 hover:border-slate-300 transition-colors flex flex-col sm:flex-row sm:items-center justify-between gap-3"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-xs font-semibold text-indigo-700 bg-indigo-50 px-2 py-0.5 rounded-md border border-indigo-100">
                      {g.group_code}
                    </span>
                    <span className="text-sm font-semibold text-slate-900 truncate">
                      {g.group_name}
                    </span>
                    <Badge tone={stMeta.tone} dot>
                      {stMeta.label}
                    </Badge>
                    <Badge tone="slate">{g.merchant_count ?? 0} 家商户</Badge>
                  </div>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-slate-500">
                    <span>{g.remark || '暂无备注'}</span>
                    {g.updated_at && (
                      <span className="font-mono text-slate-400">
                        更新：{formatDateTime(g.updated_at)}
                      </span>
                    )}
                  </div>
                </div>

                <div className="flex items-center gap-1.5 shrink-0">
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      onClose();
                      navigate(`/merchants/groups/routing?group_id=${g.id}`);
                    }}
                  >
                    <GitBranch className="h-3.5 w-3.5" />
                    路由配置
                  </Button>
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={() => openEditForm(g)}
                  >
                    <Edit3 className="h-3.5 w-3.5" />
                    编辑
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={togglingId === g.id}
                    onClick={() => void handleToggleStatus(g)}
                  >
                    <Power className="h-3.5 w-3.5" />
                    {st === 1 ? '禁用' : '启用'}
                  </Button>
                </div>
              </Card>
            );
          })
        )}
      </div>

      <PaginationBar
        total={total}
        page={page}
        pageSize={pageSize}
        loading={loading}
        unit="个分组"
        onPageChange={setPage}
        onPageSizeChange={(nextSize) => {
          setPageSize(nextSize);
          setPage(1);
        }}
        className="rounded-xl border border-slate-200"
      />
    </Drawer>
  );
}
