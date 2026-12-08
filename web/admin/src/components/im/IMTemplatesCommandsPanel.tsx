import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Edit3, FileCode2, Plus, RefreshCw, Terminal } from 'lucide-react';
import { adminApi, type IMCommandLogInfo, type IMGroupInfo, type IMTemplateInfo } from '@/lib/api';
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
  Textarea,
  useClientPagination,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { IM_CMD_STATUS_META, IM_COMMON_SCENES, IM_PLATFORM_META } from './constants';

interface TemplateFormState {
  scene_code: string;
  im_platform: number;
  locale: string;
  title_tpl: string;
  body_tpl: string;
  status: number;
}

const EMPTY_TEMPLATE: TemplateFormState = {
  scene_code: 'MERCHANT_BROADCAST',
  im_platform: 0,
  locale: 'zh-CN',
  title_tpl: '',
  body_tpl: '',
  status: 1,
};

export function IMTemplatesCommandsPanel({ groups }: { groups: IMGroupInfo[] }) {
  // 消息模板状态
  const [templates, setTemplates] = useState<IMTemplateInfo[]>([]);
  const [tplLoading, setTplLoading] = useState(true);
  const [tplError, setTplError] = useState('');
  const [tplModalOpen, setTplModalOpen] = useState(false);
  const [tplEditing, setTplEditing] = useState(false);
  const [tplForm, setTplForm] = useState<TemplateFormState>(EMPTY_TEMPLATE);
  const [tplSaving, setTplSaving] = useState(false);
  const [tplFormError, setTplFormError] = useState('');
  const tplPagination = useClientPagination(templates, 10);

  // 双向指令日志状态
  const [cmdGroupId, setCmdGroupId] = useState(0);
  const [cmdType, setCmdType] = useState('');
  const [cmdPage, setCmdPage] = useState(1);
  const [cmdPageSize, setCmdPageSize] = useState(20);
  const [commands, setCommands] = useState<IMCommandLogInfo[]>([]);
  const [cmdTotal, setCmdTotal] = useState(0);
  const [cmdLoading, setCmdLoading] = useState(true);
  const [cmdError, setCmdError] = useState('');

  const loadTemplates = useCallback(async () => {
    setTplLoading(true);
    setTplError('');
    try {
      const res = await adminApi.listIMTemplates();
      setTemplates(res.items ?? []);
    } catch (err) {
      setTplError(err instanceof Error ? err.message : '加载消息模板失败');
    } finally {
      setTplLoading(false);
    }
  }, []);

  const loadCommands = useCallback(async () => {
    setCmdLoading(true);
    setCmdError('');
    try {
      const res = await adminApi.listIMCommandLogs({
        page: cmdPage,
        page_size: cmdPageSize,
        group_id: cmdGroupId || undefined,
        command_type: cmdType || undefined,
      });
      setCommands(res.items ?? []);
      setCmdTotal(res.total ?? 0);
    } catch (err) {
      setCmdError(err instanceof Error ? err.message : '加载双向指令审计失败');
    } finally {
      setCmdLoading(false);
    }
  }, [cmdPage, cmdPageSize, cmdGroupId, cmdType]);

  useEffect(() => {
    void loadTemplates();
  }, [loadTemplates]);

  useEffect(() => {
    void loadCommands();
  }, [loadCommands]);

  const openCreateTpl = () => {
    setTplEditing(false);
    setTplForm(EMPTY_TEMPLATE);
    setTplFormError('');
    setTplModalOpen(true);
  };

  const openEditTpl = (tpl: IMTemplateInfo) => {
    setTplEditing(true);
    setTplForm({
      scene_code: tpl.scene_code,
      im_platform: tpl.im_platform,
      locale: tpl.locale,
      title_tpl: tpl.title_tpl,
      body_tpl: tpl.body_tpl,
      status: tpl.status,
    });
    setTplFormError('');
    setTplModalOpen(true);
  };

  const handleSaveTemplate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!tplForm.scene_code.trim() || !tplForm.title_tpl.trim() || !tplForm.body_tpl.trim()) {
      setTplFormError('请填写场景编码、标题模板与正文模板');
      return;
    }
    setTplSaving(true);
    setTplFormError('');
    try {
      await adminApi.upsertIMTemplate({
        scene_code: tplForm.scene_code.trim().toUpperCase(),
        im_platform: tplForm.im_platform,
        locale: tplForm.locale.trim() || 'zh-CN',
        title_tpl: tplForm.title_tpl.trim(),
        body_tpl: tplForm.body_tpl.trim(),
        status: tplForm.status,
      });
      setTplModalOpen(false);
      await loadTemplates();
    } catch (err) {
      setTplFormError(err instanceof Error ? err.message : '保存模板失败');
    } finally {
      setTplSaving(false);
    }
  };

  return (
    <div className="space-y-6">
      {/* 多语言消息模板配置 */}
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <FileCode2 className="h-4 w-4 text-slate-600" />
            <h2 className="text-sm font-semibold text-slate-900">多语言告警与交互卡片模板</h2>
          </div>
          <div className="flex items-center gap-2">
            <Button type="button" size="sm" variant="secondary" onClick={() => void loadTemplates()} disabled={tplLoading}>
              <RefreshCw className={cn('h-3.5 w-3.5', tplLoading && 'animate-spin')} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={openCreateTpl}>
              <Plus className="h-3.5 w-3.5" />
              新增 / 覆盖模板
            </Button>
          </div>
        </div>

        {tplError && <Alert tone="red">{tplError}</Alert>}

        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-500">
                  <th className="py-3 px-4 font-medium">场景编码</th>
                  <th className="py-3 px-4 font-medium">平台 / 语言</th>
                  <th className="py-3 px-4 font-medium">标题模板</th>
                  <th className="py-3 px-4 font-medium">正文模板</th>
                  <th className="py-3 px-4 font-medium">版本 / 状态</th>
                  <th className="py-3 px-4 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {tplLoading && templates.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-8 text-center text-slate-400">
                      正在加载模板配置...
                    </td>
                  </tr>
                ) : tplPagination.pageItems.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-8 text-center text-slate-400">
                      暂无消息模板配置。
                    </td>
                  </tr>
                ) : (
                  tplPagination.pageItems.map((tpl) => {
                    const platMeta = IM_PLATFORM_META[tpl.im_platform] ?? { label: `平台 ${tpl.im_platform}`, tone: 'slate' as const };
                    return (
                      <tr key={tpl.id} className="hover:bg-slate-50/70 align-top">
                        <td className="py-3 px-4 font-mono font-medium text-slate-900">{tpl.scene_code}</td>
                        <td className="py-3 px-4">
                          <div className="flex items-center gap-1.5">
                            <Badge tone={platMeta.tone}>{platMeta.label}</Badge>
                            <Badge tone="slate">{tpl.locale}</Badge>
                          </div>
                        </td>
                        <td className="py-3 px-4 max-w-[200px] text-slate-800">{tpl.title_tpl}</td>
                        <td className="py-3 px-4 max-w-[300px] font-mono text-[11px] text-slate-600 break-all">
                          {tpl.body_tpl}
                        </td>
                        <td className="py-3 px-4 whitespace-nowrap">
                          <div className="flex items-center gap-1.5">
                            <Badge tone="indigo">v{tpl.version}</Badge>
                            <Badge tone={tpl.status === 1 ? 'green' : 'slate'} dot>
                              {tpl.status === 1 ? '启用' : '停用'}
                            </Badge>
                          </div>
                        </td>
                        <td className="py-3 px-4 text-right">
                          <Button type="button" size="sm" variant="ghost" onClick={() => openEditTpl(tpl)}>
                            <Edit3 className="h-3.5 w-3.5" />
                            编辑
                          </Button>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>

          <PaginationBar
            total={tplPagination.total}
            page={tplPagination.page}
            pageSize={tplPagination.pageSize}
            loading={tplLoading}
            unit="个模板"
            onPageChange={tplPagination.setPage}
            onPageSizeChange={tplPagination.setPageSize}
          />
        </Card>
      </div>

      {/* 双向群指令审计日志 */}
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Terminal className="h-4 w-4 text-slate-600" />
            <h2 className="text-sm font-semibold text-slate-900">群内双向指令与审批回调审计</h2>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Select
              className="w-44"
              value={cmdGroupId}
              onChange={(e) => {
                setCmdGroupId(Number(e.target.value));
                setCmdPage(1);
              }}
            >
              <option value={0}>全部群组</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.group_name}
                </option>
              ))}
            </Select>
            <Select
              className="w-44"
              value={cmdType}
              onChange={(e) => {
                setCmdType(e.target.value);
                setCmdPage(1);
              }}
            >
              <option value="">全部指令类型</option>
              <option value="BALANCE_QUERY">BALANCE_QUERY (查余额)</option>
              <option value="ORDER_QUERY">ORDER_QUERY (查单)</option>
              <option value="PAYOUT_APPROVE">PAYOUT_APPROVE (代付放行)</option>
              <option value="PAYOUT_REJECT">PAYOUT_REJECT (代付拒绝)</option>
            </Select>
            <Button type="button" size="sm" variant="secondary" onClick={() => void loadCommands()} disabled={cmdLoading}>
              <RefreshCw className={cn('h-3.5 w-3.5', cmdLoading && 'animate-spin')} />
              刷新
            </Button>
          </div>
        </div>

        {cmdError && <Alert tone="red">{cmdError}</Alert>}

        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-500">
                  <th className="py-3 px-4 font-medium">指令单号</th>
                  <th className="py-3 px-4 font-medium">指令类型 / 发送人</th>
                  <th className="py-3 px-4 font-medium">关联商户 / 单号</th>
                  <th className="py-3 px-4 font-medium">执行结果</th>
                  <th className="py-3 px-4 font-medium">回复摘要</th>
                  <th className="py-3 px-4 font-medium">接收时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {cmdLoading && commands.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-8 text-center text-slate-400">
                      正在加载群指令审计日志...
                    </td>
                  </tr>
                ) : commands.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-8 text-center text-slate-400">
                      暂无群内双向指令记录。
                    </td>
                  </tr>
                ) : (
                  commands.map((c) => {
                    const stMeta = IM_CMD_STATUS_META[c.exec_status] ?? { label: `状态 ${c.exec_status}`, tone: 'slate' as const };
                    return (
                      <tr key={c.id} className="hover:bg-slate-50/70">
                        <td className="py-3 px-4 font-mono text-slate-800">{c.cmd_no}</td>
                        <td className="py-3 px-4">
                          <Badge tone="indigo">{c.command_type}</Badge>
                          <div className="text-[11px] text-slate-500 mt-0.5">{c.sender_username || '-'}</div>
                        </td>
                        <td className="py-3 px-4 font-mono text-[11px] text-slate-600">
                          {c.merchant_id ? `商户 #${c.merchant_id}` : '-'}
                          {c.biz_ref_no ? ` · ${c.biz_ref_no}` : ''}
                        </td>
                        <td className="py-3 px-4">
                          <Badge tone={stMeta.tone} dot>
                            {stMeta.label}
                          </Badge>
                        </td>
                        <td className="py-3 px-4 max-w-[260px] text-slate-700">{c.reply_summary || '-'}</td>
                        <td className="py-3 px-4 text-[11px] text-slate-500 whitespace-nowrap">
                          {formatDateTime(c.created_at)}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>

          <PaginationBar
            total={cmdTotal}
            page={cmdPage}
            pageSize={cmdPageSize}
            loading={cmdLoading}
            unit="条指令记录"
            onPageChange={setCmdPage}
            onPageSizeChange={(nextSize) => {
              setCmdPageSize(nextSize);
              setCmdPage(1);
            }}
          />
        </Card>
      </div>

      {/* 模板维护弹窗 */}
      <Modal
        open={tplModalOpen}
        onClose={() => !tplSaving && setTplModalOpen(false)}
        title={tplEditing ? `编辑模板 · ${tplForm.scene_code}` : '新增 IM 消息模板'}
        subtitle="支持 Go text/template 变量占位符（如 {{.MerchantNo}}、{{.OrderNo}}、{{.Amount}}）"
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" disabled={tplSaving} onClick={() => setTplModalOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="im-tpl-form" disabled={tplSaving}>
              {tplSaving ? '保存中...' : '保存模板'}
            </Button>
          </>
        }
      >
        <form id="im-tpl-form" onSubmit={handleSaveTemplate} className="space-y-3.5">
          {tplFormError && <Alert tone="red">{tplFormError}</Alert>}

          <div>
            <Label required>通知场景编码</Label>
            <Input
              value={tplForm.scene_code}
              disabled={tplEditing}
              placeholder="如 ALERT_CREATE_FAIL"
              onChange={(e) => setTplForm((prev) => ({ ...prev, scene_code: e.target.value }))}
            />
            {!tplEditing && (
              <div className="flex flex-wrap gap-1 mt-1.5">
                {IM_COMMON_SCENES.map((sc) => (
                  <button
                    key={sc.code}
                    type="button"
                    onClick={() => setTplForm((prev) => ({ ...prev, scene_code: sc.code }))}
                    className="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[11px] text-slate-600 hover:bg-slate-100 cursor-pointer"
                  >
                    {sc.code}
                  </button>
                ))}
              </div>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label>适用平台</Label>
              <Select
                disabled={tplEditing}
                value={tplForm.im_platform}
                onChange={(e) => setTplForm((prev) => ({ ...prev, im_platform: Number(e.target.value) }))}
              >
                <option value={0}>通用文本 (0)</option>
                <option value={1}>Telegram (1)</option>
                <option value={2}>飞书 / Lark (2)</option>
                <option value={3}>Slack (3)</option>
              </Select>
            </div>
            <div>
              <Label>语言 (Locale)</Label>
              <Select
                disabled={tplEditing}
                value={tplForm.locale}
                onChange={(e) => setTplForm((prev) => ({ ...prev, locale: e.target.value }))}
              >
                <option value="zh-CN">zh-CN</option>
                <option value="en-US">en-US</option>
              </Select>
            </div>
            <div>
              <Label>状态</Label>
              <Select
                value={tplForm.status}
                onChange={(e) => setTplForm((prev) => ({ ...prev, status: Number(e.target.value) }))}
              >
                <option value={1}>启用</option>
                <option value={2}>停用</option>
              </Select>
            </div>
          </div>

          <div>
            <Label required>标题模板</Label>
            <Input
              value={tplForm.title_tpl}
              placeholder="如 [警告] 通道预警 - {{.ChannelCode}}"
              onChange={(e) => setTplForm((prev) => ({ ...prev, title_tpl: e.target.value }))}
            />
          </div>

          <div>
            <Label required>正文模板</Label>
            <Textarea
              rows={4}
              value={tplForm.body_tpl}
              placeholder="如 商户:{{.MerchantNo}} | 订单:{{.OrderNo}} | 金额:{{.Amount}} {{.Currency}}"
              onChange={(e) => setTplForm((prev) => ({ ...prev, body_tpl: e.target.value }))}
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
