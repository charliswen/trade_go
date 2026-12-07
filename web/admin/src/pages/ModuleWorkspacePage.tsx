import { Link, useLocation } from 'react-router-dom';
import { ArrowRight, Layers, Shield } from 'lucide-react';
import { findNavItemByPath } from '@/config/navigation';
import { Badge, Button, Card, PageHeader } from '@/components/ui';

export function ModuleWorkspacePage() {
  const { pathname } = useLocation();
  const matched = findNavItemByPath(pathname);
  const moduleMeta = matched?.item.moduleMeta;

  if (!matched || !moduleMeta) {
    return null;
  }

  const { group, item } = matched;
  const { domainCode, subtitle, capabilities, quickLinks } = moduleMeta;
  const Icon = item.icon;
  const hasEndpoints = capabilities.some((c) => (c.endpoints?.length ?? 0) > 0);

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone="cyan" dot>
              {group.label} · {domainCode}
            </Badge>
            <Badge tone={hasEndpoints ? 'green' : 'slate'}>
              {hasEndpoints ? '后端 API 已规划就绪 · 前端工作台待接入' : '业务模块已划分 · 前后端联调预留'}
            </Badge>
          </div>
        }
        title={
          <span className="inline-flex items-center gap-2.5">
            <span className="h-8 w-8 rounded-lg border border-slate-200 bg-white text-slate-800 flex items-center justify-center shrink-0">
              <Icon className="h-4 w-4" />
            </span>
            <span>{item.label}</span>
          </span>
        }
        subtitle={subtitle}
        actions={
          <Link to="/channels">
            <Button variant="secondary" size="sm">
              <Layers className="h-3.5 w-3.5" />
              前往通道管理
            </Button>
          </Link>
        }
      />

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {capabilities.map((cap) => (
          <Card key={cap.title} className="p-5 flex flex-col justify-between gap-4">
            <div className="space-y-2">
              <div className="flex items-start justify-between gap-2">
                <h2 className="text-sm font-semibold text-slate-900">{cap.title}</h2>
                {cap.endpoints && cap.endpoints.length > 0 && (
                  <Badge tone="green">API Ready</Badge>
                )}
              </div>
              <p className="text-xs text-slate-600 leading-relaxed">{cap.desc}</p>
            </div>

            <div className="space-y-2 pt-3 border-t border-slate-100">
              {cap.permCode && (
                <div className="flex items-center gap-1.5 text-[11px] font-mono text-slate-500">
                  <Shield className="h-3 w-3 text-slate-400 shrink-0" />
                  <span>{cap.permCode}</span>
                </div>
              )}

              {cap.endpoints && cap.endpoints.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {cap.endpoints.map((ep) => (
                    <code
                      key={ep}
                      className="rounded border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-mono text-slate-700"
                    >
                      {ep}
                    </code>
                  ))}
                </div>
              )}
            </div>
          </Card>
        ))}
      </div>

      {quickLinks && quickLinks.length > 0 && (
        <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
          <span className="text-xs font-medium text-slate-500">相关业务模块快捷跳转</span>
          <div className="flex flex-wrap items-center gap-2">
            {quickLinks.map((q) => (
              <Link
                key={q.to}
                to={q.to}
                className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 hover:text-slate-900 transition-colors"
              >
                <span>{q.label}</span>
                <ArrowRight className="h-3.5 w-3.5 text-slate-400" />
              </Link>
            ))}
          </div>
        </Card>
      )}
    </div>
  );
}
