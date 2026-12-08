import { useCallback, useEffect, useState } from 'react';
import { Outlet, useBlocker, useLocation } from 'react-router-dom';
import { ApiError } from '@trade/shared';
import { ArrowRight, Lock, RefreshCw } from 'lucide-react';
import { UnsavedConfirmDialog } from '@/components/ui';
import { adminApi } from '@/lib/api';
import {
  clearAllUnsavedChanges,
  hasUnsavedChanges,
  installGlobalUnsavedGuard,
} from '@/lib/unsavedGuard';

type AuthState = 'checking' | 'authenticated' | 'unauthenticated' | 'error';

export function Layout() {
  const location = useLocation();
  const [authState, setAuthState] = useState<AuthState>('checking');
  const [errorMessage, setErrorMessage] = useState('');

  useEffect(() => installGlobalUnsavedGuard(), []);

  useEffect(() => {
    clearAllUnsavedChanges();
  }, [location.pathname]);

  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      currentLocation.pathname !== nextLocation.pathname && hasUnsavedChanges(),
  );

  // 当嵌入在 platform_admin 同源 iframe 中时，实时向宿主上报内部路由变更以同步菜单高亮、标题与 URL。
  useEffect(() => {
    if (typeof window === 'undefined' || window.parent === window) return;
    const src = `${window.location.pathname}${window.location.search}`;
    try {
      window.parent.postMessage(
        { type: 'platform-admin:route-change', src },
        window.location.origin,
      );
    } catch {
      // 忽略跨域或宿主窗口不可达等异常
    }
  }, [location.pathname, location.search]);

  const loadProfile = useCallback(async () => {
    setAuthState('checking');
    setErrorMessage('');
    try {
      await adminApi.getMe();
      setAuthState('authenticated');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setAuthState('unauthenticated');
        return;
      }
      setErrorMessage(err instanceof Error ? err.message : '无法连接平台网关或收单后端');
      setAuthState('error');
    }
  }, []);

  useEffect(() => {
    void loadProfile();
  }, [loadProfile]);

  return (
    <div className="relative min-h-screen bg-[#F7F9FC] text-slate-900 overflow-x-hidden">
      <div className="light-grid pointer-events-none fixed inset-0 z-0 opacity-65" />

      {authState === 'checking' && (
        <main className="relative z-10 min-h-screen flex items-center justify-center px-6">
          <div className="inline-flex items-center gap-3 rounded-full border border-slate-200 bg-white/90 px-5 py-2.5 shadow-sm backdrop-blur-md text-xs font-medium text-slate-700">
            <RefreshCw className="h-4 w-4 text-sky-600 animate-spin" />
            正在通过 platform_admin 网关校验会话与收单权限…
          </div>
        </main>
      )}

      {(authState === 'unauthenticated' || authState === 'error') && (
        <main className="relative z-10 min-h-screen flex items-center justify-center px-6">
          <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white/95 p-7 shadow-sm space-y-4">
            <div className="flex items-center gap-3">
              <div className="h-10 w-10 rounded-xl bg-slate-900 text-white flex items-center justify-center shrink-0">
                <Lock className="h-5 w-5" />
              </div>
              <div>
                <h1 className="text-base font-semibold text-slate-900">
                  {authState === 'unauthenticated' ? '登录会话已失效' : '无法访问收单模块'}
                </h1>
                <p className="text-xs text-slate-500 mt-0.5">
                  {authState === 'unauthenticated'
                    ? '请重新在平台管理后台完成登录后刷新页面。'
                    : errorMessage}
                </p>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2.5 pt-1">
              <a
                href="/"
                target="_top"
                className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-4 py-2 text-xs font-medium text-white hover:bg-slate-800 transition-colors"
              >
                前往平台登录
                <ArrowRight className="h-3.5 w-3.5" />
              </a>
              <button
                type="button"
                onClick={() => void loadProfile()}
                className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 transition-colors cursor-pointer"
              >
                <RefreshCw className="h-3.5 w-3.5" />
                重新检测
              </button>
            </div>
          </div>
        </main>
      )}

      {authState === 'authenticated' && (
        <main className="relative z-10 w-full px-5 sm:px-8 py-6">
          <Outlet />
        </main>
      )}

      <UnsavedConfirmDialog
        open={blocker.state === 'blocked'}
        title="当前页面有未保存内容"
        description="您填写的内容尚未保存，切换页面将导致已填内容丢失。确定要离开吗？"
        confirmLabel="放弃并离开"
        cancelLabel="留在当前页"
        onCancel={() => blocker.reset?.()}
        onConfirm={() => {
          clearAllUnsavedChanges();
          blocker.proceed?.();
        }}
      />
    </div>
  );
}
