import { useEffect, useState } from 'react';
import { NavLink, Outlet } from 'react-router-dom';
import { Building2, LayoutDashboard, Layers, ShieldCheck, SlidersHorizontal } from 'lucide-react';
import { adminApi, type AdminProfile } from '@/lib/api';
import { cn } from '@/lib/cn';

const navItems = [
  { to: '/', label: '概览', icon: LayoutDashboard, end: true },
  { to: '/channels', label: '通道与商户', icon: Layers },
  { to: '/channels/setup', label: '一页式通道配置', icon: SlidersHorizontal },
  { to: '/merchants', label: '下游商户', icon: Building2 },
];

export function Layout() {
  const [me, setMe] = useState<AdminProfile | null>(null);
  const [apiOnline, setApiOnline] = useState<boolean | null>(null);

  useEffect(() => {
    adminApi
      .getMe()
      .then((res) => {
        setMe(res);
        setApiOnline(true);
      })
      .catch(() => setApiOnline(false));
  }, []);

  return (
    <div className="min-h-screen flex bg-slate-50">
      <aside className="w-60 shrink-0 border-r border-slate-200/80 bg-white flex flex-col">
        <div className="h-14 px-5 flex items-center gap-2.5 border-b border-slate-100">
          <div className="h-7 w-7 rounded-lg bg-indigo-600 text-white flex items-center justify-center font-semibold text-sm">
            T
          </div>
          <div>
            <div className="text-sm font-semibold tracking-tight text-slate-900">TradeGo Admin</div>
            <div className="text-[11px] text-slate-400 leading-none mt-0.5">Acquiring Ops</div>
          </div>
        </div>

        <nav className="flex-1 px-3 py-4 space-y-1">
          {navItems.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  cn(
                    'flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors',
                    isActive
                      ? 'bg-indigo-50 text-indigo-700'
                      : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
                  )
                }
              >
                <Icon className="h-4 w-4 shrink-0" />
                {item.label}
              </NavLink>
            );
          })}
        </nav>

        <div className="p-3 border-t border-slate-100">
          <div className="rounded-lg bg-slate-50 px-3 py-2.5 text-xs">
            <div className="flex items-center justify-between">
              <span className="font-medium text-slate-700 flex items-center gap-1.5">
                <ShieldCheck className="h-3.5 w-3.5 text-indigo-600" />
                {me ? me.display_name || me.login_name : '本地开发态'}
              </span>
              <span
                className={cn(
                  'h-2 w-2 rounded-full',
                  apiOnline === true ? 'bg-emerald-500' : apiOnline === false ? 'bg-rose-400' : 'bg-slate-300',
                )}
                title={apiOnline ? 'admin_api 已连接' : 'admin_api 未连接'}
              />
            </div>
            <div className="text-[11px] text-slate-400 mt-1">
              {apiOnline === true
                ? `域: ${me?.biz_domain || 'acquiring'}`
                : apiOnline === false
                  ? '请启动 admin_api (18090)'
                  : '检测接口中...'}
            </div>
          </div>
        </div>
      </aside>

      <main className="flex-1 min-w-0">
        <div className="max-w-6xl mx-auto px-6 py-6">
          <Outlet />
        </div>
      </main>
    </div>
  );
}
